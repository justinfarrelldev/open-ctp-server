package visibility

import (
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestQueueOnlyVisibilityUpdateReusesBoundaryWithoutRebuildingMap(t *testing.T) {
	before, err := Update(requestWorkCanonicalWorld(t))
	if err != nil {
		t.Fatal(err)
	}
	after, _, _, err := engine.Apply(before, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "queue", ActorPlayerID: "a", Type: engine.CommandQueueProduction, Payload: []byte(`{"city_id":"city-0","item":{"id":"warehouse","kind":"building","cost":20}}`)}, before.Rules, engine.Sources{Clock: topologyClock{}, IDs: &topologyIDs{}, RNG: topologyRNG{}})
	if err != nil {
		t.Fatal(err)
	}
	want, err := Update(after)
	if err != nil {
		t.Fatal(err)
	}
	got, err := UpdateAfterCommand(before, after, engine.CommandQueueProduction)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal("queue-only observation boundary changed", err)
	}
	full := testing.AllocsPerRun(3, func() {
		if _, err := Update(after); err != nil {
			panic(err)
		}
	})
	narrow := testing.AllocsPerRun(3, func() {
		if _, err := UpdateAfterCommand(before, after, engine.CommandQueueProduction); err != nil {
			panic(err)
		}
	})
	if narrow >= full/2 {
		t.Fatalf("queue-only post boundary still rebuilt the map: narrow %.0f/full %.0f allocations", narrow, full)
	}
}
func TestQueueLabelCannotHideActualObservationChanges(t *testing.T) {
	before, err := Update(fixtureState())
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*engine.State){
		"move":      func(s *engine.State) { s.Units[0].TileID = "1,0" },
		"name":      func(s *engine.State) { s.Cities[0].Name = "Renamed" },
		"turn":      func(s *engine.State) { s.Phase.Turn++ },
		"terrain":   func(s *engine.State) { s.Tiles[0].Terrain = engine.TerrainForest },
		"effect":    func(s *engine.State) { s.Units[0].VisibilityRange = 6 },
		"ownership": func(s *engine.State) { s.Cities[0].OwnerID = "a" },
	} {
		t.Run(name, func(t *testing.T) {
			raw, err := engine.CanonicalStateJSON(before)
			if err != nil {
				t.Fatal(err)
			}
			after, err := engine.DecodeCanonicalStateJSON(raw)
			if err != nil {
				t.Fatal(err)
			}
			change(&after)
			want, wantErr := Update(after)
			got, gotErr := UpdateAfterCommand(before, after, engine.CommandQueueProduction)
			if (gotErr != nil) != (wantErr != nil) || gotErr == nil && !reflect.DeepEqual(got, want) {
				t.Fatal("submitted queue label suppressed actual observation changes", gotErr, wantErr)
			}
		})
	}
}
func TestQueueVisibilityFastPathStillValidatesChangedQueue(t *testing.T) {
	before, err := Update(fixtureState())
	if err != nil {
		t.Fatal(err)
	}
	after := before
	after.Cities = append([]engine.City(nil), before.Cities...)
	after.Cities[0].Queue = []engine.ProductionItem{{ID: "invalid", Kind: "invalid", Cost: -1}}
	if _, err := UpdateAfterCommand(before, after, engine.CommandQueueProduction); err == nil {
		t.Fatal("queue optimization skipped authoritative state validation")
	}
}
