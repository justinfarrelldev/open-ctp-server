package retail

import (
	"context"
	"fmt"
	"testing"
)

func rallyAgentFixture(id string, x, y int) RallyAgent {
	return RallyAgent{ID: id, Units: 12, Position: RallyPosition{X: x, Y: y, Known: true}, PositionFilled: RallyDecision{Value: true, Known: true}}
}

// CTPGoal::RallyComplete: at most one unfilled cell and each live army has
// min(3, other live armies) actual neighbors. AI-040 fixes outer-agent typo and
// sint8 counts. These are source predicates, not original-binary certification.
func TestRallyCompleteUsesOtherArmyPositionsAndWideCounts(t *testing.T) {
	grid := AnalysisGridConfig{Width: 300, Height: 2, Resolution: 1}
	square := []RallyAgent{rallyAgentFixture("a", 0, 0), rallyAgentFixture("b", 1, 0), rallyAgentFixture("c", 0, 1), rallyAgentFixture("d", 1, 1)}
	result, err := AssessRallyCompletion(context.Background(), grid, square)
	if err != nil || !result.Complete.Known || !result.Complete.Value || result.Complete.Estimated {
		t.Fatalf("four full adjacent armies did not rally: %+v %v", result, err)
	}
	square[0].PositionFilled = RallyDecision{Known: true}
	result, err = AssessRallyCompletion(context.Background(), grid, square)
	if err != nil || !result.Complete.Known || !result.Complete.Value {
		t.Fatal("native one partial position allowance lost")
	}
	square[1].PositionFilled = RallyDecision{Known: true}
	result, err = AssessRallyCompletion(context.Background(), grid, square)
	if err != nil || !result.Complete.Known || result.Complete.Value {
		t.Fatal("two partial positions completed rally")
	}
	wide := make([]RallyAgent, 130)
	for index := range wide {
		wide[index] = rallyAgentFixture(fmt.Sprintf("agent-%d", index), 2*index, 0)
	}
	result, err = AssessRallyCompletion(context.Background(), grid, wide)
	if err != nil || !result.Complete.Known || result.Complete.Value || result.Work > uint64(12*len(wide)) {
		t.Fatal("narrow counter wrap or quadratic source neighbor scanning survived")
	}
}
func TestRallyCompletePreservesUnknownAndEstimatedFullnessWithoutHiddenFacts(t *testing.T) {
	grid := AnalysisGridConfig{Width: 4, Height: 2, Resolution: 1}
	agents := []RallyAgent{rallyAgentFixture("a", 0, 0), rallyAgentFixture("b", 1, 0), rallyAgentFixture("c", 0, 1), rallyAgentFixture("d", 1, 1)}
	agents[0].PositionFilled = RallyDecision{}
	result, err := AssessRallyCompletion(context.Background(), grid, agents)
	if err != nil || !result.Complete.Known || !result.Complete.Value {
		t.Fatal("one unknown fullness unnecessarily defeated independent at-most-one partial gate")
	}
	agents[1].PositionFilled = RallyDecision{}
	result, err = AssessRallyCompletion(context.Background(), grid, agents)
	if err != nil || result.Complete.Known {
		t.Fatal("two unknown fullness facts became complete/failed")
	}
	agents[0].PositionFilled = RallyDecision{Value: true, Known: true, Estimated: true}
	result, err = AssessRallyCompletion(context.Background(), grid, agents)
	if err != nil || !result.Complete.Known || !result.Complete.Value || !result.Complete.Estimated {
		t.Fatal("observable cell-fullness estimate lost its confidence dependency")
	}
	agents[0].PositionFilled = RallyDecision{Value: true, Known: true}
	agents[1].PositionFilled = RallyDecision{Value: true, Known: true}
	agents[3].Position = RallyPosition{}
	result, err = AssessRallyCompletion(context.Background(), grid, agents)
	if err != nil || result.Complete.Known {
		t.Fatal("missing own geometry was assumed adjacent/not-adjacent")
	}
}

// RallyTroops prefers SAME full/partial army size even over a closer different
// class; first source-list encounter wins distance ties. GetRounds<=1 is a safe
// direct cost comparison, not divide-by-zero/int conversion for exhausted MP.
func TestRallyPartnerPreservesNativePartialityPriorityTiesAndCurrentBudget(t *testing.T) {
	grid := AnalysisGridConfig{Width: 20, Height: 1, Resolution: 1}
	a := rallyAgentFixture("a", 5, 0)
	a.Units = 1
	move := int64(500)
	a.MinimumMovement = &move
	b := rallyAgentFixture("full-close", 6, 0)
	c := rallyAgentFixture("same-first", 0, 0)
	c.Units = 1
	d := rallyAgentFixture("same-later", 10, 0)
	d.Units = 1
	agents := []RallyAgent{a, b, c, d}
	result, err := SelectRallyPartner(context.Background(), grid, agents, "a")
	if err != nil || !result.Known || result.AgentID != "same-first" || result.DistanceSquared != 25 || !result.Countermove.Known || !result.Countermove.Value {
		t.Fatalf("source partiality/tie/countermove=%+v %v", result, err)
	}
	move = 499
	result, err = SelectRallyPartner(context.Background(), grid, agents, "a")
	if err != nil || !result.Countermove.Known || result.Countermove.Value {
		t.Fatal("current movement borrowed future budget")
	}
	agents[1].Position = RallyPosition{}
	result, err = SelectRallyPartner(context.Background(), grid, agents, "a")
	if err != nil || !result.Known || result.AgentID != "same-first" {
		t.Fatal("irrelevant opposite-partiality geometry hid certain source partner")
	}
	agents[2].Position = RallyPosition{}
	result, err = SelectRallyPartner(context.Background(), grid, agents, "a")
	if err != nil || result.Known {
		t.Fatal("unknown relevant partner geometry became a nearest choice")
	}
}
func TestRallyPartnerWrappingZeroMovementAndDeadRoster(t *testing.T) {
	grid := AnalysisGridConfig{Width: 20, Height: 1, Resolution: 1, WrapX: true}
	a := rallyAgentFixture("a", 1, 0)
	b := rallyAgentFixture("b", 19, 0)
	zero := int64(0)
	a.MinimumMovement = &zero
	result, err := SelectRallyPartner(context.Background(), grid, []RallyAgent{a, b}, "a")
	if err != nil || !result.Known || result.DistanceSquared != 4 || !result.Countermove.Known || result.Countermove.Value {
		t.Fatal("wrapped distance or zero-current-movement safety changed")
	}
	b.Position = a.Position
	a.MinimumMovement = nil
	result, err = SelectRallyPartner(context.Background(), grid, []RallyAgent{a, b}, "a")
	if err != nil || !result.Countermove.Known || !result.Countermove.Value {
		t.Fatal("same-position rounds0 needed unavailable movement")
	}
	b.Dead = true
	result, err = SelectRallyPartner(context.Background(), grid, []RallyAgent{a, b}, "a")
	if err != nil || !result.Known || result.AgentID != "" {
		t.Fatal("dead agent chosen as rally partner")
	}
}
