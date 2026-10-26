package game

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"slices"
	"testing"
)

func TestRetailTrueMultiplayerDisablesAlienEndgameLikeGameSettings(t *testing.T) {
	t.Setenv(retailRulesModeEnv, "retail")
	t.Setenv(retailGameDataEnv, startingAdvanceGameDataRoot(t))
	pin, err := serverRuntimePinForSetupRules(`["bloodlust:off"]`)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		players []GamePlayer
		network bool
	}{
		{[]GamePlayer{{AccountID: 1}, {AccountID: 2, Controller: engine.ControllerAI}}, false},
		{[]GamePlayer{{AccountID: 1}, {AccountID: 2}}, true},
	} {
		selected, err := runtimePinForRoster(pin, tc.players)
		if err != nil {
			t.Fatal(err)
		}
		runtime, err := rules.CompileRuntime(selected.Definitions, selected.ContentHash)
		if err != nil {
			t.Fatal(err)
		}
		if runtime.NetworkGame != tc.network {
			t.Fatal("wrong original launch semantics")
		}
		if slices.Contains(runtime.VictoryEvaluatorIDs(), "science_gaia_controller") == tc.network {
			t.Fatal("GameSettings::GetAlienEndGame network restriction not applied")
		}
	}
}
