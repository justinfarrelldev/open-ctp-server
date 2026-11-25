package engine

import (
	"context"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeRallyTaskWaitsForSecondCommittedSquad(t *testing.T) {
	id := retail.ScheduleIdentity{GameID: 1, PlayerID: "ai", Turn: 3, RulesVersion: "v", RulesHash: strings.Repeat("a", 64), AIHash: strings.Repeat("b", 64), Pass: 9}
	g := retail.AllocationGoal{ID: "g", TypeID: "GOAL_CHOKEPOINT", Priority: 100, Sequence: 1, RequiredClass: retail.ClassAttack, Needed: retail.Strength{Agents: 2, Defense: 2}}
	in := retail.AllocationInput{Budgets: []rules.OriginalAIGoalElement{{GoalID: g.TypeID, MaxEval: 1}}, Goals: []retail.AllocationGoal{g}}
	for _, army := range []string{"a", "b"} {
		in.Squads = append(in.Squads, retail.AllocationSquad{ID: army, Agents: []retail.AllocationAgent{{ID: army, Class: retail.ClassAttack, Executable: true, Strength: retail.Strength{Agents: 1, Defense: 1}}}})
		in.Bids = append(in.Bids, retail.AllocationBid{GoalID: g.ID, AgentID: army, Value: 10})
	}
	s, err := retail.NewSchedule(context.Background(), id, in)
	if err != nil {
		t.Fatal(err)
	}
	next, task, err := nextNativeSourceFieldTask(context.Background(), s)
	if err != nil || task == nil || len(task.AgentIDs) != 2 || next.Checkpoint().Serial != 2 {
		t.Fatalf("understrength task did not recruit its actual partner: %+v %v", task, err)
	}
}
