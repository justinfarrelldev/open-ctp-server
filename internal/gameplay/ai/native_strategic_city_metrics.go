package ai

import (
	"context"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Observer admission only, never source policy/history authority. Values come
// from the SAME authenticated prepared projection; no canonical lookup/forecast
// or foreign rank is available here. Unknown source fields stay independent.
func observeNativeStrategicCityMetrics(ctx context.Context, in ControllerInput) (map[string]engine.NativeCityEconomicMetrics, error) {
	if err := validateOwnedTransportInput(ctx, in); err != nil {
		return nil, err
	}
	source := in.Projection.NativeStrategicCityMetrics
	out := map[string]engine.NativeCityEconomicMetrics{}
	if source == nil {
		return out, nil
	}
	if in.Projection.Rules == nil || in.Projection.Rules.NativeStrategicCityMetricsVersion != rules.NativeStrategicCityMetricsVersion || source.GameID != in.GameID || source.PlayerID != in.Projection.ViewerPlayerID || source.RulesHash != in.RulesHash || source.CatalogHash != in.CatalogHash || source.Revision != in.Projection.Revision || source.Sequence != in.EventSequence || source.Turn != in.Projection.Turn {
		return nil, fmt.Errorf("native strategic metric observation frame mismatch")
	}
	if err := engine.ValidateNativeStrategicCityMetrics(*source); err != nil {
		return nil, err
	}
	own := map[string]bool{}
	for _, city := range in.Projection.Cities {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if city.OwnerID == in.Projection.ViewerPlayerID {
			if own[city.ID] || city.Stale || city.Observed != in.Projection.Turn {
				return nil, fmt.Errorf("native strategic metric own city observation mismatch")
			}
			own[city.ID] = true
		}
	}
	if len(own) != len(source.Cities) {
		return nil, fmt.Errorf("native strategic metric complete cohort mismatch")
	}
	copyValue := func(v *float64) *float64 {
		if v == nil {
			return nil
		}
		n := *v
		return &n
	}
	for _, city := range source.Cities {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !own[city.ID] {
			return nil, fmt.Errorf("native strategic metric foreign city reference")
		}
		m := city.Metrics
		out[city.ID] = engine.NativeCityEconomicMetrics{Value: copyValue(m.Value), GrossProduction: copyValue(m.GrossProduction), GrowthRate: copyValue(m.GrowthRate), GrossGold: copyValue(m.GrossGold), Happiness: copyValue(m.Happiness)}
	}
	return out, ctx.Err()
}
