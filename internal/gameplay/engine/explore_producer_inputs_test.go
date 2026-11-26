package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

// Distinct slot readers are allowed to share a catalog kernel, not a row or clock.
func TestExploreProducerInputsAcrossSlots(t *testing.T) {
	s := capturedBatchState(t)
	r, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	program, err := r.NativeController.Program()
	if err != nil {
		t.Fatal(err)
	}
	var table exploreSweepProducers
	var previous []*exploreProducerInputs
	for _, slot := range s.NativeSourceTurn.Scheduler.Slots {
		for _, g := range slot.Goals {
			if g.Evaluation == nil || g.Evaluation.Explore == nil {
				continue
			}
			prep := nativeExploreStaticPreparation{producers: &table, runtime: r, rulesHash: s.Rules.ContentHash, scanProgram: program}
			refs := newNativeSchedulerReferenceValidator(s, g.Evaluation.Callback.Actor, r)
			check := func() error { return validateNativeSourceExploreDecisionWithRefs(g, &prep, refs) }
			if err := check(); err != nil {
				t.Fatal(err)
			}
			if prep.producer == nil {
				t.Fatal("did not bind producer")
			}
			var first *exploreProducerInputs
			for _, k := range previous {
				if k.matches(g.TypeID, g.Evaluation.Explore.Strategy) {
					first = k
					break
				}
			}
			if first == nil {
				previous = append(previous, prep.producer)
				break
			}
			if first != prep.producer {
				t.Fatal("duplicated same immutable producer")
			}
			e := *g.Evaluation
			d := *e.Explore
			e.Explore = &d
			g.Evaluation = &e
			d.Priority++
			if check() == nil {
				t.Fatal("accepted changed priority")
			}
			d.Priority--
			d.Strategy.Overlays = append([]string{}, d.Strategy.Overlays...)
			d.Strategy.Overlays[0] = "invalid"
			g.X = -1
			warm := check()
			cold := validateNativeSourceExploreDecisionWithRefs(g, nil, refs)
			if warm == nil || cold == nil || warm.Error() != cold.Error() {
				t.Fatalf("error order %v vs %v", warm, cold)
			}
			return
		}
	}
	t.Fatal("no repeated captured strategy")
}

// Time only the mandatory Explore inputs (single lane), not the rest of the
// scheduler. The unshared arm uses the previous lane-local reader and terms.
func BenchmarkCapturedExploreProducerScan(b *testing.B) {
	s := capturedBatchState(b)
	r, err := runtimeRulesForState(s)
	if err != nil {
		b.Fatal(err)
	}
	program, err := r.NativeController.Program()
	if err != nil {
		b.Fatal(err)
	}
	for _, tc := range []struct {
		name              string
		share, rows, cold bool
	}{{name: "lane-reader"}, {name: "sweep-producers", share: true}, {name: "cold-rows", share: true, rows: true, cold: true}, {name: "warm-rows", share: true, rows: true}} {
		b.Run(tc.name, func(b *testing.B) {
			var rows, keys, representatives, reused int
			var windows [rules.OriginalMaxPlayers]exploreRowWindow
			b.ReportAllocs()
			for range b.N {
				var table exploreSweepProducers
				prep := nativeExploreStaticPreparation{runtime: r, rulesHash: s.Rules.ContentHash, scanProgram: program}
				if tc.share {
					prep.producers = &table
				}
				rows, keys, representatives, reused = 0, 0, 0, 0
				for si, slot := range s.NativeSourceTurn.Scheduler.Slots {
					if tc.cold {
						windows[si].recent.Store(nil)
					}
					var refs *nativeSchedulerReferenceValidator
					for _, goals := range [][]NativeSourceGoal{slot.Goals, slot.NewGoals} {
						for i := 0; i < len(goals); i++ {
							g := goals[i]
							if g.Evaluation == nil || g.Evaluation.Explore == nil {
								continue
							}
							if refs == nil {
								refs = newNativeSchedulerReferenceValidator(s, g.Evaluation.Callback.Actor, r)
								refs.scanProgram = program
							}
							representatives++
							if tc.rows {
								n, k, err := windows[si].validate(goals[i:], &prep, refs)
								if err != nil {
									b.Fatal(err)
								}
								rows += n
								reused += k
								i += n - 1
								continue
							}
							if err := validateNativeSourceExploreDecisionWithRefs(g, &prep, refs); err != nil {
								b.Fatal(err)
							}
							rows++
						}
					}
				}
				for _, k := range table.entries {
					if k != nil {
						keys++
					}
				}
			}
			b.ReportMetric(float64(rows), "rows/sweep")
			b.ReportMetric(float64(representatives), "full-checks/sweep")
			b.ReportMetric(float64(rows-reused), "priority-replays/sweep")
			if tc.share {
				b.ReportMetric(float64(keys), "producers/sweep")
			}
		})
	}
}

func TestExploreProducerRequiresSweepRules(t *testing.T) {
	s := capturedBatchState(t)
	r, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	program, err := r.NativeController.Program()
	if err != nil {
		t.Fatal(err)
	}
	prep := nativeExploreStaticPreparation{runtime: r, rulesHash: s.Rules.ContentHash, scanProgram: program, producers: &exploreSweepProducers{}}
	for _, slot := range s.NativeSourceTurn.Scheduler.Slots {
		for _, g := range slot.Goals {
			if g.Evaluation == nil || g.Evaluation.Explore == nil {
				continue
			}
			actor := g.Evaluation.Callback.Actor
			check := func(runtime *rules.RuntimeRules, hash string, prep *nativeExploreStaticPreparation) error {
				return validateHistoricalExploreDecision(g, actor, s.Topology, hash, runtime, prep)
			}
			if err := check(r, s.Rules.ContentHash, &prep); err != nil {
				t.Fatal(err)
			}
			other := *r
			other.Orders = nil
			for _, bad := range []struct {
				runtime *rules.RuntimeRules
				hash    string
			}{{&other, s.Rules.ContentHash}, {r, "invalid"}} {
				warm, cold := check(bad.runtime, bad.hash, &prep), check(bad.runtime, bad.hash, nil)
				if warm == nil || cold == nil || warm.Error() != cold.Error() {
					t.Fatalf("wrong rules bound to producer: warm %v vs cold %v", warm, cold)
				}
			}
			return
		}
	}
	t.Fatal("missing captured goal")
}
