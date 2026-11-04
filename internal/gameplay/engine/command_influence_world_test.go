package engine

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestCancelledTerrainWorkDoesNotRepairUnchangedSparseInfluence(t *testing.T) {
	state, runtime := territoryState(t)
	if err := foundCity(&state, "player-a", FoundCityPayload{UnitID: "settler-a", CityID: "home"}, runtime); err != nil {
		t.Fatal(err)
	}
	for n := range state.Tiles {
		if state.Tiles[n].ID == "1,1" {
			state.Tiles[n].InfluenceCityID = ""
		}
		if state.Tiles[n].ID == "1,0" {
			state.Tiles[n].Terrain = TerrainForest
		}
	}
	state.Overlays = []TileOverlay{{ID: "pending-terrain", TileID: "1,0", Kind: "terraform", OwnerID: "player-a", Remaining: 2, TargetTerrain: TerrainPlains}}
	admitted, err := canonicalClone(state)
	if err != nil {
		t.Fatal(err)
	}
	before := append([]Tile(nil), admitted.Tiles...)
	next, _, _, err := Apply(admitted, Command{SchemaVersion: CommandSchemaV1, ID: "cancel-world", ActorPlayerID: "player-a", Type: CommandCancelTerraform, Payload: json.RawMessage(`{"tile_id":"1,0"}`)}, admitted.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	if len(next.Overlays) != 0 {
		t.Fatal("actual cancellation body did not run")
	}
	if !reflect.DeepEqual(next.Tiles, before) {
		t.Fatal("terrain label repaired unrelated influence despite identical complete dependencies")
	}
}
