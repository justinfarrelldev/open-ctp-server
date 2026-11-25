package ai

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func selectedSettlementRuntimeFixture(t *testing.T) (engine.State, *SettlementRuntimePolicy) {
	t.Helper()
	root := os.Getenv("CTP_ORIGINAL_AI_INSTALLATION")
	if root == "" {
		t.Skip("selected original-schema installation, not vendor certification")
	}
	program := selectedOriginalPolicyProgram(t)
	db, err := rules.LoadRetailRulesWithOriginalOrders(filepath.Join(root, "ctp2_data/default/gamedata"))
	if err != nil {
		t.Fatal(err)
	}
	rt := rules.ProjectRetailRuntime(db)
	rt.FoundingHistoryVersion = rules.OriginalFoundingHistoryVersion
	rt.WarHistoryVersion = rules.OriginalWarHistoryVersion
	raw, hash, err := rules.CanonicalRuntimeDefinitions(rt)
	if err != nil {
		t.Fatal(err)
	}
	state, _ := schedulerRuntimeFixture(t)
	state.Rules = engine.RulesPin{Version: rules.CTP2CompatibilityVersion, ContentHash: hash, Definitions: raw}
	state.AIControl.RulesHash = hash
	state.AIControl.CatalogHash = program.ContentHash()
	for i := range state.Tiles {
		state.Tiles[i].Terrain = "TERRAIN_GRASSLAND"
		foreignCenter := state.Cities[0]
		if state.Tiles[i].ID == foreignCenter.TileID {
			state.Tiles[i].OwnerID = foreignCenter.OwnerID
			state.Tiles[i].InfluenceCityID = foreignCenter.ID
		}
	}
	unit, known := rt.Unit("UNIT_SETTLER")
	if !known {
		t.Fatal("selected settler missing")
	}
	state.Units[0].TypeID = unit.ID
	state.Units[0].Movement = unit.Movement
	state.Units[0].MaxMovement = unit.Movement
	state.Units[0].Attack = unit.Attack
	state.Units[0].Defense = unit.Defense
	state.Units[0].ActionState = engine.NewUnitActionState(&rt)
	state.Cities[0].TypeID = "UNIT_CITY"
	in := ownedRallyPassInput(t, state)
	strategy, err := program.Strategy("STRATEGY_DEFAULT", nil)
	if err != nil {
		t.Fatal(err)
	}
	policy, err := CompileSettlementRuntimePolicy(context.Background(), program, strategy, *in.Projection.Rules)
	if err != nil {
		t.Fatal(err)
	}
	return state, policy
}

// Literal source data: Grassland80*13=1040, default LAND priority900000,
// DistanceEnemy15*5=75, no relaxed own value at distance2 ->901115. Settler
// actual movement100 -> trunc(2*-50+2)=-98, matching901017. No coefficient
// is replaced or zeroed to sidestep missing public city metrics/foreign center.
func TestSelectedSettlementSchedulerUsesActualNonzeroPriorityAndOrdinaryMove(t *testing.T) {
	state, policy := selectedSettlementRuntimeFixture(t)
	ctx := context.Background()
	in := ownedRallyPassInput(t, state)
	batch, err := NewControllerWorkBatch(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if err := InitializeSettlementRuntimeHistory(ctx, batch); err != nil {
		t.Fatal(err)
	}
	step, err := StepSettlementScheduler(ctx, batch.Input(), policy)
	if err != nil || !step.Known || step.Command == nil {
		t.Fatalf("selected source runtime unavailable %+v/%v", step, err)
	}
	if !step.Estimated || len(step.UnsupportedGoalIDs) == 0 || len(step.Runtime.Centers) == 0 || !step.Runtime.Centers[0].Estimated || step.Runtime.Centers[0].Complete {
		t.Fatal("partial observed centers/unsupported native families mislabeled complete")
	}
	unsupported := policy.UnsupportedGoals()
	unsupported[0] = "mutated"
	if policy.UnsupportedGoals()[0] == "mutated" {
		t.Fatal("unsupported source closure aliases caller")
	}
	if step.Runtime.Schedule.Input.Goals[0].TypeID != "GOAL_SETTLE_LAND" || step.Runtime.Schedule.Input.Goals[0].Priority != 901115 || step.Runtime.Schedule.Input.Bids[0].Value != 901017 || step.Command.Type != engine.CommandMoveUnit {
		t.Fatalf("selected literal source outcomes %+v %+v %+v", step.Runtime.Schedule.Input.Goals, step.Runtime.Schedule.Input.Bids, step.Command)
	}
	// A hidden/unobserved coast or missing foreign center is UNKNOWN, never an
	// apparently source-complete priority900000 with omitted positive terms.
	in = batch.Input()
	in.Projection.Tiles = in.Projection.Tiles[:len(in.Projection.Tiles)-1]
	unknown, err := StepSettlementScheduler(ctx, in, policy)
	if err != nil || unknown.Known || unknown.Command != nil {
		t.Fatal("selected missing observer prerequisites became zero", err)
	}
}

func TestSelectedSettlementSchedulerActualThreeTurnBodyAndEveryCommandRestart(t *testing.T) {
	state, policy := selectedSettlementRuntimeFixture(t)
	final := runSettlementSchedulerScenario(t, state, policy, []string{engine.CommandMoveUnit, engine.CommandPass, engine.CommandMoveUnit, engine.CommandPass, engine.CommandFoundCity, engine.CommandPass})
	if final.Goals.LastSequence != 3 || final.Goals.Live[0].Sequence != 1 {
		t.Fatal("native duplicate callback IDs were reused or old goal rebound", final.Goals)
	}
}
