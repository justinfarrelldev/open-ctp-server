package visibility

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

// Player::GetNearestAirfield enumerates the actor's complete OWN installation
// list, not currently visible foreign overlays. Legitimate own current objects
// remain known outside LOS; only position/type/progress/refuel capability, not
// hidden world terrain/yields/foreign object IDs, are projected here.
func TestInstallationsProjectCompleteOwnObjectsOutsideSightWithoutForeignRoster(t *testing.T) {
	state := fixtureState()
	state.Tiles = append(state.Tiles, engine.Tile{ID: "far", X: 20, Y: 3, Terrain: engine.TerrainPlains, Open: true})
	state.Overlays = []engine.TileOverlay{{ID: "own-airfield", TileID: "far", OwnerID: "a", Kind: "improvement", ImprovementID: "TILEIMP_AIRFIELD", Airport: true}, {ID: "own-pending", TileID: "far", OwnerID: "a", Kind: "improvement", ImprovementID: "TILEIMP_AIRFIELD", Airport: true, Remaining: 2}, {ID: "FOREIGN_OVERLAY_TOKEN", TileID: "1,0", OwnerID: "b", Kind: "improvement", ImprovementID: "TILEIMP_AIRFIELD", Airport: true}, {ID: "HIDDEN_OVERLAY_TOKEN", TileID: "far", OwnerID: "b", Kind: "improvement", ImprovementID: "TILEIMP_AIRFIELD", Airport: true}}
	projection, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	if len(projection.Installations) != 2 {
		t.Fatal("own installation roster was sight-filtered or included foreign objects")
	}
	for _, own := range projection.Installations {
		if !own.PositionKnown || own.X != 20 || own.Y != 3 || own.TileID != "far" || !own.Airport || own.ImprovementID != "TILEIMP_AIRFIELD" {
			t.Fatalf("owned installation public coordinates/capability=%+v", own)
		}
	}
	if projection.Installations[0].ID != "own-airfield" || projection.Installations[1].Remaining != 2 {
		t.Fatal("owned installation source ID/stable order/pending progress lost")
	}
	for _, tile := range projection.Tiles {
		if tile.ID == "far" {
			t.Fatal("owned installation metadata revealed previously unknown terrain/inspection cell")
		}
	}
	state.Overlays[2].ID = "CHANGED_FOREIGN_TOKEN"
	state.Overlays[2].Airport = false
	state.Overlays[3].Airport = false
	state.Overlays = append(state.Overlays, engine.TileOverlay{ID: "OTHER_FOREIGN_TOKEN", TileID: "far", OwnerID: "b", Kind: "improvement", ImprovementID: "TILEIMP_AIRFIELD", Airport: true})
	other, err := Project(state, "a")
	if err != nil || !reflect.DeepEqual(projection, other) {
		t.Fatal("visible/hidden foreign private installation roster or refuel capability changed own viewer facts")
	}
	raw, err := json.Marshal(projection)
	if err != nil || strings.Contains(string(raw), "FOREIGN_OVERLAY_TOKEN") || strings.Contains(string(raw), "HIDDEN_OVERLAY_TOKEN") {
		t.Fatal("private foreign installation identity reached viewer serialization")
	}
}
func TestInstallationsMissingLegacyPositionNeverBecomesKnownOrigin(t *testing.T) {
	state := fixtureState()
	state.Overlays = []engine.TileOverlay{{ID: "legacy", TileID: "missing-legacy-tile", OwnerID: "a", Kind: "improvement", ImprovementID: "TILEIMP_AIRFIELD", Airport: true}, {ID: "park", TileID: "0,0", OwnerID: "a", Kind: "park"}}
	projection, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	if len(projection.Installations) != 1 || projection.Installations[0].PositionKnown || projection.Installations[0].X != 0 || projection.Installations[0].Y != 0 {
		t.Fatal("legacy missing geometry guessed origin or noninstallation overlay entered own installation list")
	}
}

func TestInstallationsLegacyOmissionAndCallerOwnership(t *testing.T) {
	state := fixtureState()
	projection, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(projection)
	if strings.Contains(string(raw), `"installations"`) {
		t.Fatal("legacy/no-owned-installation payload changed")
	}
	state.Overlays = []engine.TileOverlay{{ID: "own", TileID: "0,0", OwnerID: "a", Kind: "improvement", ImprovementID: "TILEIMP_AIRFIELD", Airport: true}}
	projection, err = Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	projection.Installations[0].X = 999
	projection.Installations[0].Airport = false
	other, err := Project(state, "a")
	if err != nil || other.Installations[0].X != 0 || !other.Installations[0].Airport {
		t.Fatal("caller mutation changed rebuilt/canonical own installation state")
	}
}
