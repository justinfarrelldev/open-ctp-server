package engine

import "testing"

func TestHumanSortBoundsReadUsesHistoricalInput(t *testing.T) {
	s := capturedBatchState(t)
	for _, slot := range s.NativeSourceTurn.Scheduler.Slots {
		if slot.Work == nil || slot.Work.HumanSort == nil {
			continue
		}
		p := *slot.Work.HumanSort.Provenance
		for _, g := range p.Goals {
			if g.Evaluation == nil || g.Evaluation.Explore == nil {
				continue
			}
			var read humanSortBoundsRead
			if err := read.validateGoalMap(&p, g); err != nil {
				t.Fatal(err)
			}
			if !read.ready {
				t.Fatal("not prepared")
			}
			e := *g.Evaluation
			d := *e.Explore
			e.Explore = &d
			g.Evaluation = &e
			d.HomeX++
			if read.validateGoalMap(&p, g) == nil {
				t.Fatal("accepted changed home")
			}
			d.HomeX--
			p.Bounds.Bounds.Version = "wrong"
			warm, cold := read.validateGoalMap(&p, g), nativeSourceHumanSortGoalMap(&p, g)
			if warm == nil || cold == nil || warm.Error() != cold.Error() {
				t.Fatalf("warm %v, cold %v", warm, cold)
			}
			return
		}
	}
	t.Fatal("missing retained Sort")
}
