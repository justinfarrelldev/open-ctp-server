package rules

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

// This is declared anti-privilege admission, not a claim that native DiffDB was
// controller-neutral. Raw source coefficients must remain pinned for old policy.
func TestControllerNeutralDifficultyAdmissionIsClosedAndLegacyOmitted(t *testing.T) {
	db, err := LoadRetailRulesFromDirectory(localRetailGameDataRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	runtime := ProjectRetailRuntime(db)
	d := runtime.StartingAdvances.Difficulties[0].Effects
	for _, version := range []string{"", "ctp2-controller-neutral-v1", "future"} {
		d.ControllerPolicy = version
		raw, hash, err := CanonicalRuntimeDefinitions(runtime)
		if err != nil {
			t.Fatal(err)
		}
		compiled, err := CompileRuntime(raw, hash)
		if version == "future" {
			if err == nil {
				t.Fatal("unsupported controller policy admitted")
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if got := compiled.StartingAdvances.Difficulties[0].Effects.ControllerPolicy; got != version {
			t.Fatalf("lost version %q", got)
		}
		if version == "" && strings.Contains(string(raw), "controller_policy") {
			t.Fatal("legacy bytes acquired new policy")
		}
	}
	d.ControllerPolicy = "ctp2-controller-neutral-v1"
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"ai_starting_gold"`) || d.AIAdjustmentPolicy != sourceAIAdjustmentPolicy {
		t.Fatal("neutral policy erased source evidence")
	}
	if db.StartingAdvanceDifficulties[0].Effects.ControllerPolicy != "" {
		t.Fatal("changed source catalog")
	}
	// New profile cannot admit an ordinary base+per-discovery cost which wraps
	// into a cheap/free research price. This is Go-port hardening, not a newly
	// alleged original source defect.
	d.ScienceHandicap = math.MaxInt/16 + 1
	raw, hash, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CompileRuntime(raw, hash); err == nil {
		t.Fatal("overflowing neutral research price admitted")
	} else {
		t.Logf("overflow admission: %v", err)
	}
}
