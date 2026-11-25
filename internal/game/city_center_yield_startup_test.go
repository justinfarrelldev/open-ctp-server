package game

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestRetailStartupPinsExplicitAdditiveCityCenterYields(t *testing.T) {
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
	if runtime.Movement.CityCenterYieldVersion != rules.AdditiveCityCenterYieldVersion {
		t.Fatal("ordinary new-game retail pin dropped supported additive city policy")
	}
}
