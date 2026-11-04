package visibility

import (
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestQueueFogReuseRefreshesOnlyCurrentRiverRevisionWithoutRefreshingHiddenMemory(t *testing.T) {
	seed := requestWorkCanonicalWorld(t)
	for i := range seed.Tiles {
		if seed.Tiles[i].ID == "10,10" || seed.Tiles[i].ID == "99,97" {
			seed.Tiles[i].River = true
		}
	}
	// A legacy hidden row can coincidentally carry the current revision/turn.
	// Neither number is a current-visibility grant.
	seed.Fog = []engine.FogObservation{{PlayerID: "a", TileID: "99,97", Turn: seed.Phase.Turn, Terrain: engine.TerrainPlains, Inspection: &engine.TileInspection{RiverGeometry: &engine.RiverGeometry{Version: "ctp2-river-edges-v1", ObservedRevision: seed.Revision}}}}
	before, err := Update(seed)
	if err != nil {
		t.Fatal(err)
	}
	after, _, _, err := engine.Apply(before, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "river-queue", ActorPlayerID: "a", Type: engine.CommandQueueProduction, Payload: []byte(`{"city_id":"city-0","item":{"id":"warehouse","kind":"building","cost":20}}`)}, before.Rules, engine.Sources{Clock: topologyClock{}, IDs: &topologyIDs{}, RNG: topologyRNG{}})
	if err != nil {
		t.Fatal(err)
	}
	want, err := Update(after)
	if err != nil {
		t.Fatal(err)
	}
	got, err := UpdateAfterCommand(before, after, engine.CommandQueueProduction)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal("queue fog reuse failed exact visible-river revision boundary", err)
	}
	for _, row := range got.Fog {
		if row.PlayerID == "a" && row.TileID == "99,97" && row.Inspection.RiverGeometry.ObservedRevision != seed.Revision {
			t.Fatal("hidden same-turn/revision river memory became freshly observed")
		}
	}
	for _, row := range before.Fog {
		if row.Inspection != nil && row.Inspection.RiverGeometry != nil && row.Inspection.RiverGeometry.ObservedRevision != seed.Revision {
			t.Fatal("post-command revision patch borrowed pre-command fog graph")
		}
	}
}
