package engine

import (
	"context"
	"reflect"
	"testing"
)

func TestActorRecordJournalBranches(t *testing.T) {
	shared := map[string]int{"worker": 2}
	cities := make([]City, 2, 4)
	cities[0] = City{ID: "home", Specialists: shared}
	cities[1] = City{ID: "foreign", Specialists: shared}
	state := State{Cities: cities}
	var w LockedActorWriter
	fork := func(state State) State {
		t.Helper()
		next, err := w.savepointRecords(state, actorCities, actorRecordSet{actorCities: []int{0}})
		if err != nil {
			t.Fatal(err)
		}
		return next
	}
	a := fork(state)
	cold, err := copyOwnedStateFields(state)
	if err != nil || !reflect.DeepEqual(a, cold) {
		t.Fatal("codec mismatch", err)
	}
	if cap(a.Cities) != cap(cold.Cities) || &a.Cities[0] == &state.Cities[0] {
		t.Fatal("root storage not detached")
	}
	if reflect.ValueOf(a.Cities[1].Specialists).Pointer() != reflect.ValueOf(shared).Pointer() {
		t.Fatal("read record not lent")
	}
	a.Cities[0].Specialists["worker"]++
	b := fork(a)
	b.Cities[0].Specialists["worker"]++
	if shared["worker"] != 2 || a.Cities[0].Specialists["worker"] != 3 || b.Cities[0].Specialists["worker"] != 4 {
		t.Fatal("rollback aliases across entered branches")
	}
	state.Cities[1].ID = "\xff"
	c := fork(state)
	if c.Cities[1].ID != "�" || state.Cities[1].ID != "\xff" {
		t.Fatal("changed read record escaped codec")
	}
}

func TestActorRecordJournalNestedCapacity(t *testing.T) {
	state := State{Cities: []City{{ID: "city", Queue: make([]ProductionItem, 0, 4)}}}
	var w LockedActorWriter
	got, err := w.savepointRecords(state, 0, actorRecordSet{})
	cold, e := copyOwnedStateFields(state)
	if err != nil || e != nil || !reflect.DeepEqual(got, cold) || cap(got.Cities[0].Queue) != cap(cold.Cities[0].Queue) {
		t.Fatal("nested spare capacity escaped", err, e)
	}
}

// Construction staging and completion share the transaction journal, rather
// than each retaining an independent callback-specific fixed point.
func TestConstructionRecordSavepoint(t *testing.T) {
	s := phaseTailSession(t)
	s.sources.actorWriter = new(LockedActorWriter)
	s.state.Cities = []City{{ID: "home", OwnerID: s.actor, Specialists: map[string]int{"p": 1}}, {ID: "foreign", OwnerID: "other", Specialists: map[string]int{"p": 2}}}
	s.state.Units = []Unit{{ID: "untouched"}}
	trial, check, err := s.recordCallbackTrial(actorCities, actorRecordSet{actorCities: cityRecordIndices(s.state.Cities, s.actor)})
	if err != nil {
		t.Fatal(err)
	}
	cold, _, err := s.ownedCallbackTrial()
	if err != nil || !reflect.DeepEqual(trial.state, cold.state) {
		t.Fatal("construction trial mismatch", err)
	}
	trial.state.Cities[0].Specialists["p"]++
	if s.state.Cities[0].Specialists["p"] != 1 {
		t.Fatal("constructor wrote rollback world")
	}
	if reflect.ValueOf(trial.state.Cities[1].Specialists).Pointer() != reflect.ValueOf(s.state.Cities[1].Specialists).Pointer() {
		t.Fatal("foreign city graph copied")
	}
	if err := check(); err != nil {
		t.Fatal(err)
	}
}

func TestRecordCallbackColdBoundaries(t *testing.T) {
	for _, borrowed := range []bool{false, true} {
		s := phaseTailSession(t)
		s.sources.actorWriter = new(LockedActorWriter)
		s.state.Cities = []City{{ID: "city", Specialists: map[string]int{"p": 1}}}
		if borrowed {
			s.ctx = struct{ context.Context }{context.Background()}
		} else {
			s.sources.actorWriter = nil
		}
		next, check, err := s.recordCallbackTrial(0, nil)
		if err != nil {
			t.Fatal(err)
		}
		if reflect.ValueOf(next.state.Cities[0].Specialists).Pointer() == reflect.ValueOf(s.state.Cities[0].Specialists).Pointer() {
			t.Fatal("cold or borrowed ingress lent a world record")
		}
		s.state.Revision++
		if err := check(); err != ErrNativeSourceFrameUnavailable {
			t.Fatal("lost entered callback guard", err)
		}
	}
}

func TestActorRecordJournalNoncanonicalUnitSelector(t *testing.T) {
	state := State{Units: []Unit{{ID: "�", Effects: []Effect{{ID: "kept", Value: 1}}}}}
	var writer LockedActorWriter
	next, err := writer.savepointRecords(state, actorUnits, actorRecordSet{actorUnits: unitRecordIndices(state.Units, "\xff")})
	if err != nil {
		t.Fatal(err)
	}
	next.Units[0].Effects[0].Value++
	if state.Units[0].Effects[0].Value != 1 {
		t.Fatal("normalized selector wrote through its raw read record")
	}
}

func TestConstructionCityRecordSetOwnsSubjectBeforeAdmission(t *testing.T) {
	s := phaseTailSession(t)
	s.state.Cities = []City{{ID: "subject", OwnerID: "foreign", Specialists: map[string]int{"p": 1}}}
	s.state.NativeSourceTurn.Events.Current.SubjectID = "subject"
	var w LockedActorWriter
	next, err := w.savepointRecords(*s.state, actorCities, s.cityRecordSet())
	if err != nil {
		t.Fatal(err)
	}
	next.Cities[0].Specialists["p"]++
	if s.state.Cities[0].Specialists["p"] != 1 {
		t.Fatal("subject ownership depended on callback admission")
	}
}
