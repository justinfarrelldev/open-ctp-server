package visibility

import (
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestActualSourceBoatProjectionOffersAndPlansAgree(t *testing.T) {
	r := rules.RuntimeRules{CompatibilityVersion: rules.CTP2CompatibilityVersion, Production: []rules.RuntimeProduction{{ID: "CORACLE", Kind: engine.ProductionUnit, Cost: 1}}, Starter: rules.RuntimeStarter{Domain: engine.DomainSea, Movement: 1000, Health: 10}, Movement: rules.RuntimeMovement{Configured: true, PolicyConfigured: true, OpenAccess: true, RetailMovementVersion: 1, Terrains: []rules.RuntimeTerrain{{ID: "TERRAIN_DEEP_WATER", Cost: 100, Domains: []string{engine.DomainSea}}, {ID: "TERRAIN_SHALLOW_WATER", Cost: 100, Domains: []string{engine.DomainSea}}}}, NativeConnectivity: &rules.RuntimeNativeConnectivity{Version: rules.OriginalNativeConnectivityVersion, Improvements: []rules.NativeConnectivityImprovement{}, Terrains: []rules.NativeConnectivityTerrain{{ID: "TERRAIN_DEEP_WATER", Movement: rules.NativeMoveSea}, {ID: "TERRAIN_SHALLOW_WATER", Movement: rules.NativeMoveShallowWater}}}, Units: []rules.RuntimeUnitDefinition{{ID: "CORACLE", Domain: engine.DomainSea, Movement: 1000, Health: 10, Mobility: &rules.RuntimeUnitMobility{Version: rules.OriginalUnitMobilityVersion, Movement: rules.NativeMoveShallowWater}}}}
	s := projectionStateWithRuntime(t, r)
	if _, err := rules.CompileRuntime(s.Rules.Definitions, s.Rules.ContentHash); err != nil {
		t.Fatal("fixture rule compile", err)
	}
	s.Cities = nil
	s.Units = []engine.Unit{{ID: "boat", TypeID: "CORACLE", OwnerID: "a", TileID: "0,0", Domain: engine.DomainSea, Movement: 1000, MaxMovement: 1000, Health: 10, MaxHealth: 10, VisibilityRange: 3}}
	s.Tiles[0].Terrain = "TERRAIN_SHALLOW_WATER"
	s.Tiles[1].Terrain = "TERRAIN_SHALLOW_WATER"
	s.Tiles[2].Terrain = "TERRAIN_DEEP_WATER"
	s.Tiles[2].X, s.Tiles[2].Y = 1, 1 // both water choices are adjacent legal-action candidates
	s, err := Update(s)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Project(s, "a")
	if err != nil {
		t.Fatal(err)
	}
	coast := false
	deep := false
	for _, action := range p.LegalActions {
		if action.Command == engine.CommandMoveUnit {
			coast = coast || action.TargetID == "1,0"
			deep = deep || action.TargetID == "2,0"
		}
	}
	if !coast || deep {
		t.Fatal("current source legal actions disagree with source masks", coast, deep)
	}
	if _, err := Plan(p, "boat", "1,0"); err != nil {
		t.Fatal(err)
	}
	if _, err := Plan(p, "boat", "2,0"); err == nil {
		t.Fatal("full projection path prepared illegal ocean route")
	}
	planner := NewMovementPlanner(p)
	for n := range p.Tiles {
		if p.Tiles[n].Planning != nil && p.Tiles[n].Planning.SourceMovement != nil {
			p.Tiles[n].Planning.SourceMovement.Movement = rules.NativeMoveShallowWater
		}
	}
	p.Rules.Units[0].Mobility.Movement = rules.NativeMoveSea
	if _, err := planner.Plan("boat", "2,0"); err == nil {
		t.Fatal("borrowed reconciliation changed captured terrain/mobility")
	}
}

func TestSourceCoracleProjectionPlannerDoesNotOfferCollapsedDeepSea(t *testing.T) {
	var p Projection
	raw := []byte(`{"viewer_player_id":"a","rules":{"native_connectivity":{"version":"ctp2-2003-native-connectivity-v1","terrains":[{"id":"coast","movement":32}],"improvements":[]},"movement":{"retail_movement_version":1},"units":[{"id":"CORACLE","movement":1000,"mobility":{"version":"ctp2-2003-unit-mobility-v1","movement":32}}]},"units":[{"id":"boat","type_id":"CORACLE","owner_id":"a","tile_id":"start","domain":"sea","movement":1000,"max_movement":1000}],"tiles":[{"id":"start","x":0,"planning":{"cost":100,"accessible":true,"domains":["sea"],"source_movement":{"movement":32}}},{"id":"coast","x":1,"planning":{"cost":100,"accessible":true,"domains":["sea"],"source_movement":{"movement":32}}},{"id":"deep","x":2,"planning":{"cost":100,"accessible":true,"domains":["sea"],"source_movement":{"movement":2}}}]}`)
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	if _, err := Plan(p, "boat", "coast"); err != nil {
		t.Fatal("shallow water became unavailable", err)
	}
	if _, err := Plan(p, "boat", "deep"); err == nil {
		t.Fatal("projected planner/route offer admitted Coracle into deep sea")
	}
}
