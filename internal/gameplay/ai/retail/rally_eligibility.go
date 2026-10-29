package retail

import (
	"context"
	"fmt"
	"math"
)

type RallyTerrainAgent struct {
	Dead          bool
	Land          *bool
	SameContinent RallyDecision
}

// AssessRallyPermission retains Ok_To_Rally's singleton/water-goal/land-agent
// chronology without a hidden canonical continent query. Same connected observed
// land independently permits either land/water branch; unknown is never false.
func AssessRallyPermission(ctx context.Context, targetLand *bool, agents []RallyTerrainAgent) (result RallyDecision, err error) {
	defer func() {
		if err == nil && ctx != nil {
			if cancelled := ctx.Err(); cancelled != nil {
				result = RallyDecision{}
				err = cancelled
			}
		}
	}()
	if err := scheduleContext(ctx); err != nil {
		return RallyDecision{}, err
	}
	if len(agents) > MaxAnalysisGridCells {
		return RallyDecision{}, fmt.Errorf("rally permission roster exceeds bound")
	}
	for _, agent := range agents {
		if err := ctx.Err(); err != nil {
			return RallyDecision{}, err
		}
		if !agent.SameContinent.Known && agent.SameContinent.Estimated {
			return RallyDecision{}, fmt.Errorf("unknown rally continent cannot certify an estimate")
		}
	}
	if len(agents) == 1 {
		return RallyDecision{Known: true}, nil
	}
	if targetLand != nil && !*targetLand {
		return RallyDecision{Value: true, Known: true}, nil
	}
	unknown, estimated, estimatedFailure := false, false, false
	for _, agent := range agents {
		if err := ctx.Err(); err != nil {
			return RallyDecision{}, err
		}
		if agent.Dead || agent.Land != nil && !*agent.Land {
			continue
		}
		decision := agent.SameContinent
		if agent.Land == nil && (!decision.Known || !decision.Value) {
			unknown = true
			continue
		}
		if !decision.Known {
			unknown = true
			continue
		}
		if !decision.Value {
			if !decision.Estimated {
				if targetLand != nil {
					return RallyDecision{Known: true}, nil
				}
				return RallyDecision{}, nil
			}
			estimatedFailure = true
		} else {
			estimated = estimated || decision.Estimated
		}
	}
	land := RallyDecision{}
	if estimatedFailure {
		land = RallyDecision{Known: true, Estimated: true}
	} else if !unknown {
		land = RallyDecision{Value: true, Known: true, Estimated: estimated}
	}
	if targetLand != nil {
		return land, nil
	}
	if land.Known && land.Value {
		return land, nil
	}
	return RallyDecision{}, nil
}

// AssessRallyCost is Goal_Too_Expensive's strict >12 top-level UNIT gate and
// strict current value > three times needed value. Do not divide or narrow.
func AssessRallyCost(ctx context.Context, units int64, value float64, needed GoalStrengthObservation) (result RallyDecision, err error) {
	defer func() {
		if err == nil && ctx != nil {
			if cancelled := ctx.Err(); cancelled != nil {
				result = RallyDecision{}
				err = cancelled
			}
		}
	}()
	if err := scheduleContext(ctx); err != nil {
		return RallyDecision{}, err
	}
	if units < 0 || units > math.MaxInt32 || !finite(value) || value < 0 {
		return RallyDecision{}, fmt.Errorf("invalid current rally cost/count")
	}
	if units <= 12 {
		return RallyDecision{Known: true}, nil
	}
	if !needed.Known {
		return RallyDecision{}, nil
	}
	triple := needed.Strength.Value * 3
	if !finite(needed.Strength.Value, triple) || needed.Strength.Value < 0 {
		return RallyDecision{}, fmt.Errorf("invalid/overflowing needed rally value")
	}
	return RallyDecision{Value: value > triple, Known: true, Estimated: needed.Estimated}, nil
}
