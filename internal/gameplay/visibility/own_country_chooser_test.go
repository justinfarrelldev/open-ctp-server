package visibility

import (
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestCountryGovernmentCensusUsesLastObservedCity(t *testing.T) {
	s := engine.State{Phase: engine.PhaseState{Turn: 5}, Tiles: []engine.Tile{{ID: "hidden"}, {ID: "visible"}}, Fog: []engine.FogObservation{{CityID: "old", CityOwnerID: "owner", Turn: 2}}, Cities: []engine.City{{ID: "secret", OwnerID: "owner", TileID: "hidden"}, {ID: "foreign", OwnerID: "other", TileID: "visible", Population: 99}}}
	read := ownPolicyInspection{rows: []int{0, 1}, visible: map[string]bool{"visible": true}, memory: map[string]int{"hidden": 0}}
	want := []CityProjection{{ID: "foreign", OwnerID: "other", Observed: 5}, {ID: "old", OwnerID: "owner", Observed: 2, Stale: true}}
	if got := countryGovernmentCensus(s, &read); !reflect.DeepEqual(got, want) {
		t.Fatalf("city census = %+v", got)
	}
}
