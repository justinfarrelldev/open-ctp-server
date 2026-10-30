package engine

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestEvidenceProfileExplicitFreshClosedAndLegacyOmitted(t *testing.T) {
	state := ordinaryBodyFixture()
	before, _ := CanonicalStateJSON(state)
	if bytes.Contains(before, []byte("evidence_verification_version")) {
		t.Fatal("legacy acquired strict policy")
	}
	if _, err := InitializeAIEvidenceVerification(state); err == nil {
		t.Fatal("missing body baseline admitted")
	}
	state, err := InitializeAIOrdinaryBodyHistory(state)
	if err != nil {
		t.Fatal(err)
	}
	strict, err := InitializeAIEvidenceVerification(state)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := CanonicalStateJSON(strict)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeCanonicalStateJSON(raw)
	if err != nil || restored.AIControl.EvidenceVerificationVersion != AIEvidenceVerificationVersion {
		t.Fatal("lost profile", err)
	}
	if state.AIControl.EvidenceVerificationVersion != "" {
		t.Fatal("caller mutated")
	}
	for _, change := range []string{"late", "work", "city", "repeat"} {
		t.Run(change, func(t *testing.T) {
			s, _ := canonicalClone(state)
			switch change {
			case "late":
				s.Revision = 1
			case "work":
				s.AIControl.Players = []AIPlayerWork{aiWork(t, "player-a", 1, 1, "old")}
			case "city":
				s.Cities = []City{{ID: "old"}}
			case "repeat":
				s = strict
			}
			if _, err := InitializeAIEvidenceVerification(s); err == nil {
				t.Fatal("migrated nonfresh state")
			}
		})
	}
	for _, replacement := range []string{`null`, `"future"`, `"` + AIEvidenceVerificationVersion + `","evidence_verification_version":"` + AIEvidenceVerificationVersion + `"`} {
		bad := bytes.Replace(raw, []byte(`"evidence_verification_version":"`+AIEvidenceVerificationVersion+`"`), []byte(`"evidence_verification_version":`+replacement), 1)
		if _, err := DecodeCanonicalStateJSON(bad); err == nil {
			t.Fatal("invalid strict profile admitted", string(bad))
		}
	}
}
func TestEvidenceRejectionPayloadAdmissionAndTraceOwnership(t *testing.T) {
	notice := Notification{ID: "order-rejected:" + strings.Repeat("a", 64), PlayerID: "player-a", Kind: "order.rejected", Turn: 1, CommandID: "real"}
	fact := AIRejectionObservation{CommandType: CommandSetPublicWorksRate, PlayerID: "player-a", Notification: notice}
	if err := ValidateAIRejectionObservation(fact, "player-a", 1); err != nil {
		t.Fatal("legacy rejection changed", err)
	}
	legacy, _ := json.Marshal(fact)
	if bytes.Contains(legacy, []byte("command_payload")) {
		t.Fatal("legacy payload migration")
	}
	fact.CommandPayload = []byte(`{"public_works_percent":null}`)
	if err := ValidateAIRejectionObservation(fact, "player-a", 1); err == nil {
		t.Fatal("malformed optional rejected body payload admitted")
	}
	state, _ := InitializeAIOrdinaryBodyHistory(ordinaryBodyFixture())
	state, _ = InitializeAIEvidenceVerification(state)
	recordAIRejection(&state, Command{ID: "real", ActorPlayerID: "player-a", Type: CommandSetPublicWorksRate, Payload: []byte(`{"public_works_percent":58,"ignored":"PRIVATE_CANARY"}`)}, notice)
	if string(state.AIObservationTrace.rejections[0].CommandPayload) != `{"public_works_percent":58}` {
		t.Fatal("normalized typed request missing or ignored fields copied")
	}
	recordAIRejection(&state, Command{ID: "real2", ActorPlayerID: "player-a", Type: CommandSetPublicWorksRate, Payload: []byte(`{"public_works_percent":58}`)}, notice)
	var copy State
	copyAIObservationTrace(&copy, state)
	copy.AIObservationTrace.rejections[1].CommandPayload[0] = 'x'
	if state.AIObservationTrace.rejections[1].CommandPayload[0] != '{' {
		t.Fatal("trace clone aliases rejected payload")
	}
}

func TestEvidenceRejectionPayloadIsStrictAIOwnerOnly(t *testing.T) {
	for _, kind := range []string{"legacy-ai", "strict-ai", "strict-human"} {
		t.Run(kind, func(t *testing.T) {
			state, _ := InitializeAIOrdinaryBodyHistory(ordinaryBodyFixture())
			if kind != "legacy-ai" {
				var err error
				state, err = InitializeAIEvidenceVerification(state)
				if err != nil {
					t.Fatal(err)
				}
			}
			if kind == "strict-human" {
				for n := range state.Players {
					if state.Players[n].ID == "player-a" {
						state.Players[n].Controller = ControllerHuman
					}
				}
			}
			notice := Notification{ID: "order-rejected:" + strings.Repeat("a", 64), PlayerID: "player-a", Kind: "order.rejected", Turn: 1, CommandID: "real"}
			recordAIRejection(&state, Command{ID: "real", ActorPlayerID: "player-a", Type: CommandSetPublicWorksRate, Payload: []byte(`{"public_works_percent":58,"ignored":"PRIVATE_CANARY"}`)}, notice)
			if kind == "strict-human" {
				if state.AIObservationTrace != nil {
					t.Fatal("human acquired AI rejection evidence")
				}
				return
			}
			fact := state.AIObservationTrace.rejections[0]
			raw, _ := json.Marshal(fact)
			if kind == "legacy-ai" {
				if fact.CommandPayload != nil || bytes.Contains(raw, []byte("command_payload")) {
					t.Fatal("legacy rejection bytes changed")
				}
			} else if string(fact.CommandPayload) != `{"public_works_percent":58}` {
				t.Fatal("strict normalized request missing")
			}
			if bytes.Contains(raw, []byte("CANARY")) {
				t.Fatal("ignored caller data published")
			}
		})
	}
}
