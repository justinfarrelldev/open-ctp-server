package visibility

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

// Current observed improvement roster is complete; last-seen terrain is NOT a
// certificate of current bridge state. No hidden canonical cell is consulted.
func TestNativeConnectivityCurrentPublicProducer(t *testing.T) {
	profile := &rules.RuntimeNativeConnectivity{Version: rules.OriginalNativeConnectivityVersion, Terrains: []rules.NativeConnectivityTerrain{{ID: "sea", Movement: rules.NativeMoveSea}}, Improvements: []rules.NativeConnectivityImprovement{{ID: "T", AddsLand: true, CanalTunnel: true}}}
	tiles := []TileProjection{{ID: "now", Terrain: "sea", Observed: 8, Overlays: []TileOverlayProjection{{Kind: "improvement", ImprovementID: "T"}}}, {ID: "past", Terrain: "sea", Stale: true, Observed: 7}, {ID: "pending", Terrain: "sea", Observed: 8, Overlays: []TileOverlayProjection{{Kind: "improvement", ImprovementID: "T", Remaining: 1}}}}
	if err := ProjectNativeConnectivity(context.Background(), tiles, 8, profile); err != nil {
		t.Fatal(err)
	}
	if tiles[0].NativeConnectivity == nil || !tiles[0].NativeConnectivity.CanalTunnel || tiles[0].NativeConnectivity.Movement != rules.NativeMoveLand|rules.NativeMoveSea {
		t.Fatal("actual tunnel missing", tiles)
	}
	if tiles[1].NativeConnectivity != nil || tiles[2].NativeConnectivity == nil || tiles[2].NativeConnectivity.CanalTunnel {
		t.Fatal("stale/pending tunnel became current")
	}
	tiles[0].Overlays[0].ImprovementID = "missing"
	if err := ProjectNativeConnectivity(context.Background(), tiles, 8, profile); err != nil || tiles[0].NativeConnectivity != nil {
		t.Fatal("missing record guessed no tunnel", err)
	}
}
