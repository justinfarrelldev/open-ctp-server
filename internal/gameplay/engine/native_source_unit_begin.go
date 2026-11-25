package engine

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Closed UnitData::BeginTurn branch. Available gossip, physical installation
// fort/refuel and legacy SLIC bodies remain unjoined, never silently skipped.
func nativeSourceUnitBeginInputs(state State, event NativeSourceEvent, runtime *rules.RuntimeRules) error {
	if runtime == nil || runtime.NativeUnitResetVersion != rules.NativeUnitResetVersion || state.NativeSourceTurn == nil || state.NativeSourceTurn.Events == nil || state.NativeSourceTurn.Events.LegacyTriggerLinkVersion != NativeLegacySlicLinkVersion || !nativeSourcePlayerScriptsExclude(runtime, "BeginTurnUnit") {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if event.Kind != NativeSourceEventBeginUnit {
		return ErrNativeSourceFrameUnavailable
	}
	unit, known := unitByID(state, event.SubjectID)
	if !known || unit.OwnerID != event.Actor {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	d, known := runtime.Unit(unit.TypeID)
	if !known || d.NativeBegin == nil || d.NativeBegin.HearGossip || unit.NativeMovement == nil || unit.NativeMovement.ResetFlags == nil || unit.NativeMovement.ResetFlags.Begin == nil || unit.ActionState == nil || unit.ActionState.UsedSpecial == nil || unit.ActionState.Fought == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if err := validateUnitActionState(unit.ActionState); err != nil {
		return err
	}
	if err := rules.ValidateNativeUnitBegin(d.NativeBegin, d.ID); err != nil {
		return err
	}
	if !validNativeUnitMovement(unit.NativeMovement) {
		return ErrNativeUnitMovementUnavailable
	}
	tile, err := sourceUnitPosition(state, *unit)
	if err != nil {
		return err
	}
	for _, overlay := range state.Overlays {
		if overlay.TileID == tile.ID && overlay.Kind == "improvement" && overlay.Remaining <= 0 && !sourceRefueledAirfieldBegin(state, *unit, overlay, runtime) {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	return nil
}

// ResetMovement precedes BeginUnit: a full tank and a non-fort airport
// leave neither installation branch of UnitData::BeginTurn with work to do.
func sourceRefueledAirfieldBegin(s State, u Unit, o TileOverlay, r *rules.RuntimeRules) bool {
	if u.InSpace || u.TransportID != "" || u.TileID != o.TileID || o.OwnerID != u.OwnerID || u.MaxFuel <= 0 || u.Fuel != u.MaxFuel || !hasEffect(u.Effects, EffectNoFuelThenCrash) {
		return false
	}
	effect, applicable, err := currentNativeImprovementEffect(r, o.ImprovementID, EffectiveTerrain(s, o.TileID))
	return err == nil && applicable && effect.DefenseBonus == 0 && containsString(effect.Flags, "Airport")
}

// Private shared mutator, not callback admission, annual simulation or a flag
// repair at query/load time. Existing action/space fields are the sole writers.
func beginNativeSourceUnit(ctx context.Context, state *State, event NativeSourceEvent, runtime *rules.RuntimeRules) error {
	if ctx == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := nativeSourceUnitBeginInputs(*state, event, runtime); err != nil {
		return err
	}
	u, _ := unitByID(*state, event.SubjectID)
	u.NativeMovement = cloneNativeUnitMovement(u.NativeMovement)
	u.ActionState = cloneUnitActionState(u.ActionState)
	u.UsedActiveDefense = false
	*u.ActionState.UsedSpecial = false
	*u.ActionState.Fought = false
	u.NativeMovement.ResetFlags.PerformedSpaceTransition = false
	u.NativeMovement.ResetFlags.Begin.UsedSpecialJustNow = false
	u.NativeMovement.ResetFlags.Begin.TurnOver = false
	return nil
}
func (s *nativeSourceResolutionSession) runUnitBeginEvent() error {
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing || (s.state.AIObservationTrace != nil && s.state.AIObservationTrace.nuclearExecution != nil) {
		return ErrNativeSourceFrameUnavailable
	}
	p := s.state.NativeSourceTurn.Events
	if p.Current == nil || p.Current.Kind != NativeSourceEventBeginUnit || p.Current.Actor != s.actor {
		return ErrNativeSourceFrameUnavailable
	}
	ref, err := CurrentNativeSourceCallbackReference(*s.state, s.actor, NativeSourceCallbackBeginUnit)
	if err != nil {
		return err
	}
	if err := ValidateNativeSourceCallbackReference(*s.state, ref, ref.Callback, s.actor); err != nil {
		return err
	}
	trial, err := s.cloneTrial()
	if err != nil {
		return err
	}
	if err := beginNativeSourceUnit(s.ctx, trial.state, *trial.state.NativeSourceTurn.Events.Current, s.runtime); err != nil {
		return err
	}
	if err := trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err := s.check(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}
