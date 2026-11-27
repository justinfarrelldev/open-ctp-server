package engine

import "testing"

// A failed pin stops at the first live command check. Measuring this prefix
// excludes cloning and body work; restored/changed worlds still pay admission.
func TestCommandRootAdmissionSkipsOnlyUnchangedOwnedValidation(t *testing.T) {
	s := richState()
	if err := ValidateState(s); err != nil {
		t.Fatal(err)
	}
	cmd, sources := fixtureCommand(), fixtureSources()
	var want string
	alloc := func(root commandRootAdmission) float64 {
		return testing.AllocsPerRun(5, func() {
			_, err := root.prepareApply(s, cmd, RulesPin{}, sources)
			if err == nil {
				t.Fatal("missing pin check")
			}
			if want == "" {
				want = err.Error()
			} else if err.Error() != want {
				t.Fatal(err, want)
			}
		})
	}
	cold, hot, changed := alloc(borrowedCommandRoot), alloc(unchangedLockedRoot), alloc(changedLockedRoot)
	if hot >= cold/2 || changed < cold/2 {
		t.Fatalf("borrowed %.0f, unchanged %.0f, changed %.0f allocations", cold, hot, changed)
	}
}
