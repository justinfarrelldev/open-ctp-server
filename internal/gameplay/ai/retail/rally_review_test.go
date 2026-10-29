package retail

import (
	"context"
	"testing"
)

func TestRallyCompletionDeduplicatesWrappedNeighborsAndKeepsExactFailure(t *testing.T) {
	grid := AnalysisGridConfig{Width: 1, Height: 4, Resolution: 1, WrapX: true, WrapY: true}
	agents := []RallyAgent{rallyAgentFixture("a", 0, 0), rallyAgentFixture("b", 0, 1), rallyAgentFixture("c", 0, 2), rallyAgentFixture("d", 0, 3)}
	result, err := AssessRallyCompletion(context.Background(), grid, agents)
	if err != nil || !result.Complete.Known || result.Complete.Value {
		t.Fatal("same wrapped cells counted repeatedly as three different army neighbors")
	}
	grid.Width = 4
	grid.WrapX = false
	grid.WrapY = false
	agents = agents[:2]
	agents[0].Position = RallyPosition{Known: true}
	agents[1].Position = RallyPosition{X: 3, Known: true}
	for index := range agents {
		agents[index].PositionFilled = RallyDecision{Known: true, Estimated: true}
	}
	result, err = AssessRallyCompletion(context.Background(), grid, agents)
	if err != nil || !result.Complete.Known || result.Complete.Value || result.Complete.Estimated {
		t.Fatal("certain non-adjacency inherited irrelevant fullness-estimate dependency")
	}
}
func TestRallyAdmissionRejectsInvalidResourcesGeometryAndCanceledEarlySuccess(t *testing.T) {
	grid := AnalysisGridConfig{Width: 4, Height: 1, Resolution: 1}
	a := rallyAgentFixture("a", 0, 0)
	if _, err := AssessRallyCompletion(nil, grid, []RallyAgent{a}); err == nil {
		t.Fatal("nil rally context accepted")
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if result, err := AssessRallyCompletion(cancelled, grid, []RallyAgent{a}); err == nil || result.Complete.Known {
		t.Fatal("canceled one-agent rally completed")
	}
	if _, err := AssessRallyCompletion(context.Background(), grid, []RallyAgent{a, a}); err == nil {
		t.Fatal("duplicate resource counted as adjacent army")
	}
	a.Units = 13
	if _, err := SelectRallyPartner(context.Background(), grid, []RallyAgent{a}, "a"); err == nil {
		t.Fatal("overfull native army admitted as rally partner")
	}
	a.Units = 1
	a.Position = RallyPosition{X: 2}
	if _, err := AssessRallyCompletion(context.Background(), grid, []RallyAgent{a}); err == nil {
		t.Fatal("unknown source geometry carried actual hidden coordinates")
	}
}
