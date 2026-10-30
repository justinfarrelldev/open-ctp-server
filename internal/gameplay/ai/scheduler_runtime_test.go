package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func schedulerRuntimeFixture(t *testing.T, strategies ...string) (engine.State, *SettlementRuntimePolicy) {
	t.Helper()
	state, _ := ownedGovernorBuildFixture(t)
	program, orders := settlementRuntimeProgram(t, strategies...)
	var rt rules.RuntimeRules
	if err := json.Unmarshal(state.Rules.Definitions, &rt); err != nil {
		t.Fatal(err)
	}
	rt.Orders = orders.Orders
	rt.OrderSchemaVersion = orders.OrderSchemaVersion
	rt.OrderSourceSHA256 = orders.OrderSourceSHA256
	rt.FoundingHistoryVersion = rules.OriginalFoundingHistoryVersion
	rt.WarHistoryVersion = rules.OriginalWarHistoryVersion
	rt.UnitActionStateVersion = rules.OriginalUnitActionStateVersion
	rt.Constants.SpecialActionMoveCost = 100
	rt.CityTerritory = &rules.RuntimeCityTerritory{Version: rules.CityTerritoryVersion, BorderIntRadius: 1, BorderSquaredRadius: 1, Sizes: []rules.RuntimeCityInfluenceSize{{ID: "all", Population: 0, IntRadius: 0, SquaredRadius: 0}}}
	rt.Movement = rules.RuntimeMovement{Configured: true, OpenAccess: true, RetailMovementVersion: 1, SettlementScoreVersion: rules.CellSettlementScoreVersion, Terrains: []rules.RuntimeTerrain{{ID: engine.TerrainPlains, Cost: 100, Domains: []string{engine.DomainLand}, StartScore: 100}}}
	rt.NativeConnectivity = &rules.RuntimeNativeConnectivity{Version: rules.OriginalNativeConnectivityVersion, Terrains: []rules.NativeConnectivityTerrain{{ID: engine.TerrainPlains, Movement: rules.NativeMoveLand}}, Improvements: []rules.NativeConnectivityImprovement{}}
	rt.TerrainImprovements = nil
	rt.Units = []rules.RuntimeUnitDefinition{{ID: "S", Domain: engine.DomainLand, Movement: 200, Health: 10, Firepower: 1, ProductionCost: 10, OriginalClass: &rules.RuntimeUnitClass{Version: rules.OriginalUnitClassVersion, VisionStandard: true, Civilian: true}, Mobility: &rules.RuntimeUnitMobility{Version: rules.OriginalUnitMobilityVersion, Movement: rules.NativeMoveLand, Sizes: rules.NativeSizeMedium}, OrderAbilities: &rules.RuntimeUnitOrderAbilities{Version: rules.OriginalUnitOrderAbilitiesVersion, Pretests: []string{"CanSettle"}}, Effects: []rules.RuntimeStarterEffect{{Kind: engine.EffectSettler}}}}
	rt.Production = []rules.RuntimeProduction{{ID: "S", Kind: "unit", Cost: 10}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(rt)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	state.AIControl.RulesHash = hash
	state.AIControl.CatalogHash = program.ContentHash()
	state.AIControl.Players = nil
	state.Tiles = nil
	for x := 0; x < 9; x++ {
		for y := 0; y < 5; y++ {
			state.Tiles = append(state.Tiles, engine.Tile{ID: fmt.Sprintf("t%d-%d", x, y), X: x, Y: y, Terrain: engine.TerrainPlains, Open: true})
		}
	}
	state.Cities = []engine.City{{ID: "foreign-observed-center", OwnerID: "enemy", TileID: "t8-2", Population: 1, Happiness: 100}}
	state.Units = []engine.Unit{{ID: "settler", TypeID: "S", OwnerID: "own", TileID: "t0-2", Domain: engine.DomainLand, Movement: 200, MaxMovement: 200, Health: 10, MaxHealth: 10, VisibilityRange: 20, Effects: []engine.Effect{{Kind: engine.EffectSettler}}}}
	state.Armies = nil
	state.Nations[0].Gold = 1
	state.Units[0].ActionState = engine.NewUnitActionState(&rt)
	first := true
	state.Units[0].FirstMove = &first
	in := ownedRallyPassInput(t, state)
	strategy, err := program.Strategy("BASE", nil)
	if err != nil {
		t.Fatal(err)
	}
	policy, err := CompileSettlementRuntimePolicy(context.Background(), program, strategy, *in.Projection.Rules)
	if err != nil {
		t.Fatal(err)
	}
	return state, policy
}

// Fixed turn12/revision1, no RNG: source selected nonzero bonus record and
// complete authorized map -> concrete native goal IDs/squads/task, not supplied
// priority/bid/status booleans. Baseline history is explicit and command-coupled.
func TestSettlementSchedulerProducesNativeGoalsAndRealTask(t *testing.T) {
	state, policy := schedulerRuntimeFixture(t)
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
	if err != nil || !step.Known || step.Runtime == nil || step.Command == nil {
		t.Fatalf("source scheduler failed to produce body %+v/%v", step, err)
	}
	if step.Runtime.Schedule.Pending == nil || step.Runtime.Schedule.Pending.AgentIDs[0] != "unit:settler" || step.Runtime.Goals.Live[0].Sequence != 1 || step.Runtime.Schedule.Input.Goals[0].Priority <= 500 {
		t.Fatal("native task/identity/nonzero priority lost", step.Runtime)
	}
	// Native raw score1300; observer foreign center distance6 contributes90;
	// no own value has reached distance2 after one relaxation. Selection +2 is
	// NOT SettleMap::GetValue: raw=500+1300+90=1890, bid=1890-48=1842.
	if step.Runtime.Schedule.Input.Goals[0].Priority != 1890 || step.Runtime.Schedule.Input.Bids[0].Value != 1842 {
		t.Fatalf("selection bonus contaminated native raw priority/bid: %+v %+v", step.Runtime.Schedule.Input.Goals, step.Runtime.Schedule.Input.Bids)
	}
	if step.Command.Type != engine.CommandMoveUnit && step.Command.Type != engine.CommandFoundCity {
		t.Fatal("not a supported ordinary source body", step.Command)
	}
	if _, err := PrepareSettlementSchedulerCheckpoint(ctx, batch.Input(), policy, step.Runtime); err != nil {
		t.Fatal(err)
	}
}
