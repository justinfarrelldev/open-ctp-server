package visibility

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestHugeSparseObserverBytes(t *testing.T) {
	seed := requestWorkCanonicalWorld(t)
	state, err := Update(seed)
	if err != nil {
		t.Fatal(err)
	}
	canonical, err := engine.CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	input, err := AIInput(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	// Hashes captured on fb8e53f4, before changing the observer paths.
	if got := fmt.Sprintf("%x", sha256.Sum256(canonical)); got != "53e245583f3372cb0bdcd4e3575625fea35177a3e5be282dd7e2f3f60b0dec5c" {
		t.Errorf("canonical state after fog update: %s", got)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(input)); got != "34761ea41cec7bc497df6b7794550f0fe85cd451d26543a843204ba510100916" {
		t.Errorf("actor a projection: %s", got)
	}
	// A change beyond every owned sight footprint cannot affect the controller's input (including its legal choices).
	seed.Tiles[0].Terrain = engine.TerrainForest
	changed, err := Update(seed)
	if err != nil {
		t.Fatal(err)
	}
	other, err := AIInput(changed, "a")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(other, input) {
		t.Error("hidden terrain changed AI input")
	}
}

func BenchmarkFogRosterSight9800(b *testing.B) {
	s := requestWorkWorld()
	_ = visibleTiles(s)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = visibleTiles(s)
	}
}

func TestViewerFogIndicesKeepLastOwnObservation(t *testing.T) {
	fog := []engine.FogObservation{{PlayerID: "a", TileID: "old"}, {PlayerID: "b", TileID: "foreign"}, {PlayerID: "a", TileID: "old"}, {PlayerID: "b", TileID: "old"}}
	indices := viewerFogIndices(fog, "a")
	index, ok := indices["old"]
	if !ok || len(indices) != 1 || index != 2 {
		t.Fatalf("unexpected remembered tile indices: %v", indices)
	}
}

func BenchmarkSparseAIInput9800(b *testing.B) {
	state, err := Update(requestWorkCanonicalWorld(b))
	if err != nil {
		b.Fatal(err)
	}
	if _, err = AIInput(state, "a"); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err = AIInput(state, "a"); err != nil {
			b.Fatal(err)
		}
	}
}
