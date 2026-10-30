package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func ownedPublicWorksFixture(t *testing.T) (engine.State, *OriginalPublicWorksPolicy) {
	t.Helper()
	state, _ := ownedGovernorBuildFixture(t)
	var runtime rules.RuntimeRules
	if err := json.Unmarshal(state.Rules.Definitions, &runtime); err != nil {
		t.Fatal(err)
	}
	runtime.TerrainImprovements = []rules.RuntimeTerrainImprovementDefinition{{ID: "ROAD", Class: "Road", BuildTurns: 1, PublicWorksCost: 4, MovementCostDelta: -1, AllowedTerrains: []string{engine.TerrainPlains}}, {ID: "FARM", Class: "Farm", BuildTurns: 1, PublicWorksCost: 6, YieldFood: 1, AllowedTerrains: []string{engine.TerrainForest}}, {ID: "MINE", Class: "Production", BuildTurns: 1, PublicWorksCost: 1, YieldProduction: 1, AllowedTerrains: []string{"mountain"}}}
	runtime.Movement.Terrains = append(runtime.Movement.Terrains, rules.RuntimeTerrain{ID: engine.TerrainForest, Cost: 100, Domains: []string{engine.DomainAir, engine.DomainSea}}, rules.RuntimeTerrain{ID: "mountain", Cost: 100, Domains: []string{engine.DomainAir, engine.DomainSea}})
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	state.AIControl.RulesHash = hash
	program := publicWorksProgram(t, publicWorksStrategy)
	active, _ := program.Strategy("BASE", nil)
	policy, err := CompileOriginalPublicWorksPolicy(context.Background(), program, active)
	if err != nil {
		t.Fatal(err)
	}
	state.AIControl.CatalogHash = program.ContentHash()
	state.Nations[0].PublicWorks = 11
	state.Tiles = append(state.Tiles, engine.Tile{ID: "road-cell", X: 1, Terrain: engine.TerrainPlains, OwnerID: "own", Open: true}, engine.Tile{ID: "farm-cell", Y: 1, Terrain: engine.TerrainForest, OwnerID: "own", Open: true}, engine.Tile{ID: "mine-cell", X: 1, Y: 1, Terrain: "mountain", OwnerID: "own", Open: true})
	return state, policy
}
func TestOwnedPublicWorksActualOrdinaryCostsStrictReserveAndCommand(t *testing.T) {
	ctx := context.Background()
	state, policy := ownedPublicWorksFixture(t)
	in := ownedRallyPassInput(t, state)
	goals := []retail.UncostedPublicWorksGoal{{TileID: "road-cell", ImprovementID: "ROAD", Utility: 3}, {TileID: "farm-cell", ImprovementID: "FARM", Utility: 2}, {TileID: "mine-cell", ImprovementID: "MINE", Utility: 1}}
	step, err := PlanOwnedPublicWorks(ctx, in, policy, goals)
	if err != nil || !step.Known || step.Plan.Spent != 4 || len(step.Commands) != 1 || step.Commands[0].Type != engine.CommandBuildImprovement {
		t.Fatalf("source PW prefix/current ordinary eligibility: %+v/%v", step, err)
	}
	if bytes.Contains(step.Commands[0].Payload, []byte("cost")) || bytes.Contains(step.Commands[0].Payload, []byte("utility")) {
		t.Fatal("planner smuggled authoritative price/effects")
	}
	sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("native-public-works"), RNG: noSettlementCheckpointRNG{}}
	before, _ := engine.CanonicalStateJSON(state)
	bad := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "bad-public-works", ActorPlayerID: "own", Type: step.Commands[0].Type, Payload: []byte(`{"tile_id":"foreign","improvement_id":"ROAD"}`)}
	if _, _, _, err := engine.Apply(state, bad, state.Rules, sources); err == nil {
		t.Fatal("invalid ordinary PW body accepted")
	}
	after, _ := engine.CanonicalStateJSON(state)
	if !bytes.Equal(before, after) {
		t.Fatal("rejected PW action mutated source state")
	}
	command := bad
	command.ID = "actual-public-works"
	command.Payload = step.Commands[0].Payload
	next, _, _, err := engine.Apply(state, command, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := engine.CanonicalStateJSON(next)
	next, err = engine.DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	var materials int
	for _, nation := range next.Nations {
		if nation.ID == "own" {
			materials = nation.PublicWorks
		}
	}
	if materials != 7 || len(next.Overlays) != 1 || next.Overlays[0].ImprovementID != "ROAD" || next.Overlays[0].OwnerID != "own" {
		t.Fatal("ordinary PW cost/ownership/restart differs from native plan")
	}
}
func TestOwnedPublicWorksActualTerraformUsesTerrainPairPriceNotBase(t *testing.T) {
	state, policy := ownedPublicWorksFixture(t)
	var runtime rules.RuntimeRules
	if err := json.Unmarshal(state.Rules.Definitions, &runtime); err != nil {
		t.Fatal(err)
	}
	runtime.TerrainImprovements = []rules.RuntimeTerrainImprovementDefinition{{ID: "RESTORE", Class: "Terraform", PublicWorksCost: 1, BuildTurns: 1, TargetTerrain: "TERRAIN_GRASS", AllowedTerrains: []string{"TERRAIN_DEAD"}}}
	runtime.Movement.Terrains = append(runtime.Movement.Terrains, rules.RuntimeTerrain{ID: "TERRAIN_DEAD", Cost: 100, Domains: []string{engine.DomainAir, engine.DomainSea}, TransformRemoveMaterials: 8, TransformRemoveTime: 2}, rules.RuntimeTerrain{ID: "TERRAIN_GRASS", Cost: 100, Domains: []string{engine.DomainAir, engine.DomainSea}, TransformAddMaterials: 7, TransformAddTime: 3})
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	state.AIControl.RulesHash = hash
	for n := range state.Tiles {
		if state.Tiles[n].ID == "road-cell" {
			state.Tiles[n].Terrain = "TERRAIN_DEAD"
		}
	}
	for n := range state.Nations {
		if state.Nations[n].ID == "own" {
			state.Nations[n].PublicWorks = 17
		}
	}
	in := ownedRallyPassInput(t, state)
	step, err := PlanOwnedPublicWorks(context.Background(), in, policy, []retail.UncostedPublicWorksGoal{{TileID: "road-cell", ImprovementID: "RESTORE", Utility: 9999}})
	if err != nil || !step.Known || step.Plan.Spent != 15 || len(step.Commands) != 1 {
		t.Fatalf("terraform base1 certified instead of terrain8+7: %+v/%v", step, err)
	}
	sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("native-terraform"), RNG: noSettlementCheckpointRNG{}}
	next, _, _, err := engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "terraform-price", ActorPlayerID: "own", Type: step.Commands[0].Type, Payload: step.Commands[0].Payload}, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := engine.CanonicalStateJSON(next)
	next, err = engine.DecodeCanonicalStateJSON(encoded)
	if err != nil {
		t.Fatal(err)
	}
	materials := 0
	for _, nation := range next.Nations {
		if nation.ID == "own" {
			materials = nation.PublicWorks
		}
	}
	if materials != 2 || len(next.Overlays) != 1 || next.Overlays[0].Remaining != 5 || next.Overlays[0].TargetTerrain != "TERRAIN_GRASS" {
		t.Fatal("shared terraform body price/time/restart differs from observed plan")
	}
}

func TestOwnedPublicWorksBudgetStopIsKnownWithoutActionAndPayloadIsOwned(t *testing.T) {
	state, policy := ownedPublicWorksFixture(t)
	in := ownedRallyPassInput(t, state)
	goals := []retail.UncostedPublicWorksGoal{{TileID: "road-cell", ImprovementID: "ROAD", Utility: 3}}
	first, err := PlanOwnedPublicWorks(context.Background(), in, policy, goals)
	if err != nil || !first.Known || len(first.Commands) != 1 {
		t.Fatal(err)
	}
	first.Commands[0].Payload[0] = 'x'
	again, err := PlanOwnedPublicWorks(context.Background(), in, policy, goals)
	if err != nil || !again.Known || again.Commands[0].Payload[0] != '{' {
		t.Fatal("returned candidate aliased projected ordinary action", err)
	}
	in.Projection.Diplomacy.PublicWorks = 4
	in.Projection.LegalActions = nil
	in.Projection.Tiles = nil
	stopped, err := PlanOwnedPublicWorks(context.Background(), in, policy, goals)
	if err != nil || !stopped.Known || len(stopped.Commands) != 0 || stopped.Plan.Spent != 0 {
		t.Fatal("independent strict budget stop required unrelated action/map facts", err)
	}
}

func TestOwnedPublicWorksDoesNotGuessMissingEligibilityOrTerraformPrice(t *testing.T) {
	for _, kind := range []string{"no-budget-frame", "no-contract", "unadvertised", "stale", "foreign-policy", "terraform", "missing-terrain-cell"} {
		t.Run(kind, func(t *testing.T) {
			state, policy := ownedPublicWorksFixture(t)
			in := ownedRallyPassInput(t, state)
			goals := []retail.UncostedPublicWorksGoal{{TileID: "road-cell", ImprovementID: "ROAD", Utility: 3}}
			switch kind {
			case "no-budget-frame":
				in.Projection.Diplomacy = nil
			case "no-contract":
				in.Projection.Contract = nil
			case "unadvertised":
				in.Projection.LegalActions = nil
			case "stale":
				for n := range in.Projection.Tiles {
					if in.Projection.Tiles[n].ID == "road-cell" {
						in.Projection.Tiles[n].Stale = true
					}
				}
			case "foreign-policy":
				copy := *policy
				copy.hash = "other"
				policy = &copy
			case "missing-terrain-cell":
				for n := range in.Projection.Tiles {
					if in.Projection.Tiles[n].ID == "road-cell" {
						in.Projection.Tiles[n].Terrain = ""
					}
				}
				for n := range in.Projection.Rules.TerrainImprovements {
					if in.Projection.Rules.TerrainImprovements[n].ID == "ROAD" {
						in.Projection.Rules.TerrainImprovements[n].TargetTerrain = "other"
					}
				}
			case "terraform":
				in.Projection.Rules.Movement = nil
				for n := range in.Projection.Rules.TerrainImprovements {
					if in.Projection.Rules.TerrainImprovements[n].ID == "ROAD" {
						in.Projection.Rules.TerrainImprovements[n].TargetTerrain = "other"
					}
				}
			}
			step, err := PlanOwnedPublicWorks(context.Background(), in, policy, goals)
			if kind == "foreign-policy" {
				if err == nil {
					t.Fatal("foreign active policy accepted")
				}
			} else if err != nil || step.Known || len(step.Commands) != 0 {
				t.Fatal("missing native/shared facts guessed to authorize PW", err)
			}
		})
	}
}
