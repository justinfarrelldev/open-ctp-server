package engine

import (
	"fmt"
	"testing"
)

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

// Each game owns its rows and rule graph. Swapping two complete positions
// changes the numeric receipt without changing either row's historical facts.
func TestCapturedExploreWindowReplacement(t *testing.T) {
	var window exploreRowWindow
	type game struct {
		rows []NativeSourceGoal
		scan func(*exploreRowWindow) error
	}
	var games [2]game
	for k := range games {
		state := capturedBatchState(t)
		if k != 0 {
			state = forkSchedulerWindowGame(t, state)
		}
		runtime, err := runtimeRulesForState(state)
		if err != nil {
			t.Fatal(err)
		}
		program, err := runtime.NativeController.Program()
		if err != nil {
			t.Fatal(err)
		}
		var rows []NativeSourceGoal
		for _, slot := range state.NativeSourceTurn.Scheduler.Slots {
			for i, g := range slot.Goals {
				if g.Evaluation != nil && g.Evaluation.Explore != nil && len(slot.Goals)-i >= 32 {
					rows = slot.Goals[i : i+32]
					break
				}
			}
			if rows != nil {
				break
			}
		}
		if rows == nil {
			t.Fatal("missing captured Explore rows")
		}
		if k == 1 {
			rows[1], rows[2] = rows[2], rows[1]
		}
		games[k] = game{rows, func(w *exploreRowWindow) error {
			prep := nativeExploreStaticPreparation{runtime: runtime, rulesHash: state.Rules.ContentHash, scanProgram: program}
			refs := newNativeSchedulerReferenceValidator(state, rows[0].Evaluation.Callback.Actor, runtime)
			refs.scanProgram = program
			if w != nil {
				prep.producers = &exploreSweepProducers{}
			}
			for i := 0; i < len(rows); {
				if w == nil { // Ordinary Explore dispatch: no run grouping, producer or numeric seal.
					if err := validateNativeSourceExploreDecisionWithRefs(rows[i], &prep, refs); err != nil {
						return err
					}
					i++
					continue
				}
				n, _, err := w.validate(rows[i:], &prep, refs)
				if err != nil {
					return err
				}
				i += n
			}
			return nil
		}}
		old := window.recent.Load()
		if err := games[k].scan(nil); err != nil {
			t.Fatal(err)
		}
		if err := games[k].scan(&window); err != nil {
			t.Fatal(err)
		}
		if old == window.recent.Load() {
			t.Fatal("different evidence did not replace the seal")
		}
	}
	for k, g := range games {
		t.Run(fmt.Sprint(k), func(t *testing.T) {
			t.Parallel()
			for range 3 {
				if err := g.scan(&window); err != nil {
					t.Fatal(err)
				}
				// Distinct errors: an incorrect priority must win before a later row
				// masquerading as observed source knowledge, on a miss or a hit.
				later := g.rows[17].Evaluation
				later.RawPriority = new(int64)
				second := g.scan(nil)
				g.rows[16].Evaluation.Explore.Priority++
				first := g.scan(nil)
				if first == nil || second == nil || first.Error() == second.Error() {
					t.Fatalf("faults not distinguishable: %v / %v", first, second)
				}
				for _, w := range []*exploreRowWindow{{}, &window} {
					if got := g.scan(w); got == nil || got.Error() != first.Error() {
						t.Fatalf("got %v, row-by-row %v", got, first)
					}
				}
				g.rows[16].Evaluation.Explore.Priority--
				if got := g.scan(&window); got == nil || got.Error() != second.Error() {
					t.Fatalf("mixed row: got %v want %v", got, second)
				}
				later.RawPriority = nil
			}
		})
	}
}
