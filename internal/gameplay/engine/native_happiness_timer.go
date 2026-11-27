package engine

import (
	"context"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const NativeHappinessTimerVersion = "ctp2-source-happiness-timer-v1"

// NativeHappinessTimer is actual CITY Happy::m_timedChanges state. Remaining is
// signed source sint32; nonpositive durations contribute at the next real first
// pass ONCE, unlike legacy Effect.Turns==0 permanent semantics.
type NativeHappinessTimer struct {
	Version   string `json:"version"`
	Remaining int32  `json:"remaining"`
}

func (t *NativeHappinessTimer) UnmarshalJSON(raw []byte) error {
	type plain NativeHappinessTimer
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	if next.Version != NativeHappinessTimerVersion {
		return fmt.Errorf("unknown native happiness timer version")
	}
	*t = NativeHappinessTimer(next)
	return nil
}
func cloneEffects(effects []Effect) []Effect {
	if len(effects) == 0 {
		return nil
	}
	out := make([]Effect, len(effects))
	copy(out, effects)
	for n := range out {
		if out[n].NativeTimer != nil {
			timer := *out[n].NativeTimer
			out[n].NativeTimer = &timer
		}
	}
	return out
}
func validateNativeTimerEffect(effect Effect) error {
	if effect.NativeTimer == nil {
		return nil
	}
	if effect.NativeTimer.Version != NativeHappinessTimerVersion || effect.Kind != EffectHappiness || effect.Turns != 0 || effect.Value < math.MinInt32 || effect.Value > math.MaxInt32 {
		return fmt.Errorf("invalid native city happiness timer")
	}
	return nil
}
func validateNativeHappinessTimerScopes(state State, runtime *rules.RuntimeRules) error {
	return validateNativeHappinessTimerScopesContext(context.Background(), state, runtime)
}
func validateNativeHappinessTimerScopesContext(ctx context.Context, state State, runtime *rules.RuntimeRules) error {
	present := false
	for _, city := range state.Cities {
		if err := ctx.Err(); err != nil {
			return err
		}
		for _, effect := range city.Effects {
			if effect.NativeTimer != nil {
				present = true
				if err := validateNativeTimerEffect(effect); err != nil {
					return err
				}
			}
		}
		for _, building := range city.Buildings {
			if err := rejectNonCityTimers(ctx, building.Effects); err != nil {
				return err
			}
		}
		for _, item := range city.Queue {
			if err := rejectNonCityTimers(ctx, item.Effects); err != nil {
				return err
			}
		}
	}
	for _, nation := range state.Nations {
		if err := rejectNonCityTimers(ctx, nation.Effects); err != nil {
			return err
		}
		for _, report := range nation.CityReports {
			if err := rejectNonCityTimers(ctx, report.Effects); err != nil {
				return err
			}
		}
	}
	for _, unit := range state.Units {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := rejectNonCityTimers(ctx, unit.Effects); err != nil {
			return err
		}
	}
	for _, wonder := range state.Wonders {
		if err := rejectNonCityTimers(ctx, wonder.Effects); err != nil {
			return err
		}
	}
	if err := validateFogTimers(ctx, state.Fog); err != nil {
		return err
	}
	if present {
		if runtime == nil {
			var err error
			runtime, err = runtimeRulesForState(state)
			if err != nil {
				return err
			}
		}
		if !nativePipeline(runtime) {
			return fmt.Errorf("native happiness timer requires native economic pipeline")
		}
	}
	return nil
}

// Called only AFTER a real nonprojected first pass has captured the subtotal.
// Remove<=1 without decrementing MinInt32: source's signed underflow is unsafe.
func consumeNativeHappinessTimers(city *City) {
	present := false
	for _, effect := range city.Effects {
		present = present || effect.NativeTimer != nil
	}
	if !present {
		return
	}
	effects := make([]Effect, 0, len(city.Effects))
	for _, effect := range city.Effects {
		if effect.NativeTimer == nil {
			effects = append(effects, effect)
			continue
		}
		if effect.NativeTimer.Remaining <= 1 {
			continue
		}
		timer := *effect.NativeTimer
		timer.Remaining--
		effect.NativeTimer = &timer
		effects = append(effects, effect)
	}
	city.Effects = effects
}

func rejectNonCityTimers(ctx context.Context, effects []Effect) error {
	for _, effect := range effects {
		if err := ctx.Err(); err != nil {
			return err
		}
		if effect.NativeTimer != nil {
			return fmt.Errorf("native happiness timer outside city timed changes")
		}
	}
	return nil
}

func validateFogTimers(ctx context.Context, rows []FogObservation) error {
	for _, fog := range rows {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := rejectNonCityTimers(ctx, fog.CityEffects); err != nil {
			return err
		}
	}
	return nil
}
