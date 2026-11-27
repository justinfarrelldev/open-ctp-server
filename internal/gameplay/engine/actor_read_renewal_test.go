package engine

import "testing"

func TestRollbackReadsRenewChangedSection(t *testing.T) {
	state := State{Fog: []FogObservation{{PlayerID: "p", TileID: "one"}}}
	var w LockedActorWriter
	read := func() State {
		t.Helper()
		next, err := w.savepointRecords(state, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		return next
	}
	read()
	state.Fog[0].TileID = "two"
	first := read()
	state = first
	second := read()
	if &first.Fog[0] != &second.Fog[0] {
		t.Fatal("unchanged read-only fog was recopied")
	}
	second.Fog[0].TileID = "three"
	if w.base.Fog[0].TileID != "two" {
		t.Fatal("fog comparison image stale or shared with output")
	}
}

// A fixed point is evidence about a codec copy, not a claim that a borrowed
// row never changes. Change a previously read row, read twice, then write it.
func TestRollbackReadsRenewChangedRecords(t *testing.T) {
	live, err := copyOwnedStateFields(State{Cities: []City{{ID: "c", Specialists: map[string]int{"w": 1}}}, Armies: []Army{{ID: "a", UnitIDs: []string{"u"}}}})
	if err != nil {
		t.Fatal(err)
	}
	var w LockedActorWriter
	fork := func(s State, writes actorBranches) State {
		t.Helper()
		out, err := w.savepointRecords(s, writes, nil)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	fork(live, 0)
	live.Cities[0].Specialists["w"] = 2
	live.Armies[0].UnitIDs[0] = "other"
	first := fork(live, 0)
	second := fork(first, 0)
	if &second.Cities[0] != &first.Cities[0] || &second.Armies[0] != &first.Armies[0] {
		t.Error("unchanged read-only callback recopied renewed collection")
	}
	child := fork(second, actorCities|actorArmies)
	child.Cities[0].Specialists["w"] = 3
	child.Armies[0].UnitIDs[0] = "written"
	if first.Cities[0].Specialists["w"] != 2 || first.Armies[0].UnitIDs[0] != "other" {
		t.Fatal("writable callback leaked into rollback state")
	}
	second.Cities[0].Specialists["w"] = 7
	second.Armies[0].UnitIDs[0] = "mutated"
	if w.base.Cities[0].Specialists["w"] != 2 || w.base.Armies[0].UnitIDs[0] != "other" {
		t.Fatal("private read image stale or published to callback")
	}
}
