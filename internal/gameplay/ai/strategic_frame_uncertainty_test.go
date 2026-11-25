package ai

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

// Source: DefenseLevel_NextSStateEvent consumes the maximum ENEMY threat;
// AI-001 forbids a global foreign roster. A current empty detected-unit DTO is
// not evidence that a contacted opponent has no army. Fixed turn76/revision9,
// no units/no RNG: DEFENSE_NONE must not be certified from missing intelligence.
func TestStrategicFrameMissingForeignForcesCannotCertifyZeroThreat(t *testing.T) {
	for _, kind := range []string{"war", "contact", "missing-contact-roster"} {
		t.Run(kind, func(t *testing.T) {
			input, program := strategicFrameFixture(t)
			switch kind {
			case "war":
				input.Projection.Diplomacy.Relations = []visibility.DiplomacyRelationProjection{{TargetPlayerID: "enemy", Treaty: "war"}}
				input.Projection.Diplomacy.OwnWars.Wars = []visibility.OwnWarClockProjection{{TargetPlayerID: "enemy"}}
			case "contact":
				input.Projection.Diplomacy.Relations = []visibility.DiplomacyRelationProjection{{TargetPlayerID: "enemy"}}
			default:
				input.Projection.Diplomacy = nil
			}
			frame, err := ObserveStrategicFrame(context.Background(), input, nil)
			if err != nil {
				t.Fatal(err)
			}
			if frame.Facts.MaximumThreat != nil {
				t.Fatalf("%s absent enemy intelligence certified maximum threat%d", kind, *frame.Facts.MaximumThreat)
			}
			if !frame.Facts.Incomplete {
				t.Fatal("missing strategic intelligence not labelled incomplete")
			}
			if kind != "missing-contact-roster" {
				policy, complete, err := ComposeObservedStrategicPolicy(context.Background(), input, program, "PERSONALITY_LEADER", nil)
				if err != nil || complete {
					t.Fatalf("missing threat completed policy=%+v err=%v", policy, err)
				}
				for _, state := range policy.Selection.States {
					if state.Strategy == "STRATEGY_DEFENSE_NONE" {
						t.Fatal("absent foreign census selected source defense-none")
					}
				}
			}
		})
	}
}

func TestStrategicMapRelationUsesWarRegardAndActualPactIndependently(t *testing.T) {
	r := int64(200)
	rel, known, err := strategicMapRelation(context.Background(), "peer", true, true, false, &r, true)
	if err != nil || !rel.Contact || rel.Neutral || !rel.Allied || !known {
		t.Fatalf("low regard allied pact: %+v %v %v", rel, known, err)
	}
	r = 999
	rel, known, err = strategicMapRelation(context.Background(), "peer", true, true, true, &r, false)
	if err != nil || !known || rel.Neutral || rel.Allied {
		t.Fatal("active war override", rel, known, err)
	}
	rel, known, err = strategicMapRelation(context.Background(), "peer", true, true, false, nil, false)
	if err != nil || known || !rel.Neutral {
		t.Fatal("unknown became hostile", rel, known, err)
	}
}

func TestStrategicFrameCannotCertifyEmptyThreatFromIncompleteWars(t *testing.T) {
	in, _ := strategicFrameFixture(t)
	in.Projection.Diplomacy.OwnWars.Complete = false
	frame, err := ObserveStrategicFrame(context.Background(), in, nil)
	if err != nil || frame.Facts.MaximumThreat != nil {
		t.Fatal("incomplete war coverage certified threat", frame.Facts.MaximumThreat, err)
	}
}

func TestStrategicFrameCurrentOwnCacheClassifiesDisclosedPeers(t *testing.T) {
	in, program := strategicFrameFixture(t)
	p := &in.Projection
	in.NativeProgram = program
	p.Rules.NativeDiplomaticParticipantVersion = rules.NativeDiplomaticParticipantVersion
	own, peer := 1, 2
	p.Players[0].NativeIndex = &own
	p.Players[1].NativeIndex = &peer
	p.OwnNativeIdentity = &engine.NativePlayerIdentity{Version: engine.NativePlayerIdentityVersion, GameID: in.GameID, PlayerID: "own", NationID: "nation", CivilizationID: "civ", PersonalityID: "personality", Gender: rules.NativeGenderMale, CreatedTurn: 1, NativeIndex: own, RulesHash: in.RulesHash, CatalogHash: in.CatalogHash}
	hash, err := engine.NativePlayerIdentityHash(*p.OwnNativeIdentity)
	if err != nil {
		t.Fatal(err)
	}
	p.OwnDiplomaticGenesis = &engine.OwnNativeDiplomaticGenesisObservation{Version: engine.NativeDiplomaticGenesisVersion, GameID: in.GameID, PlayerID: "own", NativeIdentityHash: hash, PersonalityID: "personality", NativeIndex: own, BirthTurn: 1, Participants: []string{"own", "enemy"}, RulesHash: in.RulesHash, CatalogHash: in.CatalogHash}
	core, err := diplomacy.NewParticipantCore([]string{"enemy"})
	if err != nil {
		t.Fatal(err)
	}
	p.OwnNativeDiplomaticParticipant = &engine.NativeDiplomaticParticipant{PlayerID: "own", NationID: "nation", NativeIdentityHash: hash, BirthTurn: 1, Turn: 1, Invocation: 1, Core: core}
	p.Diplomacy.Relations = []visibility.DiplomacyRelationProjection{{TargetPlayerID: "enemy", AlliedPact: true, Regard: "hotwar"}}
	f, err := ObserveStrategicFrame(context.Background(), in, nil)
	if err != nil {
		t.Fatal(err)
	}
	r := f.Analysis.Relations[1]
	if !r.Contact || !r.Allied || !r.Neutral || f.Facts.MaximumThreat != nil {
		t.Fatal("coarse treaty/regard or complete foreign census substituted", r)
	}
	p.OwnNativeDiplomaticParticipant.NativeIdentityHash = "wrong"
	if _, err := ObserveStrategicFrame(context.Background(), in, nil); err == nil {
		t.Fatal("unbound directed regard accepted")
	}
}
