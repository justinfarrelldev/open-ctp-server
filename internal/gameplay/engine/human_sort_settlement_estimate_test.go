package engine

import "testing"

func TestHumanSortSettledFootprintRetainsObserverEstimate(t *testing.T) {
	p := &NativeSourceHumanSortProvenance{
		Map:    &NativeParticipantMapAnalysis{Cells: []NativeObservedAnalysisCell{{X: 2, Y: 3}}},
		Cities: []nativeHumanSortCity{{ID: "own-city"}},
	}
	goal := NativeSourceGoal{X: 2, Y: 3, Evaluation: &NativeSourceGoalEvaluation{Settlement: &NativeSourceSettlementEvaluation{Estimated: true}}}
	if err := nativeSourceHumanSortGoalMap(p, goal); err != nil {
		t.Fatalf("retained current city estimate failed: %v", err)
	}
	goal.Evaluation.Settlement.Estimated = false
	if err := nativeSourceHumanSortGoalMap(p, goal); err == nil {
		t.Fatal("populated footprint passed as an exact unestimated Map value")
	}
}
