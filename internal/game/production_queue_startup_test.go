package game

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestPlayableRetailStartupSelectsSourceQueueProgressWithRealOwnerClock(t *testing.T) {
	root := startingAdvanceGameDataRoot(t)
	db, err := rules.LoadRetailRulesFromDirectory(root)
	if err != nil {
		t.Fatal(err)
	}
	if db.Constants.ProductionQueuePolicy == nil || db.Constants.ProductionQueuePolicy.ChangePenaltyPercent != 25 {
		t.Fatal("source Const queue policy missing", db.Constants.ProductionQueuePolicy)
	}
	if rules.ProjectRetailRuntime(db).ProductionQueuePolicy != nil {
		t.Fatal("generic catalog projection became player constructor")
	}
	pin, err := retailRuntimePin(root)
	if err != nil {
		t.Fatal(err)
	}
	r, err := rules.CompileRuntime(pin.Definitions, pin.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	if r.ProductionQueuePolicy == nil || r.ProductionQueuePolicy.Version != rules.ProductionQueuePolicyVersion || r.ProductionTimingVersion != rules.OwnerProductionCadenceVersion || r.ManagementTimingVersion != rules.OriginalManagementTimingVersion {
		t.Fatal("playable new game did not select queue/owner chronology", r.ProductionQueuePolicy, r.ProductionTimingVersion, r.ManagementTimingVersion)
	}
	for _, mode := range []string{"sequential", "long_turn", "simultaneous", "hybrid"} {
		t.Run(mode, func(t *testing.T) {
			s, err := initialGameplayState(startingAdvanceSnapshot(), mode, pin, []GamePlayer{{AccountID: 7, Controller: engine.ControllerHuman}, {AccountID: 8, Controller: engine.ControllerAI}})
			if err != nil {
				t.Fatal(err)
			}
			if s.Revision != 0 || len(s.Cities) != 0 {
				t.Fatal("new queue constructor fabricated city/turn history")
			}
		})
	}
}
