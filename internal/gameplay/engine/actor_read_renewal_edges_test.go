package engine

import (
	"math"
	"reflect"
	"testing"
)

func TestRollbackRenewalMixedRowsAndRefusal(t *testing.T) {
	var w LockedActorWriter
	live := State{Cities: []City{{ID: "first"}, {ID: "second"}}, Units: []Unit{{ID: "unit"}}}
	if _, err := w.savepointRecords(live, 0, nil); err != nil {
		t.Fatal(err)
	}
	// Both rows changed and now share a child. Only index 0 is writable.
	shared := map[string]int{"worker": 2}
	for i := range live.Cities {
		live.Cities[i].Specialists = shared
	}
	fork := func(s State) (State, error) {
		return w.savepointRecords(s, actorCities, actorRecordSet{actorCities: []int{0}})
	}
	trial, err := fork(live)
	if err != nil {
		t.Fatal(err)
	}
	trial.Cities[0].Specialists["worker"] = 4
	if shared["worker"] != 2 || trial.Cities[1].Specialists["worker"] != 2 {
		t.Fatal("selected writer borrowed a shared map")
	}
	if reflect.ValueOf(trial.Cities[1].Specialists).Pointer() != reflect.ValueOf(shared).Pointer() {
		t.Fatal("newly fixed read-only row copied back to caller")
	}
	live.Cities[1].ID = "invalid\xff"
	bad := live
	bad.Units = []Unit{{NativeMovement: &NativeUnitMovement{Current: math.NaN()}}}
	_, cold := copyOwnedStateFields(bad)
	_, err = fork(bad)
	if cold == nil || err == nil || cold.Error() != err.Error() {
		t.Fatalf("wrong failure: %v vs cold %v", err, cold)
	}
	retry, err := fork(live)
	if err != nil {
		t.Fatal(err)
	}
	if retry.Cities[1].ID != "invalid�" || live.Cities[1].ID != "invalid\xff" {
		t.Fatal("nonfixed row was lent or original changed")
	}
	retry.Cities[1].Specialists["worker"] = 5
	if shared["worker"] != 2 || w.base.Cities[1].Specialists["worker"] != 2 {
		t.Fatal("normalized result shares private or original storage")
	}
}
