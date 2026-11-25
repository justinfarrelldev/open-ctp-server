package ai

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func ownedRallyPlannerFixture() ControllerInput {
	input := ownedRallyGroupFixture()
	input.Projection.Units = input.Projection.Units[:2]
	for index := range input.Projection.Units {
		input.Projection.Units[index].ArmyID = ""
	}
	input.Projection.Units[1].TileID = "t1"
	input.Projection.Rules.Movement.Terrains = []rules.RuntimeTerrain{{ID: engine.TerrainPlains, Domains: []string{engine.DomainLand, engine.DomainAir}}, {ID: engine.TerrainOcean, Domains: []string{engine.DomainSea}}}
	for index := range input.Projection.Tiles {
		input.Projection.Tiles[index].Terrain = engine.TerrainPlains
	}
	return input
}

// Native Ok_To_Rally/Goal_Too_Expensive from own source resources and ONLY
// observed current connectivity. No global continent ID or unseen bridge scan.
func TestOwnedRallyPlannerUsesObservedConnectivityAndOwnActualCost(t *testing.T) {
	input := ownedRallyPlannerFixture()
	planner, err := NewOwnedRallyPlanner(context.Background(), input.Projection)
	if err != nil {
		t.Fatal(err)
	}
	result, err := planner.Assess(context.Background(), []string{"unit:a", "unit:b"}, "t3", retail.GoalStrengthObservation{})
	if err != nil || !result.Allowed.Known || !result.Allowed.Value || !result.TooExpensive.Known || result.TooExpensive.Value || result.Current.Agents != 2 {
		t.Fatalf("known connected own rally=%+v %v", result, err)
	}
	input.Projection.Tiles = append(input.Projection.Tiles[:2], input.Projection.Tiles[3])
	planner, err = NewOwnedRallyPlanner(context.Background(), input.Projection)
	if err != nil {
		t.Fatal(err)
	}
	result, err = planner.Assess(context.Background(), []string{"unit:a", "unit:b"}, "t3", retail.GoalStrengthObservation{})
	if err != nil || result.Allowed.Known {
		t.Fatal("different incomplete observed components became different canonical continents")
	}
	input.Projection.Tiles[2].Terrain = engine.TerrainOcean
	planner, err = NewOwnedRallyPlanner(context.Background(), input.Projection)
	if err != nil {
		t.Fatal(err)
	}
	result, err = planner.Assess(context.Background(), []string{"unit:a", "unit:b"}, "t3", retail.GoalStrengthObservation{})
	if err != nil || !result.Allowed.Known || !result.Allowed.Value {
		t.Fatal("known water destination lost native independent early permission")
	}
}
func TestOwnedRallyPlannerProvesClosedDifferentIslandsButNotMissingTarget(t *testing.T) {
	input := ownedRallyPlannerFixture()
	input.Projection.Tiles[1].Terrain = engine.TerrainOcean
	input.Projection.Tiles[2].Terrain = engine.TerrainOcean
	input.Projection.Units[1].TileID = "t3"
	planner, err := NewOwnedRallyPlanner(context.Background(), input.Projection)
	if err != nil {
		t.Fatal(err)
	}
	result, err := planner.Assess(context.Background(), []string{"unit:a", "unit:b"}, "t0", retail.GoalStrengthObservation{})
	if err != nil || !result.Allowed.Known || result.Allowed.Value {
		t.Fatal("known closed distinct own land components did not block rally")
	}
	result, err = planner.Assess(context.Background(), []string{"unit:a", "unit:b"}, "missing-goal-tile", retail.GoalStrengthObservation{})
	if err != nil || result.Allowed.Known {
		t.Fatal("missing goal terrain/continent inferred from own global geography")
	}
	result, err = planner.Assess(context.Background(), []string{"unit:a"}, "missing-goal-tile", retail.GoalStrengthObservation{})
	if err != nil || !result.Allowed.Known || result.Allowed.Value {
		t.Fatal("one-agent native fast no-rally required missing goal intelligence")
	}
}
func TestOwnedRallyPlannerOwnsPreparedFactsAndUsesTroopNotArmyExpenseCount(t *testing.T) {
	input := ownedRallyPlannerFixture()
	template := input.Projection.Units[0]
	input.Projection.Units = input.Projection.Units[1:]
	for index := 0; index < 12; index++ {
		unit := template
		unit.ID = fmt.Sprintf("big-%d", index)
		unit.ArmyID = "big"
		input.Projection.Units = append(input.Projection.Units, unit)
	}
	planner, err := NewOwnedRallyPlanner(context.Background(), input.Projection)
	if err != nil {
		t.Fatal(err)
	}
	zero := retail.GoalStrengthObservation{Known: true}
	result, err := planner.Assess(context.Background(), []string{"army:big", "unit:b"}, "t3", zero)
	if err != nil || result.Current.Agents != 13 || !result.TooExpensive.Known || !result.TooExpensive.Value {
		t.Fatal("native13-troop expense gate incorrectly used2-army count")
	}
	estimated := zero
	estimated.Estimated = true
	labelled, err := planner.Assess(context.Background(), []string{"army:big", "unit:b"}, "t3", estimated)
	if err != nil || !labelled.TooExpensive.Estimated {
		t.Fatal("prepared rally frame lost source needed-strength estimate confidence")
	}
	input.Projection.Units[0].Movement = 999
	input.Projection.Tiles[0].Terrain = engine.TerrainOcean
	input.Projection.Rules.Movement.Terrains[0].Domains = nil
	again, err := planner.Assess(context.Background(), []string{"army:big", "unit:b"}, "t3", zero)
	if err != nil || !reflect.DeepEqual(result, again) {
		t.Fatal("caller mutated prepared own resources/connected geography")
	}
	*result.Observation.Agents[0].MinimumMovement = 999
	again, err = planner.Assess(context.Background(), []string{"army:big", "unit:b"}, "t3", zero)
	if err != nil || *again.Observation.Agents[0].MinimumMovement == 999 {
		t.Fatal("caller mutated reusable prepared current movement")
	}
}

func TestOwnedRallyPlannerHonorsNativeTunnel(t *testing.T) {
	in := ownedRallyPlannerFixture()
	p := &in.Projection
	p.Rules.NativeConnectivity = &rules.RuntimeNativeConnectivity{Version: rules.OriginalNativeConnectivityVersion}
	p.Units[1].TileID = "t3"
	for i := range p.Tiles {
		tile := &p.Tiles[i]
		tile.Observed = p.Turn
		tile.NativeConnectivity = &rules.NativeConnectivityCell{Version: rules.OriginalNativeConnectivityVersion, Movement: rules.NativeMoveLand}
		if i == 1 || i == 2 {
			tile.Terrain = engine.TerrainOcean
			tile.NativeConnectivity.Movement |= rules.NativeMoveSea
			tile.NativeConnectivity.CanalTunnel = true
		}
	}
	planner, err := NewOwnedRallyPlanner(context.Background(), *p)
	if err != nil {
		t.Fatal(err)
	}
	got, err := planner.Assess(context.Background(), []string{"unit:a", "unit:b"}, "t0", retail.GoalStrengthObservation{})
	if err != nil || !got.Allowed.Value || !got.Allowed.Known {
		t.Fatalf("tunnel not considered: %+v %v", got.Allowed, err)
	}
}
