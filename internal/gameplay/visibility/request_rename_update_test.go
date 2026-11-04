package visibility

import (
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestRenameUpdatesOnlyCurrentCityObserversWithoutRebuildingMap(t *testing.T) {
	seed := requestWorkCanonicalWorld(t)
	seed.Units = []engine.Unit{{ID: "observer", OwnerID: "b", TileID: "10,11", VisibilityRange: 2}}
	seed.Fog = []engine.FogObservation{{PlayerID: "c", TileID: "10,10", Turn: seed.Phase.Turn, Terrain: engine.TerrainPlains, CityID: "city-0", CityName: "Hidden old name", CityOwnerID: "a"}}
	before, err := Update(seed)
	if err != nil {
		t.Fatal(err)
	}
	after, _, _, err := engine.Apply(before, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "rename-local", ActorPlayerID: "a", Type: engine.CommandRenameCity, Payload: []byte(`{"city_id":"city-0","name":"New name"}`)}, before.Rules, engine.Sources{Clock: topologyClock{}, IDs: &topologyIDs{}, RNG: topologyRNG{}})
	if err != nil {
		t.Fatal(err)
	}
	want, err := Update(after)
	if err != nil {
		t.Fatal(err)
	}
	got, err := UpdateAfterCommand(before, after, engine.CommandRenameCity)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal("incremental rename changed observer boundary", err)
	}
	for _, row := range got.Fog {
		if row.PlayerID == "c" && row.TileID == "10,10" && row.CityName != "Hidden old name" {
			t.Fatal("hidden city name refreshed")
		}
	}
	full := testing.AllocsPerRun(3, func() {
		if _, err := Update(after); err != nil {
			panic(err)
		}
	})
	narrow := testing.AllocsPerRun(3, func() {
		if _, err := UpdateAfterCommand(before, after, engine.CommandRenameCity); err != nil {
			panic(err)
		}
	})
	if narrow >= full/2 {
		t.Fatalf("city rename still rebuilt whole-map observations: %.0f/%.0f allocations", narrow, full)
	}
}
