package engine

import (
	"context"
	"testing"
)

func TestHistoricalExploreTermsStillCheckRow(t *testing.T) { exerciseExploreTerms(t, nil) }
func BenchmarkHistoricalExploreTerms(b *testing.B)         { exerciseExploreTerms(b, b) }
func exerciseExploreTerms(t testing.TB, b *testing.B) {
	s := capturedBatchState(t)
	r, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	p, err := r.NativeController.Program()
	if err != nil {
		t.Fatal(err)
	}
	prep := nativeExploreStaticPreparation{runtime: r, scanProgram: p, rulesHash: s.Rules.ContentHash}
	pol, err := prep.policies(s.Rules.ContentHash, r, p)
	if err != nil {
		t.Fatal(err)
	}
	for _, slot := range s.NativeSourceTurn.Scheduler.Slots {
		for _, g := range slot.Goals {
			if g.Evaluation == nil || g.Evaluation.Explore == nil {
				continue
			}
			d := *g.Evaluation.Explore
			reader, _ := prep.goalReader(pol, g.TypeID)
			eval := func(g NativeSourceGoal) error {
				v, w, err := reader.decisionValues(context.Background(), s.Topology, g, d, p, &prep)
				if err == nil && (v != d.Priority || w != d.NeededWitness) {
					t.Fatal("different historical estimate")
				}
				return err
			}
			if err := eval(g); err != nil {
				t.Fatal(err)
			}
			if reader.terms.strategy == nil {
				t.Fatal("did not retain compiled terms")
			}
			if b != nil {
				for _, cold := range []bool{true, false} {
					name := "warm"
					if cold {
						name = "fresh"
					}
					b.Run(name, func(b *testing.B) {
						for i := 0; i < b.N; i++ {
							if cold {
								reader.terms = exploreStaticTerms{}
							}
							if err := eval(g); err != nil {
								b.Fatal(err)
							}
						}
					})
				}
			}
			g.X = -1
			if err := eval(g); err == nil {
				t.Fatal("admitted out-of-bounds goal on hit")
			}
			return
		}
	}
	t.Fatal("missing captured goal")
}
