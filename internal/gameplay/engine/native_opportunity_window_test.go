package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"testing"
)

func TestOpportunityWindowUsesOnlyExecutingCountryModes(t *testing.T) {
	for _, mode := range []string{turns.ModeSequential, turns.ModeLongTurn, turns.ModeSimultaneous, turns.ModeHybrid} {
		s := State{Phase: PhaseState{Mode: mode}, Policy: TurnPolicyState{Stage: turns.StagePlanning}}
		direct := mode == turns.ModeSequential || mode == turns.ModeLongTurn
		if nativeOpportunityExecutionWindow(s) != direct {
			t.Fatalf("planning %s", mode)
		}
		s.Phase.ResolutionLocked = true
		s.Policy.Stage = turns.StageSourceReplay
		if nativeOpportunityExecutionWindow(s) == direct {
			t.Fatalf("replay %s", mode)
		}
	}
}
