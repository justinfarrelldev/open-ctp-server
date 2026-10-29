package retail

import (
	"context"
	"strconv"
	"testing"
)

func settlementScoringFixture(width, height int) SettlementObservation {
	frame := SettlementObservation{Grid: AnalysisGridConfig{Width: width, Height: height, Resolution: 1}}
	for x := 0; x < width; x++ {
		for y := 0; y < height; y++ {
			score := int64(10)
			frame.Cells = append(frame.Cells, SettlementObservedCell{ID: strconv.Itoa(x) + "," + strconv.Itoa(y), X: x, Y: y, Score: &score, Land: true, LandKnown: true})
		}
	}
	return frame
}
func scoringArea(t *testing.T, config AnalysisGridConfig, x, y int) *EmpireBounds {
	t.Helper()
	area, err := RestoreEmpireBounds(EmpireBoundsCheckpoint{Version: EmpireBoundsVersion, Grid: config, Initialized: true, XStart: x, XLength: 1, YStart: y, YLength: 1})
	if err != nil {
		t.Fatal(err)
	}
	return area
}
func TestSettlementFootprintSourceScoreAndUnknownFacts(t *testing.T) {
	// Source ComputeSettleValue sums Cell::GetScore in minimum-radius2/squared4.
	// Rectangular server geometry remains pinned:13 distinct cells in that disk.
	frame := settlementScoringFixture(9, 9)
	area := scoringArea(t, frame.Grid, 4, 4)
	result, err := EvaluateSettlementCandidates(context.Background(), frame, area, 4)
	if err != nil || len(result) != 1 || result[0].Value == nil || *result[0].Value != 130 || !result[0].CanSettle || result[0].ContinentID == nil {
		t.Fatalf("source footprint=%+v %v", result, err)
	}
	for i := range frame.Cells {
		if frame.Cells[i].X == 2 && frame.Cells[i].Y == 4 {
			frame.Cells[i].Score = nil
		}
	}
	result, err = EvaluateSettlementCandidates(context.Background(), frame, area, 4)
	if err != nil || result[0].Value != nil {
		t.Fatal("unknown footprint cell was filled as zero/hidden score")
	}
}
func TestSettlementScoringActualCityCenterAndFreshExclusions(t *testing.T) {
	// AI-020: center must remain the actual city, not the invalidation iterator's
	// final cell. Rebuilding after known removal must remove obsolete exclusion.
	frame := settlementScoringFixture(11, 11)
	radius := 0
	frame.Cities = []SettlementObservedCity{{ID: "city", X: 4, Y: 4, InfluenceRadius: &radius}}
	area := scoringArea(t, frame.Grid, 6, 4)
	result, err := EvaluateSettlementCandidates(context.Background(), frame, area, 4)
	if err != nil || !result[0].CanSettle || result[0].Value == nil || *result[0].Value != 65 {
		t.Fatalf("actual-center penalty=%+v %v", result, err)
	}
	radius = 1
	result, err = EvaluateSettlementCandidates(context.Background(), frame, area, 4)
	if err != nil || result[0].CanSettle {
		t.Fatal("source doubled influence exclusion not applied")
	}
	frame.Cities = nil
	result, err = EvaluateSettlementCandidates(context.Background(), frame, area, 4)
	if err != nil || !result[0].CanSettle || result[0].Value == nil || *result[0].Value != 130 {
		t.Fatal("removed city left stale invalidation/penalty")
	}
	frame.Cities = []SettlementObservedCity{{ID: "unknown-radius", X: 4, Y: 4}}
	result, err = EvaluateSettlementCandidates(context.Background(), frame, area, 4)
	if err != nil || result[0].Value != nil {
		t.Fatal("unknown city size fabricated eligibility")
	}
}
func TestSettlementScoringBordersWrappingAndLastSeenMemory(t *testing.T) {
	frame := settlementScoringFixture(9, 9)
	area := scoringArea(t, frame.Grid, 1, 4)
	result, err := EvaluateSettlementCandidates(context.Background(), frame, area, 4)
	if err != nil || result[0].CanSettle {
		t.Fatal("off-map footprint accepted as a full site")
	}
	frame.Grid.WrapX = true
	area = scoringArea(t, frame.Grid, 1, 4)
	result, err = EvaluateSettlementCandidates(context.Background(), frame, area, 4)
	if err != nil || !result[0].CanSettle || result[0].Value == nil || *result[0].Value != 130 {
		t.Fatal("known seam footprint not normalized")
	}
	for i := range frame.Cells {
		if frame.Cells[i].X == 8 && frame.Cells[i].Y == 4 {
			frame.Cells[i].Stale = true
		}
	}
	result, err = EvaluateSettlementCandidates(context.Background(), frame, area, 4)
	if err != nil || result[0].Value == nil || !result[0].BasedOnMemory {
		t.Fatal("authorized last-seen score lost provenance")
	}
	tiny := settlementScoringFixture(3, 3)
	tiny.Grid.WrapX = true
	tiny.Grid.WrapY = true
	result, err = EvaluateSettlementCandidates(context.Background(), tiny, scoringArea(t, tiny.Grid, 1, 1), 4)
	if err != nil || result[0].Value == nil || *result[0].Value != 90 {
		t.Fatalf("tiny wrapped footprint counted duplicate physical cells: %+v %v", result, err)
	}
}
