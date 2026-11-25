package engine

import (
	"fmt"
	"math"
)

// PlayerEvent128 -> Player::BeginTurnPollution7163 shifts EVENT history only.
// This is not world pollution, city annual collection or casualty-counter reset.
func (s *nativeSourceResolutionSession) runPollutionTurnEvent() error {
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing || s.state.NativePhysicalOrderError != nil {
		return ErrNativeSourceFrameUnavailable
	}
	f := s.state.NativeSourceTurn.Events
	e := f.Current
	if e == nil || e.Kind != NativeSourceEventPollutionTurn || e.Actor != s.actor || f.SelectedActor != s.actor || f.Pause != "" {
		return ErrNativeSourceFrameUnavailable
	}
	if _, err := CurrentNativeSourceCallbackReference(*s.state, s.actor, NativeSourceCallbackPollutionTurn); err != nil {
		return err
	}
	if s.state.NativeSourceTurn.Generation == math.MaxUint64 || f.Consumed == math.MaxUint64 {
		return fmt.Errorf("source pollution completion exhausted")
	}
	n := nationForID(s.state, nationForPlayer(*s.state, s.actor))
	if n == nil || n.NativeEconomy == nil || n.NativeEconomy.Ecology == nil {
		return ErrNativeEconomyUnavailable
	}
	candidate := *s.state
	candidate.Nations = append([]Nation(nil), s.state.Nations...)
	owned := nationForID(&candidate, n.ID)
	owned.NativeEconomy = cloneNativeNationEconomy(owned.NativeEconomy)
	if err := BeginNativeEconomyPlayerEcology(s.ctx, &candidate, s.actor); err != nil {
		return err
	}
	if err := validateNativePlayerEcology(candidate, owned.NativeEconomy.Ecology, s.actor); err != nil {
		return err
	}
	trial := *s
	trial.state = &candidate
	if err := trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err := s.ctx.Err(); err != nil {
		return err
	}
	// Preserve borrowed ordinary ecology root, as the shared scalar callback does.
	*n.NativeEconomy.Ecology = *owned.NativeEconomy.Ecology
	s.state.NativeSourceTurn = candidate.NativeSourceTurn
	return nil
}
