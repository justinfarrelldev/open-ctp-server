package visibility

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestProductionCandidateProjectionCancellationDoesNotPublishPartialForecasts(t *testing.T) {
	s := productionOptionsState(t)
	s.Nations = []engine.Nation{{ID: "a"}, {ID: "b"}}
	before := mustStateJSON(t, s)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	p, err := ProjectContext(ctx, s, "a")
	if !errors.Is(err, context.Canceled) || !reflect.DeepEqual(p, Projection{}) {
		t.Fatal("canceled projection published partial candidates", p, err)
	}
	if !reflect.DeepEqual(before, mustStateJSON(t, s)) {
		t.Fatal("canceled projection changed state")
	}
}

func TestProductionCandidateProjectionDoesNotExposeVisibleForeignCityEconomy(t *testing.T) {
	s := productionOptionsState(t)
	s.Nations = []engine.Nation{{ID: "a"}, {ID: "b"}}
	s.Units[0].VisibilityRange = 3
	s.Cities = append(s.Cities, engine.City{ID: "foreign", OwnerID: "b", TileID: "2,0", Population: 7})
	p, err := Project(s, "a")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Cities) != 2 || p.Cities[0].ProductionOptions == nil || p.Cities[0].ProductionOptions.CandidateForecasts == nil {
		t.Fatal("fixture must show both cities and own forecasts", p.Cities)
	}
	s.Cities[1].StoredProduction = 987654
	s.Nations[1].PublicWorks = 12345
	fresh, err := Project(s, "a")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p.Cities[0].ProductionOptions, fresh.Cities[0].ProductionOptions) {
		t.Fatal("foreign private economy changed own observation")
	}
	if city := fresh.Cities[1]; city.ID != "foreign" || city.Stale || city.ProductionOptions != nil || city.ProductionForecast != nil {
		t.Fatal("visible foreign city exposed forecasts", city)
	}
}
