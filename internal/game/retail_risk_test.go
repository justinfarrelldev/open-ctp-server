package game

import (
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func TestRetailSetupPinsAllOriginalBarbarianRisks(t *testing.T) {
	t.Setenv(retailRulesModeEnv, "retail")
	t.Setenv(retailGameDataEnv, startingAdvanceGameDataRoot(t))
	for _, id := range []string{"villages-only", "boring-hordes", "decent-hordes", "raging-hordes"} {
		pin, err := serverRuntimePinForSetupRules(fmt.Sprintf(`["barbarian-risk:%s"]`, id))
		if err != nil {
			t.Fatal(err)
		}
		runtime, err := rules.CompileRuntime(pin.Definitions, pin.ContentHash)
		if err != nil {
			t.Fatal(err)
		}
		if runtime.Risk == nil || runtime.Risk.ID != id {
			t.Fatalf("risk not applied: %s", id)
		}
	}
	for _, bad := range []string{`["barbarian-risk:unknown"]`, `["barbarian-risk:boring-hordes","barbarian-risk:raging-hordes"]`} {
		if _, err := serverRuntimePinForSetupRules(bad); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
}
