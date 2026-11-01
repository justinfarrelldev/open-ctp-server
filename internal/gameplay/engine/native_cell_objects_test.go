package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

func nativeCellObjectsFixture(t *testing.T) (State, *rules.RuntimeRules) {
	t.Helper()
	s := nativePhysicalOrderFixture(t, func(rt *rules.RuntimeRules) {
		rt.NativeCellObjectsVersion = rules.NativeCellObjectsVersion
		rt.Movement.Terrains = []rules.RuntimeTerrain{{ID: TerrainPlains, Cost: 100, Domains: []string{DomainLand}}}
		records := []rules.RetailRawRecord{}
		for _, row := range []struct {
			id, class, excludes string
			level               string
		}{{"KEEP", "Mine", "Farm", "0"}, {"DUP", "Farm", "Mine", "0"}, {"ERASE", "Mine", "Farm", "0"}, {"ROAD", "Road", "Road", "2"}, {"TUNNEL", "OceanRoad", "OceanRoad", "0"}} {
			records = append(records, rules.RetailRawRecord{Kind: "terrain_improvement", ID: row.id, Fields: []rules.RetailRawField{{Key: "Class", Values: []string{row.class}}, {Key: "Excludes", Values: []string{row.excludes}}, {Key: "Level", Values: []string{row.level}}, {Key: "Effect", Fields: []rules.RetailRawField{{Key: "MoveCost", Values: []string{"25"}}}}}})
		}
		var err error
		rt.NativePublicWorks, err = rules.ImportNativePublicWorks(records)
		if err != nil {
			t.Fatal(err)
		}
		rt.TerrainImprovements = nil
		rt.NativeConnectivity = &rules.RuntimeNativeConnectivity{Version: rules.OriginalNativeConnectivityVersion, Terrains: []rules.NativeConnectivityTerrain{{ID: TerrainPlains, Movement: rules.NativeMoveLand}}, Improvements: []rules.NativeConnectivityImprovement{}}
		for _, r := range rt.NativePublicWorks.Records {
			rt.TerrainImprovements = append(rt.TerrainImprovements, rules.RuntimeTerrainImprovementDefinition{ID: r.ID})
			rt.NativeConnectivity.Improvements = append(rt.NativeConnectivity.Improvements, rules.NativeConnectivityImprovement{ID: r.ID, AddsLand: r.Class&2 != 0 || r.Class&128 != 0, CanalTunnel: r.Class&128 != 0})
		}
	})
	grid, _ := topology.New(topology.Flat, 2, 1)
	s.Topology = &grid
	if err := InitializeNativeCellObjects(&s); err != nil {
		t.Fatal(err)
	}
	return s, mustNativeRuntime(t, s)
}

// Cell::InsertDBImprovement scans BACKWARD. An unexcluded duplicate stops the
// scan but does not undo exclusions already removed from higher source slots.
func TestNativeCellInsertDBImprovementReversePrefixAndMixedOrder(t *testing.T) {
	s, rt := nativeCellObjectsFixture(t)
	s.TradeRoutes = []TradeRoute{{ID: "route"}}
	tile := &s.Tiles[0]
	tile.NativeCellObjects.Objects = []NativeCellObject{{Kind: NativeCellObjectDBImprovement, ID: "KEEP"}, {Kind: NativeCellObjectDBImprovement, ID: "DUP"}, {Kind: NativeCellObjectTradeRoute, ID: "route"}, {Kind: NativeCellObjectDBImprovement, ID: "ERASE"}}
	tile.NativeEnvironment.Movement |= rules.NativeMoveTrade
	if err := insertNativeCellDBImprovement(context.Background(), &s, rt, "t0", "DUP"); err != nil {
		t.Fatal(err)
	}
	want := []NativeCellObject{{Kind: NativeCellObjectDBImprovement, ID: "KEEP"}, {Kind: NativeCellObjectDBImprovement, ID: "DUP"}, {Kind: NativeCellObjectTradeRoute, ID: "route"}}
	if !reflect.DeepEqual(s.Tiles[0].NativeCellObjects.Objects, want) {
		t.Fatal(s.Tiles[0].NativeCellObjects.Objects)
	}
	if err := insertNativeCellDBImprovement(context.Background(), &s, rt, "t0", "ROAD"); err != nil {
		t.Fatal(err)
	}
	if s.Tiles[0].NativeEnvironment.Categories.RoadLevel != 2 || s.Tiles[0].NativeEnvironment.Movement&rules.NativeMoveTrade == 0 {
		t.Fatal("road CalcMovementType lost actual trade cache")
	}
	// Same class is NOT an independent exclusion predicate.
	rt.NativePublicWorks.Records[0].Excludes = 0
	if err := insertNativeCellDBImprovement(context.Background(), &s, rt, "t0", "KEEP"); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(s.Tiles[0].NativeCellObjects.Objects[:3], want) {
		t.Fatal("sameclass or duplicate prefix reordered")
	}
}

func TestNativeCellObjectsFreshKnownEmptyOldUnknownAndOwnedRestart(t *testing.T) {
	s, rt := nativeCellObjectsFixture(t)
	if s.Tiles[0].NativeCellObjects.Objects == nil || s.Tiles[0].NativeEnvironment.Categories == nil {
		t.Fatal("fresh empty unknown")
	}
	if err := insertNativeCellDBImprovement(context.Background(), &s, rt, "t0", "TUNNEL"); err != nil {
		t.Fatal(err)
	}
	if !s.Tiles[0].NativeEnvironment.Categories.CanalTunnel {
		t.Fatal("ocean road did not set actual raw canal")
	}
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var restored State
	if err := json.Unmarshal(raw, &restored); err != nil {
		t.Fatal(err)
	}
	if err := validateNativeCellObjects(restored); err != nil {
		t.Fatal(err)
	}
	cloned := cloneStateForNormalization(restored)
	cloned.Tiles[0].NativeCellObjects.Objects[0].ID = "other"
	cloned.Tiles[0].NativeEnvironment.Categories.CanalTunnel = false
	if restored.Tiles[0].NativeCellObjects.Objects[0].ID != "TUNNEL" || !restored.Tiles[0].NativeEnvironment.Categories.CanalTunnel {
		t.Fatal("clone borrowed source objects/categories")
	}
	restored.Tiles[0].NativeCellObjects = nil
	before, _ := json.Marshal(restored)
	if err := insertNativeCellDBImprovement(context.Background(), &restored, rt, "t0", "ROAD"); err == nil {
		t.Fatal("missing old history guessed")
	}
	after, _ := json.Marshal(restored)
	if !bytes.Equal(before, after) {
		t.Fatal("unknown failure mutated")
	}
	if err := InitializeNativeCellObjects(&s); err == nil {
		t.Fatal("historical reinitialize")
	}
}

func TestNativeCellInsertDBImprovementCancellationProbeAndMalformedAtomic(t *testing.T) {
	s, rt := nativeCellObjectsFixture(t)
	for _, name := range []string{"cancel", "nil-context", "probe", "missing", "bad-level"} {
		t.Run(name, func(t *testing.T) {
			next := cloneStateForNormalization(s)
			ctx := context.Background()
			id := "ROAD"
			switch name {
			case "cancel":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			case "nil-context":
				ctx = nil
			case "probe":
				next.NativeSourcePreflight = true
			case "missing":
				id = "missing"
			case "bad-level":
				next.Tiles[0].NativeEnvironment.Categories.RoadLevel = 4
			}
			before, _ := json.Marshal(next)
			if err := insertNativeCellDBImprovement(ctx, &next, rt, "t0", id); err == nil {
				t.Fatal("invalid mutation accepted")
			}
			after, _ := json.Marshal(next)
			if !bytes.Equal(before, after) {
				t.Fatal("invalid mutation published prefix")
			}
		})
	}
}
