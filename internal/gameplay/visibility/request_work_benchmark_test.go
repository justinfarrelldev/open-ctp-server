package visibility

import (
	"fmt"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

// Isolates the production request's CPU stages (not DB/auth/network), retaining
// full response projection and canonical persistence bytes. Not an AI-parity or
// complete-game/whole-turn budget acceptance benchmark.
func requestWorkWorld() engine.State {
	s := fixtureState()
	s.Topology = &topology.Grid{Shape: topology.Flat, Width: 100, Height: 98}
	s.Tiles = nil
	s.Units = nil
	s.Cities = nil
	s.Players = nil
	s.Nations = nil
	s.Phase.ActivePlayerOrder = nil
	for _, id := range []string{"a", "b", "c", "d"} {
		s.Players = append(s.Players, engine.Player{ID: id, NationID: id, Lifecycle: engine.PlayerActive, Controller: engine.ControllerHuman})
		s.Nations = append(s.Nations, engine.Nation{ID: id, Gold: 1000})
		s.Phase.ActivePlayerOrder = append(s.Phase.ActivePlayerOrder, id)
	}
	for y := 0; y < 98; y++ {
		for x := 0; x < 100; x++ {
			s.Tiles = append(s.Tiles, engine.Tile{ID: fmt.Sprintf("%d,%d", x, y), X: x, Y: y, Terrain: engine.TerrainPlains, Open: true})
		}
	}
	for i := 0; i < 8; i++ {
		owner := s.Players[i%4].ID
		s.Cities = append(s.Cities, engine.City{ID: fmt.Sprintf("city-%d", i), Name: fmt.Sprintf("City %d", i), OwnerID: owner, TileID: fmt.Sprintf("%d,%d", 10+i*10, 10+i*10), Population: 2})
	}
	return s
}
func requestWorkCanonicalWorld(tb testing.TB) engine.State {
	tb.Helper()
	raw, err := engine.CanonicalStateJSON(requestWorkWorld())
	if err != nil {
		tb.Fatal(err)
	}
	state, err := engine.DecodeCanonicalStateJSON(raw)
	if err != nil {
		tb.Fatal(err)
	}
	return state
}
func BenchmarkQueueRequestWork9800(b *testing.B)       { benchmarkQueueRequestWork9800(b, false) }
func BenchmarkQueueScopedRequestWork9800(b *testing.B) { benchmarkQueueRequestWork9800(b, true) }
func benchmarkQueueRequestWork9800(b *testing.B, scoped bool) {
	seed := requestWorkCanonicalWorld(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		before, err := Update(seed)
		if err != nil {
			b.Fatal(err)
		}
		next, _, _, err := engine.Apply(before, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "queue-benchmark", ActorPlayerID: "a", Type: engine.CommandQueueProduction, Payload: []byte(`{"city_id":"city-0","item":{"id":"warehouse","kind":"building","cost":20}}`)}, seed.Rules, engine.Sources{Clock: topologyClock{}, IDs: &topologyIDs{}, RNG: topologyRNG{}})
		if err != nil {
			b.Fatal(err)
		}
		if scoped {
			next, err = UpdateAfterCommand(before, next, engine.CommandQueueProduction)
		} else {
			next, err = Update(next)
		}
		if err != nil {
			b.Fatal(err)
		}
		if _, err = AIInput(next, "a"); err != nil {
			b.Fatal(err)
		}
		if _, err = engine.CanonicalStateJSON(next); err != nil {
			b.Fatal(err)
		}
	}
}
func BenchmarkFogUpdate9800(b *testing.B) {
	seed := requestWorkCanonicalWorld(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Update(seed); err != nil {
			b.Fatal(err)
		}
	}
}
