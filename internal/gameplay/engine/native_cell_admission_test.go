package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeCellObjectsClosedWireAndIndependentEnvelopeProtection(t *testing.T) {
	s, _ := nativeCellObjectsFixture(t)
	objects, _ := json.Marshal(s.Tiles[0].NativeCellObjects)
	categories, _ := json.Marshal(s.Tiles[0].NativeEnvironment.Categories)
	object, _ := json.Marshal(NativeCellObject{Kind: NativeCellObjectDBImprovement, ID: "ROAD"})
	for _, scope := range []struct {
		raw    []byte
		target func() any
	}{{objects, func() any { return new(NativeCellObjects) }}, {categories, func() any { return new(NativeCellCategories) }}, {object, func() any { return new(NativeCellObject) }}} {
		for _, bad := range [][]byte{[]byte(`{}`), []byte(`null`), append([]byte(`{"unknown":0,`), scope.raw[1:]...), append(append([]byte{}, scope.raw[:len(scope.raw)-1]...), []byte(`,"version":"x"}`)...)} {
			if err := json.Unmarshal(bad, scope.target()); err == nil {
				t.Fatal("open/null/duplicate native wire", string(bad))
			}
		}
	}
	raw, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeCanonicalStateJSON(raw); err != nil {
		t.Fatal("genuine full canonical restart", err)
	}
	// Independent root guard must protect the object list even without ENV.
	tile, _ := json.Marshal(Tile{ID: "cell", NativeCellObjects: s.Tiles[0].NativeCellObjects})
	forged := append([]byte(`{"tiles":[`), tile...)
	forged = append(forged, []byte(`],"Tiles":[]}`)...)
	if err := validateSourceCellEnvironmentJSON(forged); err == nil {
		t.Fatal("duplicate root erased objects without native ENV")
	}
	tileRaw, _ := json.Marshal(s.Tiles[0])
	for _, bad := range [][]byte{bytes.Replace(tileRaw, []byte(`"native_cell_objects":`), []byte(`"Native_Cell_Objects":`), 1), bytes.Replace(tileRaw, []byte(`"native_cell_objects":`), []byte(`"native_cell_objects":null,"native_cell_objects":`), 1)} {
		var tile Tile
		if err := json.Unmarshal(bad, &tile); err == nil {
			t.Fatal("alias/null tile metadata accepted")
		}
	}
	// A legitimate retained read owns all added child pointers.
	env, err := SourceCellEnvironment(s, "t0")
	if err != nil {
		t.Fatal(err)
	}
	env.Categories.RoadLevel = 3
	*env.TerrainMoveCost = 123
	if s.Tiles[0].NativeEnvironment.Categories.RoadLevel != 0 || *s.Tiles[0].NativeEnvironment.TerrainMoveCost != 100 {
		t.Fatal("getter aliases raw cache")
	}
}

func TestNativeCellObjectsRejectBorrowedMissingAndUnknownReferences(t *testing.T) {
	s, _ := nativeCellObjectsFixture(t)
	for _, name := range []string{"partial", "rules", "tile", "version", "nil-list", "kind", "db", "route", "terrain-improvement", "categories", "raw-range", "cost", "duplicate"} {
		t.Run(name, func(t *testing.T) {
			next := cloneStateForNormalization(s)
			cell := next.Tiles[0].NativeCellObjects
			switch name {
			case "partial":
				next.Tiles[1].NativeCellObjects = nil
			case "rules":
				cell.RulesHash = "other"
			case "tile":
				cell.TileID = "other"
			case "version":
				cell.Version = "future"
			case "nil-list":
				cell.Objects = nil
			case "kind":
				cell.Objects = []NativeCellObject{{Kind: "installation", ID: "x"}}
			case "db":
				cell.Objects = []NativeCellObject{{Kind: NativeCellObjectDBImprovement, ID: "missing"}}
			case "route":
				cell.Objects = []NativeCellObject{{Kind: NativeCellObjectTradeRoute, ID: "missing"}}
			case "terrain-improvement":
				cell.Objects = []NativeCellObject{{Kind: NativeCellObjectTerrainImprovement, ID: "missing"}}
			case "categories":
				next.Tiles[0].NativeEnvironment.Categories = nil
			case "raw-range":
				next.Tiles[0].NativeEnvironment.Categories.MineLevel = 4
			case "cost":
				next.Tiles[0].NativeEnvironment.TerrainMoveCost = nil
			case "duplicate":
				cell.Objects = []NativeCellObject{{Kind: NativeCellObjectDBImprovement, ID: "ROAD"}, {Kind: NativeCellObjectDBImprovement, ID: "ROAD"}}
			}
			if err := validateNativeCellObjects(next); err == nil {
				t.Fatal("malformed source accepted")
			}
		})
	}
}

func TestNativeCellObjectsOldNilNeverBackfillsAndGenuineWorldInitializesAll(t *testing.T) {
	old := fixtureState()
	before, _ := json.Marshal(old)
	if err := InitializeNativeCellObjects(&old); err == nil {
		t.Fatal("old state backfilled")
	}
	after, _ := json.Marshal(old)
	if !bytes.Equal(before, after) {
		t.Fatal("failed old initialization mutated")
	}
	s, _ := nativePhysicalWorldState(t, func(s *State, rt *rules.RuntimeRules) { rt.NativeCellObjectsVersion = rules.NativeCellObjectsVersion })
	for _, tile := range s.Tiles {
		if tile.NativeCellObjects == nil || tile.NativeEnvironment.Categories == nil || tile.NativeEnvironment.TerrainMoveCost == nil {
			t.Fatal("actual full world constructor omitted cell history")
		}
	}
	if err := validateNativeCellObjects(s); err != nil {
		t.Fatal(err)
	}
}

func TestNativeCellSourceCostFailureCannotPublishRoadOrExclusionPrefix(t *testing.T) {
	s, rt := nativeCellObjectsFixture(t)
	if err := insertNativeCellDBImprovement(context.Background(), &s, rt, "t0", "KEEP"); err != nil {
		t.Fatal(err)
	}
	*rt.NativePublicWorks.Records[3].Default.MovementCost = 0
	rt.NativePublicWorks.Records[3].Excludes = 4
	before, _ := json.Marshal(s)
	if err := insertNativeCellDBImprovement(context.Background(), &s, rt, "t0", "ROAD"); err == nil {
		t.Fatal("invalid source cost0 silently repaired")
	}
	after, _ := json.Marshal(s)
	if !bytes.Equal(before, after) {
		t.Fatal("invalid SetEnv leaked source prefix")
	}
}
