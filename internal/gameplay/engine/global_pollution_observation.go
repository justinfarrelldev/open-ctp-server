package engine

import (
	"context"
	"math"
)

const GlobalPollutionObservationVersion = "ctp2-public-global-pollution-v1"

// One public aggregate, never a foreign player/city/terrain breakdown. Identity
// is scoped to the surrounding game snapshot; no value may be moved to another
// revision/rules context. Nil numeric fields are UNKNOWN/DISABLED, not zero.
type GlobalPollutionObservation struct {
	Version     string `json:"version"`
	Revision    int64  `json:"revision"`
	Turn        int    `json:"turn"`
	RulesHash   string `json:"rules_hash"`
	Status      string `json:"status"`
	Level       *int64 `json:"level,omitempty"`
	NextTrigger *int64 `json:"next_trigger,omitempty"`
}

// GlobalPollution evaluates the released read-only getter using actual retained
// source history and player pollution, not LastPollutionLevel (a prior callback)
// or an aggregate of hidden tiles. Unselected legacy histories stay unavailable.
func (i *Inspector) GlobalPollution(ctx context.Context) (result *GlobalPollutionObservation, err error) {
	if ctx == nil {
		return nil, ErrNativeEconomyUnavailable
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if i == nil {
		return nil, ErrNativeEconomyUnavailable
	}
	defer func() {
		if cancelled := ctx.Err(); cancelled != nil {
			result = nil
			err = cancelled
		}
	}()
	state, runtime := i.state, i.runtime
	result = &GlobalPollutionObservation{Version: GlobalPollutionObservationVersion, Revision: state.Revision, Turn: state.Phase.Turn, RulesHash: state.Rules.ContentHash, Status: "unavailable"}
	if runtime == nil {
		return result, nil
	}
	if runtime.PollutionDisabled {
		result.Status = "disabled"
		return result, nil
	}
	if !nativeWorldEcologyEnabled(runtime) || state.Pollution == nil || state.Pollution.Native == nil {
		return result, nil
	}
	if err := validateNativeWorldEcologyCache(state, runtime); err != nil {
		return result, nil
	}
	players, err := nativeRetainedPlayerPollution(ctx, state)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return result, nil
	}
	reduction, err := nativeWorldPollutionReduction(state, runtime)
	if err != nil {
		return result, nil
	}
	level := state.Pollution.History[0] + players - reduction
	if level < math.MinInt32 || level > math.MaxInt32 {
		return result, nil
	}
	trigger := runtimePollutionTrigger(state, runtime.PollutionTriggers)
	phase := state.Pollution.Phase
	if phase < 0 || phase >= len(trigger.TriggerLevels) {
		return result, nil
	}
	next := trigger.TriggerLevels[phase]
	if next < 0 || next > math.MaxInt32 {
		return result, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	result.Status = "available"
	result.Level = &level
	result.NextTrigger = &next
	return result, nil
}
