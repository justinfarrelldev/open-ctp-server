package engine

import "testing"

func TestCapturedExploreRowSeal(t *testing.T) {
	s := capturedBatchState(t)
	r, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	program, err := r.NativeController.Program()
	if err != nil {
		t.Fatal(err)
	}
	for _, slot := range s.NativeSourceTurn.Scheduler.Slots {
		for i, g := range slot.Goals {
			if g.Evaluation == nil || g.Evaluation.Explore == nil {
				continue
			}
			rows := slot.Goals[i:]
			var seal exploreRowWindow
			scan := func() (int, int, error) {
				prep := nativeExploreStaticPreparation{producers: &exploreSweepProducers{}, runtime: r, rulesHash: s.Rules.ContentHash, scanProgram: program}
				refs := newNativeSchedulerReferenceValidator(s, g.Evaluation.Callback.Actor, r)
				refs.scanProgram = program
				return seal.validate(rows, &prep, refs)
			}
			n, saved, err := scan()
			if err != nil || saved != 0 || n < 32 {
				t.Fatalf("cold %d %d %v", n, saved, err)
			}
			nn, saved, err := scan()
			if nn != n || saved != n-1 || err != nil {
				t.Fatalf("warm %d %d %v", nn, saved, err)
			}
			// Widening the map can leave all these scalar results valid, but
			// cannot reuse an arithmetic proof bound to its old width.
			grid := *s.Topology
			grid.Width++
			original := s.Topology
			s.Topology = &grid
			if _, hits, _ := scan(); hits != 0 {
				t.Fatalf("reused %d priorities on changed geometry", hits)
			}
			s.Topology = original
			if _, _, err := scan(); err != nil {
				t.Fatal(err)
			}
			mid := &rows[n/2]
			mid.Evaluation.Explore.Priority++
			if _, _, err := scan(); err == nil {
				t.Fatal("changed priority accepted")
			}
			mid.Evaluation.Explore.Priority--
			mid.Evaluation.Explore.MapCallback.EventSerial = 0
			if prefix, _, err := scan(); err != nil || prefix != n/2 {
				t.Fatalf("malformed row not returned to ordered dispatch %d %v", prefix, err)
			}
			rows = rows[n/2:]
			if _, _, err := scan(); err == nil {
				t.Fatal("bad map callback accepted")
			}
			rows = slot.Goals[i:]
			s.NativeSourceTurn.Events.NextSerial = g.Evaluation.Callback.EventSerial
			if _, _, err := scan(); err == nil {
				t.Fatal("bad live clock accepted")
			}
			return
		}
	}
	t.Fatal("missing captured run")
}

func TestSameExploreRunInputs(t *testing.T) {
	g := NativeSourceGoal{Evaluation: &NativeSourceGoalEvaluation{Unavailable: "unobserved-target", Explore: &NativeSourceExploreDecision{Estimated: true}}}
	for _, tc := range []struct {
		name   string
		change func(*NativeSourceGoal)
	}{
		{"unavailable", func(next *NativeSourceGoal) { next.Evaluation.Unavailable = "other" }},
		{"mixed hut", func(next *NativeSourceGoal) { next.Evaluation.Hut = &NativeSourceHutDecision{} }},
		{"mixed city", func(next *NativeSourceGoal) { next.Evaluation.CityDecision = &NativeSourceCityDecision{} }},
		{"settlement decision", func(next *NativeSourceGoal) { next.Evaluation.SettlementDecision = &NativeSourceSettlementDecision{} }},
		{"priority knowledge", func(next *NativeSourceGoal) { next.Evaluation.RawPriority = new(int64) }},
		{"goal definition", func(next *NativeSourceGoal) { next.TypeID = "different" }},
		{"historical strategy", func(next *NativeSourceGoal) { next.Evaluation.Explore.Strategy.Overlays = []string{} }},
		{"historical anchor", func(next *NativeSourceGoal) { next.Evaluation.Explore.HomeY++ }},
		{"witness", func(next *NativeSourceGoal) { next.Evaluation.Explore.NeededWitness.Attack++ }},
		{"map clock", func(next *NativeSourceGoal) { next.Evaluation.Explore.MapCallback.FrameGeneration++ }},
		{"live writer", func(next *NativeSourceGoal) { next.Evaluation.Callback.EventSerial++ }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			next := g
			e, d := *g.Evaluation, *g.Evaluation.Explore
			next.Evaluation = &e
			e.Explore = &d
			next.X++
			d.Priority++
			if !sameExploreRunInputs(&g, &next) {
				t.Fatal("coordinates and priority are distinct operands")
			}
			tc.change(&next)
			if sameExploreRunInputs(&g, &next) {
				t.Fatal("changed run dependency accepted")
			}
		})
	}
}
