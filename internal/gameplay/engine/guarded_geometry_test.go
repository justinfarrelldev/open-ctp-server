package engine

import (
	"bytes"
	"slices"
	"testing"
)

func TestGuardSeparatesHumanSortGeometry(t *testing.T) {
	geo := make([]nativeHumanSortPoint, 1000)
	for i := range geo {
		geo[i] = nativeHumanSortPoint{"\xffpoint", i, 4}
	}
	mk := func(p []nativeHumanSortPoint) *NativeSourceHumanSort {
		return &NativeSourceHumanSort{Provenance: &NativeSourceHumanSortProvenance{Geometry: sealSortGeometry(p)}}
	}
	w := &NativeSourceSchedulerWork{HumanSort: mk(geo), HumanSortHistory: []*NativeSourceHumanSort{mk(slices.Clone(geo)), mk(nil)}}
	s := State{NativeSourceTurn: &NativeSourceTurnState{Scheduler: &NativeSourceSchedulerState{Slots: []NativeSourceSchedulerSlot{{Work: w}}}}}
	g, err := captureGuardedWorld(s, nil)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(g.rest, []byte(`\ufffdpoint`)) {
		t.Fatal("guard still marshaled every geometry row")
	}
	check := func(want bool) {
		t.Helper()
		got, e := g.matches(s, nil)
		if e != nil || got != want {
			t.Fatal(got, e)
		}
	}
	check(true)
	geo[1].ID = "\xfepoint"
	w.HumanSort.Provenance.Geometry = sealSortGeometry(geo)
	check(true)
	geo[1].X++
	w.HumanSort.Provenance.Geometry = sealSortGeometry(geo)
	check(false)
	geo[1].X--
	w.HumanSort.Provenance.Geometry = sealSortGeometry(geo)
	w.HumanSortHistory[0], w.HumanSortHistory[1] = w.HumanSortHistory[1], w.HumanSortHistory[0]
	check(false)
	if w.HumanSort.Provenance.Geometry.len() != 1000 {
		t.Fatal("guard changed source")
	}
}
