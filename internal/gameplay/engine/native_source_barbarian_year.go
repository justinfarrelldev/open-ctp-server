package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"math"
)

// Barbarians::BeginYear173 returns before FirstTurn, otherwise consumes exactly
// one shared Next(10000) BEFORE choosing any spawn branch. A miss is completely
// independent of visibility/positions/cities; it does not mean the world has no
// valid spawn sites. Hit branches remain unjoined and publish no RNG prefix.
// This is a numeric transition, never source callback/command authority.
func nativeSourceBarbarianYearMiss(round int32, before ctp2rng.State, risk *rules.RuntimeRisk) (ctp2rng.State, error) {
	if round < 0 || risk == nil || risk.FirstTurn < 0 || risk.BarbarianChanceBPS < 0 || risk.BarbarianChanceBPS > 10000 || before.Validate() != nil || before.Calls == math.MaxUint64 {
		return before, ErrNativeSourceTurnCallbacksUnavailable
	}
	if int64(round) < int64(risk.FirstTurn) {
		return before, nil
	}
	after := before
	if after.Next(10000) < risk.BarbarianChanceBPS {
		return before, ErrNativeSourceTurnCallbacksUnavailable
	}
	return after, nil
}
