package engine

import (
	"bytes"
	"sync"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestValidationRulesShareOnlyVerifiedDefinitions(t *testing.T) {
	set, e := rules.ServerOwnedSyntheticRuleset()
	if e != nil {
		t.Fatal(e)
	}
	s := State{Rules: RulesPin{Definitions: bytes.Clone(set.CanonicalJSON), ContentHash: set.ContentHash}}
	r, e := readOnlyRuntimeForState(s)
	if r == nil || e != nil {
		t.Fatal(e)
	}
	if got := testing.AllocsPerRun(50, func() {
		x, e := readOnlyRuntimeForState(s)
		if x != r || e != nil {
			t.Fatal("lost exact sealed graph", e)
		}
	}); got != 0 {
		t.Fatalf("warm graph allocations %v", got)
	}
	owned, e := runtimeRulesForState(s)
	if e != nil || len(owned.Units) == 0 {
		t.Fatal(e)
	}
	owned.Units[0].ID = "caller-mutated"
	if owned.Units[0].ID == r.Units[0].ID {
		t.Fatal("mutable compile aliases shared rules")
	}
	original := bytes.Clone(s.Rules.Definitions)
	s.Rules.Definitions[len(s.Rules.Definitions)-1] = '!'
	for _, s := range []State{s, {Rules: RulesPin{Definitions: original, ContentHash: "wrong"}}, {Rules: RulesPin{Definitions: []byte(`null`)}}} {
		x, a := runtimeRulesForState(s)
		y, b := readOnlyRuntimeForState(s)
		if (x == nil) != (y == nil) || (a == nil) != (b == nil) || a != nil && a.Error() != b.Error() {
			t.Fatal("failed to match compiler", a, b)
		}
	}
	s.Rules.Definitions = original
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 4; i++ {
				v, e := readOnlyRuntimeForState(s)
				if e != nil || v != r {
					t.Error("concurrent read mismatch", e)
					return
				}
			}
		}()
	}
	wg.Wait()
}

func TestStandaloneValidationAndInspectionBorrowVerifiedGraph(t *testing.T) {
	s := validationRulesFixture(t)
	want, err := readOnlyRuntimeForState(s)
	if err != nil || want == nil {
		t.Fatal(err)
	}
	got, err := validationRuntime(s, nil, false)
	if err != nil || got != want {
		t.Errorf("standalone validation copied rules: %v", err)
	}
	i, err := NewInspector(s)
	if err != nil || i.runtime != want {
		t.Errorf("inspection copied rules: %v", err)
	}
}

// These source queries return scalar observations or unavailable, never a
// writable rule graph. Even unavailable observations still check the pin.
func TestOwnSourceObservationsDoNotCopyCompiledRules(t *testing.T) {
	s := validationRulesFixture(t)
	for name, read := range map[string]func(State) error{
		"freight":       func(s State) error { _, _, err := OwnNativeFreight(s, "player-a"); return err },
		"advance-cost":  func(s State) error { _, _, err := SourceAdvanceKnowledgeCost(s, "player-a"); return err },
		"empire-bounds": func(s State) error { _, _, err := OwnNativeSourceEmpireBounds(s, "player-a"); return err },
		"matching-task": func(s State) error { _, err := currentNativeSourceMatchingTask(s, "player-a", nil); return err },
	} {
		t.Run(name, func(t *testing.T) {
			if n := testing.AllocsPerRun(10, func() { _ = read(s) }); n > 3 {
				t.Fatalf("warm observation allocated %.0f times", n)
			}
			bad := s
			bad.Rules.ContentHash = string(bytes.Repeat([]byte{'0'}, 64))
			_, want := rules.CompileRuntime(bad.Rules.Definitions, bad.Rules.ContentHash)
			if got := read(bad); want == nil || got == nil || got.Error() != want.Error() {
				t.Fatalf("rebound pin: got %v, want %v", got, want)
			}
		})
	}
}
