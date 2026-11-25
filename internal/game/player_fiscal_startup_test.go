package game

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestRetailPlayableStartupInitializesGovernmentAndFiscalState(t *testing.T) {
	t.Setenv(retailRulesModeEnv, "retail")
	t.Setenv(retailGameDataEnv, startingAdvanceGameDataRoot(t))
	pin, err := serverRuntimePinForSetupRules(`[]`)
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := rules.CompileRuntime(pin.Definitions, pin.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.NativeController != nil {
		t.Fatal("regression must exercise the actual nonnative playable startup path")
	}
	for _, mode := range []string{"sequential", "long_turn", "simultaneous", "hybrid"} {
		t.Run(mode, func(t *testing.T) {
			state, err := initialGameplayState(startingAdvanceSnapshot(), mode, pin, []GamePlayer{{AccountID: 7, Controller: engine.ControllerHuman}, {AccountID: 8, Controller: engine.ControllerAI}})
			if err != nil {
				t.Fatal(err)
			}
			encoded, err := engine.CanonicalStateJSON(state)
			if err != nil {
				t.Fatal(err)
			}
			state, err = engine.DecodeCanonicalStateJSON(encoded)
			if err != nil {
				t.Fatal(err)
			}
			for _, player := range state.Players {
				var nation *engine.Nation
				for n := range state.Nations {
					if state.Nations[n].ID == player.NationID {
						nation = &state.Nations[n]
					}
				}
				if nation == nil || nation.GovernmentID == "" || nation.SciencePercent == nil || nation.PublicWorksPercent == nil {
					t.Fatalf("%s new-game nation is missing government/fiscal initialization: %+v", player.Controller, nation)
				}
				gov, known := runtime.Government(nation.GovernmentID)
				if !known {
					t.Fatal("unknown starting government")
				}
				expected, exact := gov.Fiscal.ExactSciencePercent()
				if !exact || *nation.SciencePercent != expected {
					t.Fatal("science not initialized against actual selected government", nation, gov)
				}
				if *nation.PublicWorksPercent != 20 {
					t.Fatal("MaterialPool.h source default missing", nation)
				}
				if nation.Readiness != "war" || nation.Workday == nil || nation.Wages == nil || nation.Rations == nil {
					t.Fatal("source initial government/social/readiness state incomplete", nation)
				}
				view, err := visibility.ProjectContext(context.Background(), state, player.ID)
				if err != nil {
					t.Fatal(err)
				}
				if view.Diplomacy == nil || view.Diplomacy.GovernmentID != nation.GovernmentID {
					t.Fatalf("%s owner view lacks actual starting government", player.ID)
				}
				fiscal := view.Diplomacy.FiscalRates
				if fiscal == nil || fiscal.PlayerID != player.ID || fiscal.SciencePercent == nil || *fiscal.SciencePercent != expected || fiscal.MaxSciencePercent == nil || *fiscal.MaxSciencePercent != expected || fiscal.PublicWorksPercent == nil || *fiscal.PublicWorksPercent != 20 {
					t.Fatalf("%s owner fiscal quote after restart = %+v, want selected cap and defaults", player.ID, fiscal)
				}
			}
		})
	}
}
