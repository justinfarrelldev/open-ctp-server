package engine

import (
	"bytes"
	"testing"
)

// Large but valid whitespace takes the definitions-version reader outside its
// bounded cache. An already successful strict read knows it is versioned.
func TestVerifiedOptionalRuntimeAvoidsSecondDocumentRead(t *testing.T) {
	s := validationRulesFixture(t)
	s.Rules.Definitions = append(bytes.Clone(s.Rules.Definitions), bytes.Repeat([]byte{' '}, 8<<20)...)
	prepared := stateValidationRules{pin: s.Rules}
	strict, err := validationRuntime(s, &prepared, true)
	if err != nil {
		t.Fatal(err)
	}
	alloc := testing.AllocsPerRun(3, func() {
		graph, e := validationRuntime(s, &prepared, false)
		if graph != strict || e != nil {
			t.Fatalf("lost strict graph: %v", e)
		}
	})
	if alloc != 0 {
		t.Fatalf("reparsed verified optional rules: %.0f allocations", alloc)
	}
	changed := s
	changed.Rules.Definitions = []byte(`{"legacy":true}`)
	legacy := stateValidationRules{pin: changed.Rules}
	if _, e := validationRuntime(changed, &legacy, true); e == nil {
		t.Fatal("expected strict load failure")
	}
	if got, e := validationRuntime(changed, &legacy, false); got != nil || e != nil {
		t.Fatalf("strict failure leaked into optional legacy read: %v", e)
	}
	if got, e := validationRuntime(changed, &prepared, false); got != nil || e != nil {
		t.Fatalf("changed unversioned pin reused graph: %v", e)
	}
}
