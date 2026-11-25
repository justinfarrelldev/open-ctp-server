package engine

import (
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"math"
)

// A nil Rounds with Known=true is a known inactive forecast, not unknown and
// not an imminent disaster. Pollution.cpp534–579 collapses those cases to0;
// motivationevent.cpp then falsely fears a disaster even with no pollution.
// Keep that original defect out of the source forecast rather than using0 or
// an invented large turn count as a no-disaster sentinel.
type nativePollutionForecast struct {
	Known  bool
	Rounds *int32
}

func nativeSourcePollutionForecast(state State, runtime *rules.RuntimeRules) (nativePollutionForecast, error) {
	var result nativePollutionForecast
	if runtime == nil || runtime.ContentHash != state.Rules.ContentHash {
		return result, ErrNativeSourceFrameUnavailable
	}
	if state.Pollution == nil || state.Pollution.Native == nil {
		return result, nil
	}
	if err := validateNativeWorldEcologyCache(state, runtime); err != nil {
		return result, err
	}
	history := state.Pollution.History
	if len(history) != 5 {
		return result, ErrNativeSourceFrameUnavailable
	}
	for _, value := range history {
		if value < math.MinInt32 || value > math.MaxInt32 {
			return result, fmt.Errorf("source pollution forecast history overflow")
		}
	}
	reduction, err := nativeWorldPollutionReduction(state, runtime)
	if err != nil {
		return result, err
	}
	result.Known = true
	if runtime.PollutionDisabled || reduction > 0 || history[0] <= 0 {
		return result, nil
	}
	delta := history[0] - history[1]
	trigger := runtimePollutionTrigger(state, runtime.PollutionTriggers)
	phase := state.Pollution.Phase
	if phase < 0 || phase >= len(trigger.TriggerLevels) {
		return nativePollutionForecast{}, ErrNativeSourceFrameUnavailable
	}
	until := trigger.TriggerLevels[phase] - history[0]
	// BeginTurn's threshold test does not require a positive trend. A flat or
	// falling history already above the trigger is still an imminent hazard.
	if until >= 0 && delta <= 0 {
		return result, nil
	}
	// The selected integration reports remaining turns; already exceeded
	// thresholds are imminent, not a negative or unsigned-wrapped duration.
	rounds := int64(0)
	if until > 0 {
		rounds = until / delta
	}
	if rounds > math.MaxInt32 {
		return nativePollutionForecast{}, fmt.Errorf("source pollution forecast duration overflow")
	}
	value := int32(rounds)
	result.Rounds = &value
	return result, nil
}
