package engine

import (
	"reflect"
	"testing"
)

func TestCapturedExploreRosterPair(t *testing.T) {
	s := capturedBatchState(t)
	actor := s.NativePhysicalOrder.Actors[len(s.NativePhysicalOrder.Actors)-1].PlayerID
	units, err := SourceActorUnitRoster(s, actor)
	if err != nil {
		t.Fatal(err)
	}
	armies, err := SourceActorArmyRoster(s, actor)
	if err != nil {
		t.Fatal(err)
	}
	baseline := testing.AllocsPerRun(2, func() { _, _ = SourceActorUnitRoster(s, actor); _, _ = SourceActorArmyRoster(s, actor) })
	n := testing.AllocsPerRun(2, func() {
		u, a, e := sourceExploreRosters(s, actor)
		if e != nil || !reflect.DeepEqual(u, units) || !reflect.DeepEqual(a, armies) {
			t.Fatal(u, a, e)
		}
	})
	t.Logf("paired %.0f vs separate %.0f allocations", n, baseline)
	if n > baseline*0.65 {
		t.Fatal("duplicated roster preparation")
	}
	s.NativePhysicalOrder.Cells[0].TileID = "absent"
	if _, _, e := sourceExploreRosters(s, actor); e == nil {
		t.Fatal("accepted malformed cell membership")
	}
}
