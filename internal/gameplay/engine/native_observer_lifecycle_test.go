package engine

import (
	"reflect"
	"testing"
)

func TestNativeObserverLifecycleActualBirthBaselineOnceAndNotPhysicalAuthority(t *testing.T) {
	old := ordinaryBodyFixture()
	if err := InitializeNativeObserverLifecycle(&old, "player-a"); err == nil {
		t.Fatal("old nil lifecycle backfilled")
	}
	s := nativePhysicalOrderFixture(t)
	if err := InitializeNativeObserverLifecycle(&s, "player-a"); err == nil {
		t.Fatal("missing actual physical append authority accepted")
	}
	if err := InitializeNativePhysicalOrder(&s); err != nil {
		t.Fatal(err)
	}
	appendPhysicalUnit(t, &s, "z", "player-a", s.Tiles[0].ID, 0)
	appendPhysicalUnit(t, &s, "a", "player-a", s.Tiles[0].ID, 0)
	if err := InitializeNativeObserverLifecycle(&s, "player-a"); err != nil {
		t.Fatal(err)
	}
	baseline, err := OwnNativeObserverLifecycleBaseline(s, "player-a")
	if err != nil || baseline == nil || !reflect.DeepEqual(baseline.UnitIDs, []string{"z", "a"}) {
		t.Fatal("initial actual source order lost", baseline, err)
	}
	if err := InitializeNativeObserverLifecycle(&s, "player-a"); err == nil {
		t.Fatal("duplicate baseline counted births twice")
	}
	baseline.UnitIDs[0] = "alias"
	again, _ := OwnNativeObserverLifecycleBaseline(s, "player-a")
	if again.UnitIDs[0] != "z" {
		t.Fatal("baseline getter aliases private evidence")
	}
	removeUnitAndCargo(&s, "z")
	again, err = OwnNativeObserverLifecycleBaseline(s, "player-a")
	if err != nil || !reflect.DeepEqual(again.UnitIDs, []string{"z", "a"}) {
		t.Fatal("history reconstructed from later current state")
	}
	ids, e := SourceActorUnitRoster(s, "player-a")
	assertPhysicalIDs(t, ids, e, "a")
	raw, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	again, err = OwnNativeObserverLifecycleBaseline(restored, "player-a")
	if err != nil || !reflect.DeepEqual(again.UnitIDs, []string{"z", "a"}) {
		t.Fatal("initial immutable baseline changed on restart")
	}
	late := nativePhysicalOrderFixture(t)
	if err := InitializeNativePhysicalOrder(&late); err != nil {
		t.Fatal(err)
	}
	late.Revision = 1
	late.EventSequence = 1
	if err := InitializeNativeObserverLifecycle(&late, "player-a"); err == nil {
		t.Fatal("old birth frontier snapshot backfilled")
	}
}
