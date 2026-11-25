package engine

import (
	"bytes"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Only the actual known-empty pending pool is joined here. The positive start
// pass and ImprovementAddTurn tail insertion cannot be replaced with the
// legacy annual overlay clock. A missing old pool is unknown, not empty.
func nativeSourceEmptyImprovementInputs(state State, actor string, r *rules.RuntimeRules) error {
	if !nativeTerrainWorkEnabled(r) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	n := nationForID(&state, nationForPlayer(state, actor))
	if n == nil || n.NativeEconomy == nil || n.NativeEconomy.TerrainWork == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if err := validateNativeTerrainWork(state, *n); err != nil {
		return err
	}
	if r.CombatModifierAbsence == nil || rules.ValidateCombatModifierAbsence(r.CombatModifierAbsence) != nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	for _, f := range r.CombatModifierAbsence.Files {
		if strings.Contains(strings.ToLower(f.Source), "beginturnimprovements") {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	for _, o := range state.Overlays {
		if o.OwnerID == actor && (o.Remaining > 0 || o.NativeWork != nil && o.NativeWork.Pending) {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	return nil
}

func (s *nativeSourceResolutionSession) runEmptyImprovementsEvent() error {
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing || (s.state.AIObservationTrace != nil && s.state.AIObservationTrace.nuclearExecution != nil) {
		return ErrNativeSourceFrameUnavailable
	}
	before, err := nativeWorldRuntimeSnapshot(*s.state, s.runtime)
	if err != nil {
		return err
	}
	trial, err := s.cloneTrial()
	if err != nil {
		return err
	}
	if err := nativeSourceEmptyImprovementInputs(*trial.state, s.actor, s.runtime); err != nil {
		return err
	}
	ref, err := CurrentNativeSourceCallbackReference(*trial.state, s.actor, NativeSourceCallbackBeginImprovements)
	if err != nil {
		return err
	}
	if err := ValidateNativeSourceCallbackReference(*s.state, ref, NativeSourceCallbackBeginImprovements, s.actor); err != nil {
		return err
	}
	// Player.cpp2176–2201: both real loops over this known empty pool do
	// nothing. No fabricated AddTurn, material payment, installation or year.
	if err := trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err := s.check(); err != nil {
		return err
	}
	after, err := nativeWorldRuntimeSnapshot(*s.state, s.runtime)
	if err != nil {
		return err
	}
	if !bytes.Equal(before, after) {
		return ErrNativeSourceFrameUnavailable
	}
	*s.state = *trial.state
	return nil
}
