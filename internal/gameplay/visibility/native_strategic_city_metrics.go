package visibility

import (
	"context"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

// Uses the SAME prepared canonical inspector as the rest of this owner view.
// Neither foreign visible cities nor fog memory receive private economic data.
func projectNativeStrategicCityMetrics(ctx context.Context, inspector *engine.Inspector, actor string) (*engine.NativeStrategicCityMetricsObservation, error) {
	return inspector.OwnNativeStrategicCityMetrics(ctx, actor)
}
