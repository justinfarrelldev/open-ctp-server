package ai

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"testing"
)

func TestDiplomaticRegardSummaryKeepsPerEventTruncationAndBoundedMultiplicity(t *testing.T) {
	ctx := context.Background()
	var decays [retail.RegardCategoryCount]*retail.RegardDecay
	for n := range decays {
		decays[n] = &retail.RegardDecay{Positive: 0.5, Negative: 0.5}
	}
	var sum DiplomaticRegardSummary
	for n := 0; n < 9000; n++ {
		var err error
		sum, err = addSummarizedRegard(sum, retail.RegardMilitarySafety, retail.DiplomaticRegardEvent{Delta: -3, Turn: 2, Explanation: "attack"})
		if err != nil {
			t.Fatal(err)
		}
	}
	sum, view, err := recomputeSummarizedRegard(ctx, sum, retail.DiplomaticRegardRecompute{Round: 3, Decay: true, Base: 500, Decays: decays})
	if err != nil {
		t.Fatal(err)
	}
	if len(sum.Buckets) != 1 || sum.Buckets[0].Count != 9000 || sum.Buckets[0].Event.Delta != -1 || view.Effective != 0 {
		t.Fatal("per-event truncation -3*.5=-1, not aggregate -13500", sum, view)
	}
	sum, view, err = recomputeSummarizedRegard(ctx, sum, retail.DiplomaticRegardRecompute{Round: 4, Decay: true, Base: 500, Decays: decays})
	if err != nil || view.Effective != 500 || len(sum.Buckets) != 1 {
		t.Fatal("source zero survives until next decay", err)
	}
	sum, _, err = recomputeSummarizedRegard(ctx, sum, retail.DiplomaticRegardRecompute{Round: 5, Decay: true, Base: 500, Decays: decays})
	if err != nil || len(sum.Buckets) != 0 {
		t.Fatal("source zero removed before decay", err)
	}
}

func TestDiplomaticRegardSummaryPreservesActualPushFrontTieChronology(t *testing.T) {
	ctx := context.Background()
	var decays [retail.RegardCategoryCount]*retail.RegardDecay
	for n := range decays {
		decays[n] = &retail.RegardDecay{Positive: 1, Negative: 1}
	}
	summary := DiplomaticRegardSummary{LastDecayRound: -1}
	for n, reason := range []string{"first", "second", "first"} {
		var err error
		summary, err = addSummarizedRegard(summary, retail.RegardGold, retail.DiplomaticRegardEvent{Delta: -3, Turn: 2, Explanation: reason})
		if err != nil {
			t.Fatal(err)
		}
		_, view, err := recomputeSummarizedRegard(ctx, summary, retail.DiplomaticRegardRecompute{Round: 1, Base: 500, Decays: decays})
		if err != nil {
			t.Fatal(err)
		}
		if view.BestExplanation != reason {
			t.Fatal("AI027 stable source push_front callback order lost", n, summary, view)
		}
	}
	if len(summary.Buckets) != 2 || summary.Buckets[0].Count != 2 {
		t.Fatal("identical multiplicity failed to remain bounded", summary)
	}
}
