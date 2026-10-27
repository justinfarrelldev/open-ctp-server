package retail

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func allocationFixture() AllocationInput {
	return AllocationInput{Cities: 1, Budgets: []rules.OriginalAIGoalElement{{GoalID: "attack", MaxEval: 10, MaxExec: 0}}, Goals: []AllocationGoal{{ID: "high", TypeID: "attack", Sequence: 1, Priority: 1000, RequiredClass: ClassAttack, Needed: Strength{Agents: 1, Attack: 10}}, {ID: "low", TypeID: "attack", Sequence: 2, Priority: 500, RequiredClass: ClassAttack, Needed: Strength{Agents: 1}}}, Squads: []AllocationSquad{{ID: "s", Agents: []AllocationAgent{{ID: "a", Class: ClassAttack, Strength: Strength{Agents: 1, Attack: 6}, Executable: true}, {ID: "b", Class: ClassAttack, Strength: Strength{Agents: 1, Attack: 4}, Executable: true}}}}, Bids: []AllocationBid{{GoalID: "high", AgentID: "a", Value: 100}, {GoalID: "high", AgentID: "b", Value: 90}, {GoalID: "low", AgentID: "a", Value: 50}, {GoalID: "low", AgentID: "b", Value: 50}}}
}

// Purpose: source averages only bids above BAD, uses signed integer truncation
// and stable order, not max bid/sum or current availability. Wide intermediates
// avoid source overflow without changing in-range averages.
func TestRetailPlanUtilitySourceCases(t *testing.T) {
	for _, tc := range []struct {
		bids  []Utility
		want  Utility
		valid bool
	}{
		{nil, BadUtility, false}, {[]Utility{BadUtility, BadUtility - 1}, BadUtility, false},
		{[]Utility{100, BadUtility, 200}, 150, true}, {[]Utility{-5, -6}, -5, true},
		{[]Utility{MaxUtility, MaxUtility, MaxUtility}, MaxUtility, true},
	} {
		got, valid := PlanUtility(tc.bids)
		if got != tc.want || valid != tc.valid {
			t.Fatalf("average(%v)=%d,%v want %d,%v", tc.bids, got, valid, tc.want, tc.valid)
		}
	}
}

// Purpose: exercise both source overflow hazards with representable individual
// bids: a >sint16 population and a sum that exceeds sint32 before division.
func TestRetailPlanUtilityWideCountAndSum(t *testing.T) {
	many := make([]Utility, 40000)
	for i := range many {
		many[i] = MaxUtility
	}
	if got, valid := PlanUtility(many); !valid || got != MaxUtility {
		t.Fatalf("wide average=%d,%v", got, valid)
	}
}

func TestRetailAllocationCommitsUntilSourceStrengthSatisfied(t *testing.T) {
	// Purpose: Plan::Commit_Agents accepts useful armies in descending bid order,
	// marks each used once, and stops when source attack/defense/transport match.
	result, err := Allocate(context.Background(), allocationFixture())
	if err != nil {
		t.Fatal(err)
	}
	want := []Commitment{{GoalID: "high", AgentID: "a"}, {GoalID: "high", AgentID: "b"}}
	if !reflect.DeepEqual(result.Committed, want) || result.ReleasedGoalID != "" {
		t.Fatalf("allocation=%+v", result)
	}
	if len(result.Plans) != 2 || result.Plans[0].Utility != 95 || result.Plans[0].GoalID != "high" {
		t.Fatalf("plans=%+v", result.Plans)
	}
}

func TestRetailAllocationPrunesByEvalNotExec(t *testing.T) {
	// Purpose: Prune_Goals uses max_eval, skips BAD and invalid goals, and does not
	// use the computed-but-unused max_exec as an invented per-turn action budget.
	input := allocationFixture()
	input.Budgets[0].MaxEval = 1
	input.Budgets[0].MaxExec = 0
	input.Goals = append(input.Goals, AllocationGoal{ID: "invalid", TypeID: "attack", Priority: 2000, Invalid: true}, AllocationGoal{ID: "bad", TypeID: "attack", Priority: BadUtility})
	result, err := Allocate(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(result.PrunedGoalIDs, []string{"high"}) || len(result.Committed) != 2 {
		t.Fatalf("pruning=%+v", result)
	}
	input.Budgets[0].MaxEval = -0.1
	result, err = Allocate(context.Background(), input)
	if err != nil || len(result.PrunedGoalIDs) != 0 || len(result.Committed) != 0 {
		t.Fatalf("negative eval must match none: %+v %v", result, err)
	}
}

func TestRetailAllocationUsesClassUnionAndValidBidMean(t *testing.T) {
	// Purpose: Add_New_Matches tests the squad OR class, not every member's class;
	// a valid high bid remains the mean if the other army's bid is BAD.
	input := allocationFixture()
	input.Goals = input.Goals[:1]
	input.Goals[0].RequiredClass = ClassExplore | ClassAttack
	input.Goals[0].Needed = Strength{Agents: 1}
	input.Squads[0].Agents[0].Class = ClassExplore
	input.Squads[0].Agents[1].Class = ClassAttack
	input.Bids = []AllocationBid{{GoalID: "high", AgentID: "a", Value: 100}, {GoalID: "high", AgentID: "b", Value: BadUtility}}
	result, err := Allocate(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Committed) != 1 || result.Committed[0].AgentID != "a" || result.Plans[0].Utility != 100 {
		t.Fatalf("union/mean=%+v", result)
	}
	input.Goals[0].RequiredClass = ClassTransport
	result, err = Allocate(context.Background(), input)
	if err != nil || len(result.Plans) != 0 {
		t.Fatalf("class mismatch produced plans: %+v %v", result, err)
	}
}

func TestRetailAllocationAvailabilityDoesNotChangePlanAverage(t *testing.T) {
	// Purpose: Compute_Matching_Value averages before Commit_Agents skips armies
	// that cannot execute. Do not recompute the score from only available armies.
	input := allocationFixture()
	input.Goals = input.Goals[:1]
	input.Goals[0].Needed = Strength{Agents: 1}
	input.Squads[0].Agents[0].Executable = false
	input.Bids = []AllocationBid{{GoalID: "high", AgentID: "a", Value: 1000}, {GoalID: "high", AgentID: "b", Value: 10}}
	result, err := Allocate(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Committed) != 1 || result.Committed[0].AgentID != "b" || result.Plans[0].Utility != 505 {
		t.Fatalf("availability/mean=%+v", result)
	}
}

func TestRetailAllocationFreesOnlyHighestUndercommittedGoal(t *testing.T) {
	// Purpose: Free_Undercommitted_Goal rolls back exactly one highest raw-priority
	// nonincremental goal per pass, records its pre-rollback deficit, and does not
	// revisit lower matches in that pass.
	input := allocationFixture()
	input.Goals[0].Needed = Strength{Agents: 1, Attack: 20}
	result, err := Allocate(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Committed) != 0 || result.ReleasedGoalID != "high" || result.Needed.Attack != 10 || result.HighestUndercommitted != 1000 {
		t.Fatalf("rollback=%+v", result)
	}
	input.Goals[0].Incremental = true
	result, err = Allocate(context.Background(), input)
	if err != nil || len(result.Committed) != 2 || result.ReleasedGoalID != "" {
		t.Fatalf("incremental goal rolled back: %+v %v", result, err)
	}
	input.Goals[0].Incremental = false
	input.Goals[0].Needed = Strength{Agents: 1, Attack: 20}
	input.Goals[1].Needed = Strength{Agents: 1, Attack: 20}
	input.Bids = []AllocationBid{{GoalID: "high", AgentID: "a", Value: 100}, {GoalID: "low", AgentID: "b", Value: 100}}
	result, err = Allocate(context.Background(), input)
	if err != nil || len(result.Committed) != 1 || result.Committed[0].GoalID != "low" || result.ReleasedGoalID != "high" {
		t.Fatalf("more than one undercommit freed: %+v %v", result, err)
	}
}

// Purpose: Prepare_Matches clears demand once, but Rollback_Matches_For_Goal
// accumulates only a STRICTLY higher raw priority across matching passes. A new
// lower undercommit still rolls back without erasing the governor's earlier need.
func TestRetailAllocationCarriesDemandAcrossMatchingPasses(t *testing.T) {
	input := allocationFixture()
	input.Goals[0].Needed = Strength{Agents: 1, Attack: 20}
	input.PriorDemand = &AllocationDemand{Priority: 2000, Needed: Strength{Attack: 99}}
	result, err := Allocate(context.Background(), input)
	if err != nil || result.ReleasedGoalID != "high" || result.HighestUndercommitted != 2000 || result.Needed.Attack != 99 {
		t.Fatalf("carried demand=%+v %v", result, err)
	}
	input.PriorDemand.Priority = 500
	result, err = Allocate(context.Background(), input)
	if err != nil || result.HighestUndercommitted != 1000 || result.Needed.Attack != 10 {
		t.Fatalf("higher demand=%+v %v", result, err)
	}
}

func TestRetailAllocationPriorCommitmentsAndReplay(t *testing.T) {
	// Purpose: retained commitments count toward needed strength and cannot be
	// double-allocated. Reconstructing the same inputs must preserve exact output;
	// no pointers, map order or hidden world reads can determine plan order.
	input := allocationFixture()
	input.Initial = []Commitment{{GoalID: "high", AgentID: "a"}}
	input.Previous = []AllocationPlan{{GoalID: "high", SquadID: "s", Bids: []AllocationBid{{GoalID: "high", AgentID: "a"}, {GoalID: "high", AgentID: "b"}}}}
	first, err := Allocate(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	var decoded AllocationInput
	if err = json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	again, err := Allocate(context.Background(), decoded)
	if err != nil || !reflect.DeepEqual(first, again) {
		t.Fatalf("restart allocation differs=%v", err)
	}
	if len(first.Committed) != 2 || first.Committed[0].AgentID != "a" || first.Committed[1].AgentID != "b" {
		t.Fatalf("prior commitment=%+v", first)
	}
	input.Squads[0].Agents[0].ID = "changed"
	input.Goals[0].ID = "changed"
	input.Bids[0].AgentID = "changed"
	if first.Committed[0].AgentID != "a" || first.Plans[0].GoalID != "high" {
		t.Fatal("result aliases caller input")
	}
}

// Purpose: Sort_Matches retains an existing nonempty plan even if all current
// bids become BAD; only new plan admission uses the > BAD threshold. Do not
// silently release its already-satisfied committed army.
func TestRetailAllocationRetainsHistoricalBadPlan(t *testing.T) {
	input := allocationFixture()
	input.Goals[0].Needed = Strength{Agents: 1}
	input.Initial = []Commitment{{GoalID: "high", AgentID: "a"}}
	input.Previous = []AllocationPlan{{GoalID: "high", SquadID: "s", Bids: []AllocationBid{{GoalID: "high", AgentID: "b"}, {GoalID: "high", AgentID: "a"}}}}
	input.Bids = []AllocationBid{{GoalID: "low", AgentID: "a", Value: 50}, {GoalID: "low", AgentID: "b", Value: 50}}
	result, err := Allocate(context.Background(), input)
	if err != nil || !reflect.DeepEqual(result.Committed, []Commitment{{GoalID: "high", AgentID: "a"}, {GoalID: "low", AgentID: "b"}}) || len(result.Plans) != 2 || result.Plans[1].Utility != BadUtility {
		t.Fatalf("historical plan=%+v %v", result, err)
	}
	for _, resetByOrders := range []bool{false, true} {
		input.ResetPrior = !resetByOrders
		input.Squads[0].Agents[0].NeedsOrders = resetByOrders
		result, err = Allocate(context.Background(), input)
		if err != nil || !reflect.DeepEqual(result.Committed, []Commitment{{GoalID: "low", AgentID: "a"}}) {
			t.Fatalf("source prior reset=%+v %v", result, err)
		}
	}
}

// Purpose: source stable list sorting preserves the previous agent-match order
// on equal bids; reconstructing from squad roster order would change decisions.
func TestRetailAllocationHistoricalBidTies(t *testing.T) {
	input := allocationFixture()
	input.Goals = input.Goals[:1]
	input.Goals[0].Needed = Strength{Agents: 1}
	input.Previous = []AllocationPlan{{GoalID: "high", SquadID: "s", Bids: []AllocationBid{{GoalID: "high", AgentID: "b"}, {GoalID: "high", AgentID: "a"}}}}
	input.Bids = []AllocationBid{{GoalID: "high", AgentID: "a", Value: 100}, {GoalID: "high", AgentID: "b", Value: 100}}
	result, err := Allocate(context.Background(), input)
	if err != nil || len(result.Committed) != 1 || result.Committed[0].AgentID != "b" {
		t.Fatalf("historical tie=%+v %v", result, err)
	}
}

func TestRetailAllocationDeterministicGoalTies(t *testing.T) {
	// Purpose: explicit equal-priority creation order avoids compiler-specific
	// pair comparisons (AI-009). Oldest-first ordering is deterministic even if
	// decoded input slice order differs; no original-binary pointer tie is assumed.
	input := allocationFixture()
	input.Goals[1].Priority = input.Goals[0].Priority
	input.Budgets[0].MaxEval = 1
	input.Goals[0], input.Goals[1] = input.Goals[1], input.Goals[0]
	result, err := Allocate(context.Background(), input)
	if err != nil || !reflect.DeepEqual(result.PrunedGoalIDs, []string{"high"}) {
		t.Fatalf("stable creation tie=%+v %v", result, err)
	}
}

// Purpose: Free_Undercommitted_Goal visits goal DATABASE ordinal order, not the
// strategy budget-array order, when raw priorities tie across goal types.
func TestRetailAllocationUndercommitUsesDatabaseTypeOrder(t *testing.T) {
	input := allocationFixture()
	input.Budgets = []rules.OriginalAIGoalElement{{GoalID: "later", MaxEval: 10}, {GoalID: "first", MaxEval: 10}}
	input.Goals = []AllocationGoal{{ID: "first", TypeID: "first", TypeOrder: 0, Priority: 1000, Needed: Strength{Agents: 1, Attack: 20}}, {ID: "later", TypeID: "later", TypeOrder: 1, Priority: 1000, Needed: Strength{Agents: 1, Attack: 20}}}
	input.Bids = []AllocationBid{{GoalID: "first", AgentID: "a", Value: 100}, {GoalID: "later", AgentID: "b", Value: 100}}
	result, err := Allocate(context.Background(), input)
	if err != nil || result.ReleasedGoalID != "first" {
		t.Fatalf("database-order undercommit=%+v %v", result, err)
	}
}

type cancelAfterFirstCheck struct {
	context.Context
	checks int
}

func (c *cancelAfterFirstCheck) Err() error {
	c.checks++
	if c.checks > 1 {
		return context.Canceled
	}
	return nil
}

// Purpose: stop during graph admission as well as plan execution. A canceled
// worker must not spend time traversing the entire graph or report a data error
// from work it should never have reached.
func TestRetailAllocationCancelsDuringAdmission(t *testing.T) {
	input := allocationFixture()
	input.Goals[1].ID = input.Goals[0].ID
	ctx := &cancelAfterFirstCheck{Context: context.Background()}
	if _, err := Allocate(ctx, input); err != context.Canceled {
		t.Fatalf("admission cancellation=%v", err)
	}
}

// Purpose: historical ties are only reproducible with a complete reconciled
// roster, and Squad_Strength::Set contains a signed sum of record shield costs.
// Do not invent an unsigned value constraint absent from the source arithmetic.
func TestRetailAllocationHistoryAdmissionAndSignedValue(t *testing.T) {
	t.Run("history", func(t *testing.T) {
		input := allocationFixture()
		input.Previous = []AllocationPlan{{GoalID: "high", SquadID: "s", Bids: []AllocationBid{{GoalID: "high", AgentID: "a"}}}}
		if _, err := Allocate(context.Background(), input); err == nil {
			t.Fatal("incomplete historical agent order accepted")
		}
	})
	t.Run("signed-value", func(t *testing.T) {
		input := allocationFixture()
		input.Squads[0].Agents[0].Strength.Value = -1
		if _, err := Allocate(context.Background(), input); err != nil {
			t.Fatalf("signed source value rejected: %v", err)
		}
	})
}

func TestRetailAllocationRejectsBadIdentityAndCancels(t *testing.T) {
	// Purpose: corrupt links must not reproduce Sort_Matches' nonadvancing invalid
	// plan loop, and cancellation must not masquerade as a completed allocation.
	for _, mutate := range []func(*AllocationInput){
		func(i *AllocationInput) { i.Goals[1].ID = i.Goals[0].ID },
		func(i *AllocationInput) { i.Squads = append(i.Squads, i.Squads[0]) },
		func(i *AllocationInput) { i.Squads[0].Agents[1].ID = i.Squads[0].Agents[0].ID },
		func(i *AllocationInput) { i.Bids = append(i.Bids, i.Bids[0]) },
		func(i *AllocationInput) { i.Bids[0].AgentID = "absent" },
		func(i *AllocationInput) {
			i.Initial = []Commitment{{GoalID: "high", AgentID: "a"}, {GoalID: "low", AgentID: "a"}}
		},
		func(i *AllocationInput) { i.Budgets = append(i.Budgets, i.Budgets[0]) },
	} {
		input := allocationFixture()
		mutate(&input)
		if _, err := Allocate(context.Background(), input); err == nil {
			t.Fatal("corrupt allocation graph accepted")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Allocate(ctx, allocationFixture()); err != context.Canceled {
		t.Fatalf("cancellation=%v", err)
	}
}
