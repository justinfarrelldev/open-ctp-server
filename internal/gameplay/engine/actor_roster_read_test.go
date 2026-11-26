package engine

import (
	"errors"
	"testing"
)

func TestActorRosterReadRequiresKnownOrder(t *testing.T) {
	s := State{}
	if ids, e := SourceActorUnitRoster(s, "p"); !errors.Is(e, ErrNativePhysicalOrderUnknown) || ids != nil {
		t.Fatal(ids, e)
	}
	want := errors.New("invalid physical order")
	s.NativePhysicalOrderError = want
	if _, e := SourceActorUnitRoster(s, "p"); e != want {
		t.Fatal(e)
	}
}
