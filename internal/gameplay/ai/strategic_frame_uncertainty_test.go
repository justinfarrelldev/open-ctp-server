package ai

import (
	"context"
	"testing"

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
