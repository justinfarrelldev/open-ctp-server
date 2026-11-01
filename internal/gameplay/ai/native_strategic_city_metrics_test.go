package ai

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestStrategicFrameConsumesOnlyBoundNativeOwnerCityMetrics(t *testing.T) {
	in, _ := strategicFrameFixture(t)
	in.Projection.Cities = []visibility.CityProjection{{ID: "own-city", OwnerID: "own", TileID: "home", Population: 1, Observed: in.Projection.Turn, Yields: &engine.Yield{Production: 999, Gold: 999}}}
	in.Projection.Rules.NativeStrategicCityMetricsVersion = rules.NativeStrategicCityMetricsVersion
	cacheTurn := 75
	growth, gold, happy := float64(-7), float64(0), 73.25
	source := &engine.NativeStrategicCityMetricsObservation{Version: rules.NativeStrategicCityMetricsVersion, GameID: in.GameID, PlayerID: "own", RulesHash: in.RulesHash, CatalogHash: in.CatalogHash, Revision: in.Projection.Revision, Sequence: in.EventSequence, Turn: in.Projection.Turn, Cities: []engine.NativeStrategicCityMetric{{ID: "own-city", CacheTurn: &cacheTurn, Metrics: engine.NativeCityEconomicMetrics{GrowthRate: &growth, GrossGold: &gold, Happiness: &happy}}}}
	in.Projection.NativeStrategicCityMetrics = source
	metrics, err := observeNativeStrategicCityMetrics(context.Background(), in)
	if err != nil || metrics["own-city"].GrowthRate == nil || *metrics["own-city"].GrowthRate != -7 || metrics["own-city"].GrossProduction != nil || metrics["own-city"].Value != nil {
		t.Fatal("independent raw source fields lost/guessed", metrics, err)
	}
	frame, err := ObserveStrategicFrame(context.Background(), in, nil)
	if err != nil || frame.Empire.NativeEconomyKnown || frame.Analysis.Cities[0].Metrics != nil || frame.Analysis.Cities[0].Value != nil {
		t.Fatal("partial source got whole economy completion", frame, err)
	}
	for _, kind := range []string{"actor", "revision", "sequence", "turn", "pin", "catalog", "duplicate", "foreign", "missing"} {
		t.Run(kind, func(t *testing.T) {
			next := *source
			next.Cities = append([]engine.NativeStrategicCityMetric(nil), source.Cities...)
			switch kind {
			case "actor":
				next.PlayerID = "enemy"
			case "revision":
				next.Revision--
			case "sequence":
				next.Sequence++
			case "turn":
				next.Turn--
			case "pin":
				next.RulesHash = in.CatalogHash
			case "catalog":
				next.CatalogHash = in.RulesHash
			case "duplicate":
				next.Cities = append(next.Cities, next.Cities[0])
			case "foreign":
				next.Cities[0].ID = "foreign"
			case "missing":
				next.Cities = []engine.NativeStrategicCityMetric{}
			}
			current := in
			current.Projection.NativeStrategicCityMetrics = &next
			if _, err := ObserveStrategicFrame(context.Background(), current, nil); err == nil {
				t.Fatal("unbound source metrics admitted", kind)
			}
		})
	}
}
