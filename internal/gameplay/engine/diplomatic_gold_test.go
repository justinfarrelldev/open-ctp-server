package engine

import (
	"bytes"
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func nativeGoldFixture(t *testing.T) State {
	t.Helper()
	s, p := diplomaticProtocolFixture(t)
	var err error
	s, err = InitializeDiplomaticProtocol(s, p)
	if err != nil {
		t.Fatal(err)
	}
	s.Nations[0].Gold = 100
	s.Nations[1].Gold = 20
	return applyNativeDiplomaticFixture(t, s, "player-a", CommandEstablishContact, `{"target_player_id":"player-b"}`)
}

// Execute_Proposal gold pays original sender for OFFER and original receiver
// for REQUEST, including after a receiver-authored counter. Fixed turn1/seed123;
// no pact/resource/launch is credited before actual acceptance.
func TestNativeDiplomaticGoldOrdinaryFirstSecondPaymentsAndRestart(t *testing.T) {
	for _, first := range []string{"offer-give-gold", "request-give-gold"} {
		t.Run(first, func(t *testing.T) {
			s := nativeGoldFixture(t)
			s = applyNativeDiplomaticFixture(t, s, "player-a", CommandProposeAgreement, `{"proposal_id":"dip:1:2:1","target_player_id":"player-b","kind":"`+first+`","argument":{"gold":10}}`)
			if s.Nations[0].Gold != 100 || s.Nations[1].Gold != 20 {
				t.Fatal("proposal spent resources")
			}
			s = applyNativeDiplomaticFixture(t, s, "player-b", CommandCounterAgreement, `{"proposal_id":"dip:1:2:1","second":{"kind":"request-give-gold","argument":{"gold":5}}}`)
			raw, err := CanonicalStateJSON(s)
			if err != nil {
				t.Fatal(err)
			}
			s, err = DecodeCanonicalStateJSON(raw)
			if err != nil {
				t.Fatal(err)
			}
			s = applyNativeDiplomaticFixture(t, s, "player-a", CommandRespondAgreement, `{"proposal_id":"dip:1:2:1","accept":true}`)
			a, b := 95, 25
			if first == "request-give-gold" {
				a, b = 115, 5
			}
			if s.Nations[0].Gold != a || s.Nations[1].Gold != b || s.RetailRNG.Calls != 0 {
				t.Fatal("wrong original parties/duplicate or partial payment", s.Nations)
			}
		})
	}
}

// Source CanAfford accidentally omits FIRST REQUEST and separately checks two
// OFFERs. Safe shared authority requires the WHOLE actual payment set, no clamp,
// negative amount, overflow, borrowing received payments or partial effects.
func TestNativeDiplomaticGoldCombinedAffordabilityRollsBackAllTerms(t *testing.T) {
	for _, shape := range []string{"two-offers", "first-request"} {
		t.Run(shape, func(t *testing.T) {
			s := nativeGoldFixture(t)
			first := "offer-give-gold"
			amount := 60
			if shape == "first-request" {
				first = "request-give-gold"
				amount = 21
			}
			body, _ := json.Marshal(map[string]any{"proposal_id": "dip:1:2:1", "target_player_id": "player-b", "kind": first, "argument": map[string]int{"gold": amount}})
			s = applyNativeDiplomaticFixture(t, s, "player-a", CommandProposeAgreement, string(body))
			actor := "player-b"
			if shape == "two-offers" {
				s = applyNativeDiplomaticFixture(t, s, "player-b", CommandCounterAgreement, `{"proposal_id":"dip:1:2:1","second":{"kind":"offer-give-gold","argument":{"gold":60}}}`)
				actor = "player-a"
			}
			c := fixtureCommand()
			c.Type = CommandRespondAgreement
			c.ActorPlayerID = actor
			c.Payload = json.RawMessage(`{"proposal_id":"dip:1:2:1","accept":true}`)
			before, _ := CanonicalStateJSON(s)
			if _, _, _, err := Apply(s, c, s.Rules, fixtureSources()); err == nil {
				t.Fatal("unfunded agreement transferred/clamped money")
			}
			after, _ := CanonicalStateJSON(s)
			if !bytes.Equal(before, after) {
				t.Fatal("unfunded payment committed partial terms")
			}
		})
	}
}

func TestNativeDiplomaticAcceptedThreatPaysOriginalFirstOnlyAndClosedGoldShape(t *testing.T) {
	s := nativeGoldFixture(t)
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandProposeAgreement, `{"proposal_id":"dip:1:2:1","target_player_id":"player-b","kind":"offer-give-gold","argument":{"gold":10}}`)
	s = applyNativeDiplomaticFixture(t, s, "player-b", CommandCounterAgreement, `{"proposal_id":"dip:1:2:1","second":{"kind":"offer-give-gold","argument":{"gold":60}}}`)
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandThreatenAgreement, `{"proposal_id":"dip:1:2:1","threat":{"kind":"declare-war"}}`)
	s = applyNativeDiplomaticFixture(t, s, "player-b", CommandRespondThreat, `{"proposal_id":"dip:1:2:1","accept":true}`)
	if s.Nations[0].Gold != 90 || s.Nations[1].Gold != 30 {
		t.Fatal("accepted threat charged discarded SECOND")
	}
	for _, argument := range []string{`null`, `{}`, `{"gold":null}`, `{"gold":-1}`, `{"gold":2147483648}`, `{"gold":1,"gold":2}`, `{"gold":1,"effect":"free-money"}`} {
		var term DiplomaticTerm
		err := json.Unmarshal([]byte(`{"kind":"offer-give-gold","argument":`+argument+`}`), &term)
		if err == nil {
			err = ValidateNativeDiplomaticTermShape(term)
		}
		if err == nil {
			t.Fatal("ill-typed gold argument accepted", argument)
		}
	}
}

func TestNativeDiplomaticGoldActualSharedManagementAllControllersAndModes(t *testing.T) {
	for _, mode := range []string{"sequential", "long_turn", "simultaneous", "hybrid"} {
		for _, controller := range []string{ControllerHuman, ControllerAI} {
			t.Run(mode+"/"+controller, func(t *testing.T) {
				s, p := diplomaticProtocolConfiguredFixture(t, func(r *rules.RuntimeRules) { r.ManagementTimingVersion = rules.OriginalManagementTimingVersion })
				for n := range s.Players {
					s.Players[n].Controller = controller
				}
				var err error
				s, err = InitializeDiplomaticProtocol(s, p)
				if err != nil {
					t.Fatal(err)
				}
				s.Phase.Mode = mode
				s.Nations[0].Gold = 100
				s.Nations[1].Gold = 20
				s = applyNativeDiplomaticFixture(t, s, "player-a", CommandEstablishContact, `{"target_player_id":"player-b"}`)
				s = applyNativeDiplomaticFixture(t, s, "player-a", CommandProposeAgreement, `{"proposal_id":"dip:1:2:1","target_player_id":"player-b","kind":"offer-give-gold","argument":{"gold":10}}`)
				advanceActor := func(actor string) {
					if mode == "sequential" || mode == "long_turn" {
						s = applyNativeDiplomaticFixture(t, s, actor, CommandPass, `{}`)
					}
				}
				advanceActor("player-a")
				s = applyNativeDiplomaticFixture(t, s, "player-b", CommandCounterAgreement, `{"proposal_id":"dip:1:2:1","second":{"kind":"request-give-gold","argument":{"gold":5}}}`)
				advanceActor("player-b")
				s = applyNativeDiplomaticFixture(t, s, "player-a", CommandRespondAgreement, `{"proposal_id":"dip:1:2:1","accept":true}`)
				if s.Nations[0].Gold != 95 || s.Nations[1].Gold != 25 || len(s.Policy.Queue) != 0 {
					t.Fatal("typed shared management charged wrong resources or queued bookkeeping")
				}
			})
		}
	}
}
