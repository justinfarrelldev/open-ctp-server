package retail

import (
	"context"
	"fmt"
	"reflect"
	"testing"
)

func TestResearchOfferRankSlotsMatchAllSmallStableDeletionHistories(t *testing.T) {
	var walk func([]int, []int)
	walk = func(alive, history []int) {
		slots := newResearchOfferSlots(len(alive) + len(history))
		expected := make([]int, len(alive)+len(history))
		for i := range expected {
			expected[i] = i
		}
		for _, rank := range history {
			want := expected[rank]
			if got := slots.remove(rank); got != want {
				t.Fatal("rank-select differs from safe native stable uint32 deletion", history, got, want)
			}
			expected = append(expected[:rank], expected[rank+1:]...)
		}
		if len(alive) == 0 {
			return
		}
		for rank := range alive {
			next := append([]int(nil), alive...)
			next = append(next[:rank], next[rank+1:]...)
			walk(next, append(append([]int(nil), history...), rank))
		}
	}
	for n := 1; n <= 7; n++ {
		alive := make([]int, n)
		for i := range alive {
			alive[i] = i
		}
		walk(alive, nil)
	}
}
func TestResearchOffersZeroMinimumSaturationWideHistogramAndCancellation(t *testing.T) {
	in := researchOfferFixture()
	in.MinChoices = 0
	out, err := ResetResearchOffers(context.Background(), in, func(int) (int, error) {
		t.Fatal("zero min ordinary cutoff should not draw without max-age bucket")
		return 0, nil
	})
	if err != nil || !reflect.DeepEqual(out.Ages, []uint16{2, 2, 2, 2, 2, 2}) || !reflect.DeepEqual(out.Offered, []bool{false, false, false, false, false, false}) {
		t.Fatal("source zero-choice cutoff/aging", out, err)
	}
	in = researchOfferFixture()
	in.MinChoices = 5
	in.Ages = []uint16{1000, 999, 1000, 999, 1000, 999}
	draws := 0
	out, err = ResetResearchOffers(context.Background(), in, func(n int) (int, error) { draws++; return n - 1, nil })
	if err != nil || draws != 1 || out.Offered[5] || out.Ages[5] != 1000 {
		t.Fatal("saturation/last-rank prune", out, err)
	}
	const n = 65536
	in = ResearchOfferInput{MinChoices: n - 1, JustGot: -1, Ages: make([]uint16, n), Advances: make([]ResearchOfferAdvance, n)}
	for i := range in.Advances {
		in.Advances[i] = ResearchOfferAdvance{ID: fmt.Sprint(i), AgeAllowed: true, ModAllowed: true}
	}
	draws = 0
	out, err = ResetResearchOffers(context.Background(), in, func(bound int) (int, error) {
		draws++
		if bound != n {
			t.Fatal("uint16 count overflow", bound)
		}
		return n - 1, nil
	})
	count := 0
	for _, offered := range out.Offered {
		if offered {
			count++
		}
	}
	if err != nil || draws != 1 || count != n-1 || out.Ages[n-1] != 1 {
		t.Fatal("native histogram narrowing excluded", count, draws, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	out, err = ResetResearchOffers(ctx, researchOfferFixture(), func(int) (int, error) { cancel(); return 0, nil })
	if err != context.Canceled || len(out.Ages) != 0 || len(out.Offered) != 0 {
		t.Fatal("canceled RNG continuation exposed partial research offerings", err)
	}
}
func TestResearchOffersBoundAggregatePrerequisiteWorkBeforeRNG(t *testing.T) {
	in := researchOfferFixture()
	in.Advances[0].Prerequisites = make([]int, (1<<20)/2+1)
	in.Advances[1].Prerequisites = make([]int, (1<<20)/2+1)
	if _, err := ResetResearchOffers(context.Background(), in, func(int) (int, error) { t.Fatal("over-bound prerequisite frame consumed RNG"); return 0, nil }); err == nil {
		t.Fatal("aggregate prerequisite edges left unbounded")
	}
}

func BenchmarkResearchOffersPruneAlmostAll(b *testing.B) {
	for _, n := range []int{1000, 10000, 100000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			in := ResearchOfferInput{MinChoices: 1, JustGot: -1, Ages: make([]uint16, n), Advances: make([]ResearchOfferAdvance, n)}
			for i := range in.Advances {
				in.Advances[i] = ResearchOfferAdvance{ID: fmt.Sprint(i), AgeAllowed: true, ModAllowed: true}
			}
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				if _, err := ResetResearchOffers(context.Background(), in, func(bound int) (int, error) { return bound / 2, nil }); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
