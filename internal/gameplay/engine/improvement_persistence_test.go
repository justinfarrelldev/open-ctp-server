package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"reflect"
	"testing"
)

// TerrImproveData::Complete inserts non-terraform DB improvements and creates
// persistent installations. Zero economic yields do NOT mean a one-shot job.
func TestCompletedImprovementPreservesEveryPersistentCapabilityAcrossRounds(t *testing.T) {
	persistent := map[string]bool{"NativeConnectivity": true, "MovementCostDelta": true, "YieldFood": true, "YieldProduction": true, "YieldGold": true, "DefenseBonusPercent": true, "HealRatePercent": true, "VisionRange": true, "RadarRange": true, "Airport": true, "Radar": true, "ListeningPost": true, "CanUpgrade": true, "Endgame": true, "CanSee": true, "Freight": true, "IntBorderRadius": true, "SquaredBorderRadius": true}
	metadata := map[string]bool{"NativeWork": true, "ID": true, "TileID": true, "Kind": true, "OwnerID": true, "Remaining": true, "TargetTerrain": true, "ImprovementID": true, "PollutionDelta": true}
	shape := reflect.TypeOf(TileOverlay{})
	for index := 0; index < shape.NumField(); index++ {
		field := shape.Field(index)
		if !persistent[field.Name] && !metadata[field.Name] {
			t.Fatalf("classify new TileOverlay field %q as persistent or one-shot/metadata", field.Name)
		}
	}
	for name := range persistent {
		t.Run(name, func(t *testing.T) {
			overlay := TileOverlay{ID: "installation", TileID: "home", OwnerID: "own", Kind: "improvement", ImprovementID: "IMPROVEMENT", Remaining: 1}
			value := reflect.ValueOf(&overlay).Elem().FieldByName(name)
			switch value.Kind() {
			case reflect.Int:
				value.SetInt(1)
			case reflect.Bool:
				value.SetBool(true)
			case reflect.Pointer:
				value.Set(reflect.ValueOf(&rules.NativeConnectivityImprovement{ID: "IMPROVEMENT", AddsLand: true, CanalTunnel: true}))
			case reflect.Slice:
				value.Set(reflect.ValueOf([]string{"Standard"}))
			default:
				t.Fatal("extend persistent capability fixture for new field kind")
			}
			state := State{Tiles: []Tile{{ID: "home", Terrain: TerrainPlains}}, Overlays: []TileOverlay{overlay}}
			advanceTerraform(&state)
			if len(state.Overlays) != 1 || state.Overlays[0].Remaining != 0 {
				t.Fatal("completion discarded a persistent non-economic improvement capability")
			}
			advanceTerraform(&state)
			if len(state.Overlays) != 1 {
				t.Fatal("subsequent round discarded completed installation")
			}
		})
	}
}
func TestCompletedImprovementStillConsumesTerraformAndPollutionJobsOnce(t *testing.T) {
	state := State{Tiles: []Tile{{ID: "transform", Terrain: TerrainPlains}, {ID: "cleanup", Terrain: TerrainPlains, Pollution: 2}}, Overlays: []TileOverlay{{ID: "terraform", TileID: "transform", Kind: "improvement", ImprovementID: "TERRAFORM", Remaining: 1, TargetTerrain: TerrainForest}, {ID: "cleanup", TileID: "cleanup", Kind: "improvement", ImprovementID: "CLEANUP", Remaining: 1, PollutionDelta: -1}}}
	advanceTerraform(&state)
	if len(state.Overlays) != 0 || state.Tiles[0].Terrain != TerrainForest || state.Tiles[1].Pollution != 1 {
		t.Fatal("completed one-shot work retained or failed to apply exactly once")
	}
	advanceTerraform(&state)
	if state.Tiles[1].Pollution != 1 {
		t.Fatal("completed cleanup applied twice")
	}
}
