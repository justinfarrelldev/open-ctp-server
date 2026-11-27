package visibility

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestSliderOwnerCitiesSeparatesRememberedAndCurrent(t *testing.T) {
	state := engine.State{
		Phase: engine.PhaseState{Turn: 7}, Tiles: []engine.Tile{{ID: "fog"}, {ID: "now"}},
		Fog: []engine.FogObservation{{CityID: "lost", CityOwnerID: "a", Turn: 3}},
		Cities: []engine.City{
			{ID: "actual-hidden", TileID: "fog", OwnerID: "a"}, {ID: "foreign", TileID: "now", OwnerID: "b"},
			{ID: "own", TileID: "now", OwnerID: "a", Population: 2, Specialists: map[string]int{"worker": 2}, Queue: []engine.ProductionItem{{ID: "private-queue"}}},
		},
	}
	read := ownPolicyInspection{memory: map[string]int{"fog": 0}, visible: map[string]bool{"now": true}, rows: []int{0, 1}}
	var p Projection
	readSliderCitiesAndForm(&p, state, "a", &read)
	cities := p.Cities
	if len(cities) != 2 || cities[0].ID != "lost" || !cities[0].Stale || cities[0].Observed != 3 || cities[1].ID != "own" || cities[1].Stale || cities[1].Observed != 7 {
		t.Fatal(cities)
	}
	cities[1].Specialists["worker"] = 0
	if state.Cities[2].Specialists["worker"] != 2 || cities[1].Queue != nil {
		t.Fatal("slider census borrowed writable source")
	}
}
