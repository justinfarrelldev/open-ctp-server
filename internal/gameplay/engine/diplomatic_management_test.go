package engine

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeDiplomaticManagementClassificationIsClosedAndNukeStaysPhysical(t *testing.T) {
	for _, kind := range []string{CommandCounterAgreement, CommandThreatenAgreement, CommandRespondThreat, CommandSetEmbargo, CommandDiplomaticFollowThrough} {
		if !IsManagementCommand(rules.OriginalManagementTimingVersion, kind, json.RawMessage(`{}`)) {
			t.Errorf("native diplomatic management deferred: %s", kind)
		}
		if IsManagementCommand("", kind, json.RawMessage(`{}`)) {
			t.Errorf("legacy acquired native immediate timing: %s", kind)
		}
	}
	if IsManagementCommand(rules.OriginalManagementTimingVersion, CommandNuclearAttack, json.RawMessage(`{}`)) {
		t.Fatal("hostile nuke became management body")
	}
}

func TestNativeDiplomaticManagementActualCounterThreatAndFollowThroughAllModes(t *testing.T) {
	for _, mode := range []string{"sequential", "long_turn", "simultaneous", "hybrid"} {
		for _, controller := range []string{ControllerHuman, ControllerAI} {
			t.Run(mode+"/"+controller, func(t *testing.T) {
				s, p := diplomaticProtocolFixture(t)
				var runtime rules.RuntimeRules
				if err := json.Unmarshal(s.Rules.Definitions, &runtime); err != nil {
					t.Fatal(err)
				}
				runtime.ManagementTimingVersion = rules.OriginalManagementTimingVersion
				raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
				if err != nil {
					t.Fatal(err)
				}
				// Genuine fresh fixtures rebind the whole constructor, never historical identity.
				s.Rules.Definitions = raw
				s.Rules.ContentHash = hash
				s.AIControl.RulesHash = hash
				s.NativeDiplomaticGenesis = nil
				for n := range s.Nations {
					s.Nations[n].NativeIdentity = nil
				}
				for n := range s.Players {
					s.Players[n].Controller = controller
					gender := rules.NativeGenderMale
					if n == 1 {
						gender = rules.NativeGenderFemale
					}
					if err := InitializeNativePlayerIdentity(&s, s.Players[n].ID, gender, p); err != nil {
						t.Fatal(err)
					}
				}
				if err := InitializeNativeDiplomaticGenesis(&s, p); err != nil {
					t.Fatal(err)
				}
				s, err = InitializeDiplomaticProtocol(s, p)
				if err != nil {
					t.Fatal(err)
				}
				s.Phase.Mode = mode
				s = applyNativeDiplomaticFixture(t, s, "player-a", CommandEstablishContact, `{"target_player_id":"player-b"}`)
				s = applyNativeDiplomaticFixture(t, s, "player-a", CommandProposeAgreement, `{"proposal_id":"dip:1:2:1","target_player_id":"player-b","kind":"peace"}`)
				nextActor := func(actor string) {
					t.Helper()
					if mode == "sequential" || mode == "long_turn" {
						s = applyNativeDiplomaticFixture(t, s, actor, CommandPass, `{}`)
					}
				}
				nextActor("player-a")
				s = applyNativeDiplomaticFixture(t, s, "player-b", CommandCounterAgreement, `{"proposal_id":"dip:1:2:1","second":{"kind":"trade"}}`)
				if len(s.Proposals) != 1 || s.Proposals[0].Counter == nil || len(s.Policy.Queue) != 0 {
					t.Fatal("counter queued instead of real current management")
				}
				nextActor("player-b")
				s = applyNativeDiplomaticFixture(t, s, "player-a", CommandThreatenAgreement, `{"proposal_id":"dip:1:2:1","threat":{"kind":"declare-war"}}`)
				nextActor("player-a")
				s = applyNativeDiplomaticFixture(t, s, "player-b", CommandRespondThreat, `{"proposal_id":"dip:1:2:1","accept":false}`)
				active, known := OwnActiveDiplomaticThreat(s, "player-a", "player-b", "declare-war")
				if !known || active == nil || len(s.Policy.Queue) != 0 {
					t.Fatal("actual threat activation deferred/not recorded")
				}
				nextActor("player-b")
				if err := BeginNativeDiplomaticPolicyPhase(context.Background(), &s, "player-a"); err != nil {
					t.Fatal(err)
				}
				phase := nativeParticipantPolicy(&s, "player-a").PolicyPhase
				body, _ := json.Marshal(nativeFollowThroughPayload{TargetPlayerID: "player-b", PhaseGeneration: phase.Generation, Threats: phase.Eligible})
				s = applyNativeDiplomaticFixture(t, s, "player-a", CommandDiplomaticFollowThrough, string(body))
				if !playersAtWar(s, "player-a", "player-b") || len(s.Policy.Queue) != 0 || s.RetailRNG.Calls != 0 {
					t.Fatal("management follow-through did not execute source lawful war atomically")
				}
			})
		}
	}
}
