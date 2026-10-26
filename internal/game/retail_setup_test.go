package game

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"slices"
	"testing"
)

func TestRetailSetupBloodlustAndPollutionArePinned(t *testing.T) {
	t.Setenv(retailRulesModeEnv, "retail")
	t.Setenv(retailGameDataEnv, startingAdvanceGameDataRoot(t))
	for _, tc := range []struct {
		options         string
		gaia, pollution bool
	}{
		{`[]`, true, true},
		{`["bloodlust:on","pollution:off"]`, false, false},
		{`["bloodlust:off","pollution:on"]`, true, true},
	} {
		pin, err := serverRuntimePinForSetupRules(tc.options)
		if err != nil {
			t.Fatal(err)
		}
		runtime, err := rules.CompileRuntime(pin.Definitions, pin.ContentHash)
		if err != nil {
			t.Fatal(err)
		}
		ids := runtime.VictoryEvaluatorIDs()
		if slices.Contains(ids, "science_gaia_controller") != tc.gaia {
			t.Fatalf("%s: Gaia selection = %v", tc.options, ids)
		}
		for _, id := range []string{"bloodlust_conquest", "diplomatic_world_union", "score_2300"} {
			if !slices.Contains(ids, id) {
				t.Fatalf("Bloodlust incorrectly removed %s", id)
			}
		}
		if runtime.PollutionDisabled == tc.pollution {
			t.Fatalf("%s: pollution switch not pinned", tc.options)
		}
	}
	for _, bad := range []string{`["bloodlust:yes"]`, `["pollution:"]`, `["pollution:off","pollution:on"]`, `["bloodlust:on","bloodlust:on"]`, `["bloodlust:on","victory:science_gaia_controller"]`} {
		if _, err := serverRuntimePinForSetupRules(bad); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
}
