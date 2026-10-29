package retail

import (
	"context"
	"errors"
	"math"
	"testing"
)

func TestSettlementScoringAdmissionCancellationAndOwnedResults(t *testing.T) {
	for _, mutate := range []func(*SettlementObservation){func(o *SettlementObservation) { o.Cells[0].X = -1 }, func(o *SettlementObservation) { o.Cells = append(o.Cells, o.Cells[0]) }, func(o *SettlementObservation) { value := int64(math.MaxInt32) + 1; o.Cells[0].Score = &value }, func(o *SettlementObservation) {
		radius := -1
		o.Cities = []SettlementObservedCity{{ID: "city", InfluenceRadius: &radius}}
	}} {
		frame := settlementScoringFixture(9, 9)
		mutate(&frame)
		if _, err := EvaluateSettlementCandidates(context.Background(), frame, scoringArea(t, frame.Grid, 4, 4), 4); err == nil {
			t.Fatal("invalid settlement frame admitted")
		}
	}
	frame := settlementScoringFixture(9, 9)
	ctx := &cancelAfterFirstCheck{Context: context.Background()}
	if _, err := EvaluateSettlementCandidates(ctx, frame, scoringArea(t, frame.Grid, 4, 4), 4); !errors.Is(err, context.Canceled) {
		t.Fatalf("scoring cancellation=%v", err)
	}
	for i := range frame.Cells {
		value := int64(math.MaxInt32)
		frame.Cells[i].Score = &value
	}
	if _, err := EvaluateSettlementCandidates(context.Background(), frame, scoringArea(t, frame.Grid, 4, 4), 4); err == nil {
		t.Fatal("source footprint integer overflow accepted")
	}
	frame = settlementScoringFixture(9, 9)
	frame.Cells[2*9+4].Stale = true
	candidates, err := EvaluateSettlementCandidates(context.Background(), frame, scoringArea(t, frame.Grid, 4, 4), 4)
	if err != nil {
		t.Fatal(err)
	}
	selected, err := SelectSettlementTargets(context.Background(), frame.Grid, candidates, SettlementPolicy{})
	if err != nil || len(selected.Targets) != 1 || !selected.Targets[0].BasedOnMemory {
		t.Fatal("memory provenance lost in selection")
	}
	*candidates[0].Value = 0
	if selected.Targets[0].Value != 132 {
		t.Fatal("target aliases score candidate")
	}
}
