package engine

import (
	"context"
	"testing"
)

type nestedApplyIDs func() string

func (f nestedApplyIDs) Next() string { return f() }

func TestFinalizedCommandObservationDoesNotInheritNestedApply(t *testing.T) {
	s := fixtureState()
	cmd := fixtureCommand()
	cmd.Type = CommandPass
	sources := fixtureSources()
	nested := 0
	sources.IDs = nestedApplyIDs(func() string {
		inner, _, _, err := Apply(s, fixtureCommand(), s.Rules, fixtureSources())
		if err != nil || inner.Revision != s.Revision+1 {
			t.Fatal(err)
		}
		nested++
		return "pass"
	})
	var observation finalizedCommandObservation
	next, _, _, err := applyContextWithPrefix(context.Background(), s, cmd, s.Rules, sources, nil, unchangedLockedRoot, &observation)
	if err != nil || next.Revision != s.Revision+1 || nested != 1 || observation.world != nil {
		t.Fatal("nested same-revision success or alternate policy exit supplied observation", err, nested)
	}
}
