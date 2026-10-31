package engine

import (
	"context"
	"fmt"
	"math"
)

// AdjustNativeEventPollution is actual Player::AdjustEventPollution7146. ONE
// existing canonical player ecology slot is authoritative. Negative source
// amounts stay negative; signed overflow is rejected, not undefined wrapping.
func AdjustNativeEventPollution(ctx context.Context, state *State, actor string, amount int32) error {
	if ctx == nil || state == nil {
		return fmt.Errorf("native event pollution requires context/state")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, known := playerByIDValue(*state, actor); !known {
		return ErrNativeEconomyUnavailable
	}
	runtime, err := runtimeRulesForState(*state)
	if err != nil {
		return err
	}
	if runtime == nil {
		return ErrNativeEconomyUnavailable
	}
	// These decisive actual branches need no irrelevant old numeric history and
	// never fill it: disabled pollution or a genuine known zero changes nothing.
	if runtime.PollutionDisabled || amount == 0 {
		return ctx.Err()
	}
	p, _, err := nativePlayerEcologyForCallback(ctx, state, actor)
	if err != nil {
		return err
	}
	next := p.EventHistory[0] + int64(amount)
	if next < math.MinInt32 || next > math.MaxInt32 {
		return fmt.Errorf("native event pollution exceeds source signed32")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	p.EventHistory[0] = next
	return nil
}

// ApplyNativeUnitLaunchPollution is the corrected scalar Unit::Launch callback,
// NOT ordinary space launch itself. Audited ArmyData::Launch/LaunchUnitEvent do
// not invoke that source helper; no new ordinary orbital charge is introduced.
// AI086 uses configured raw LaunchPollution, never its bool-presence overload.
func ApplyNativeUnitLaunchPollution(ctx context.Context, state *State, id string) error {
	if ctx == nil || state == nil {
		return fmt.Errorf("native unit launch pollution requires context/state")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	unit, known := unitByID(*state, id)
	if !known {
		return ErrNativeEconomyUnavailable
	}
	if _, known := playerByIDValue(*state, unit.OwnerID); !known {
		return ErrNativeEconomyUnavailable
	}
	runtime, err := runtimeRulesForState(*state)
	if err != nil {
		return err
	}
	if runtime == nil {
		return ErrNativeEconomyUnavailable
	}
	if runtime.PollutionDisabled {
		return ctx.Err()
	}
	row, known := runtime.NativeUnitLifecyclePollution.Unit(unit.TypeID)
	if !known {
		return ErrNativeEconomyUnavailable
	}
	return AdjustNativeEventPollution(ctx, state, unit.OwnerID, int32(row.LaunchPollution))
}
