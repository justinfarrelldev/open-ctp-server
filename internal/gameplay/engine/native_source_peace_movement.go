package engine

import (
	"fmt"
	"math"
)

// PlayerEvent104–125: PlayHap raw/peace cache calculation FIRST, then actual
// player assassination timer expiry. The later ResetAllMovement handler owns
// casualty resets (PlayerEvent248), NOT Pollution; no synthetic annual loop here.
func (s *nativeSourceResolutionSession) runPeaceMovementEvent() error {
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing || s.state.NativePhysicalOrderError != nil {
		return ErrNativeSourceFrameUnavailable
	}
	f := s.state.NativeSourceTurn.Events
	e := f.Current
	if e == nil || e.Kind != NativeSourceEventPeaceMovement || e.Actor != s.actor || f.SelectedActor != s.actor || f.Pause != "" {
		return ErrNativeSourceFrameUnavailable
	}
	ref, err := CurrentNativeSourceCallbackReference(*s.state, s.actor, NativeSourceCallbackPeaceMovement)
	if err != nil {
		return err
	}
	n := nationForID(s.state, nationForPlayer(*s.state, s.actor))
	if n == nil || n.NativeEconomy == nil || n.NativeEconomy.PlayerHappiness == nil || s.runtime.NativeEconomy == nil || s.runtime.NativeEconomy.PlayerHappiness == nil {
		return fmt.Errorf("%w: player happiness history unavailable", ErrNativeSourceTurnCallbacksUnavailable)
	}
	if old := n.NativeEconomy.PlayerHappiness.LastTick; old != nil && old.FrameTurn == ref.FrameTurn && old.PlayerRound == ref.PlayerRound {
		return fmt.Errorf("actual player peace event already consumed this source round")
	}
	if s.state.NativeSourceTurn.Generation == math.MaxUint64 || f.Consumed == math.MaxUint64 {
		return fmt.Errorf("source peace completion exhausted")
	}
	// Only this country history and frontier change. Shared inspector kernels are
	// read-only; stage nation ownership instead of copying an unrelated whole map.
	candidate := *s.state
	candidate.Nations = append([]Nation(nil), s.state.Nations...)
	nation := nationForID(&candidate, n.ID)
	nation.NativeEconomy = cloneNativeNationEconomy(nation.NativeEconomy)
	if err := advanceNativePlayerPeaceMovementContext(s.ctx, &candidate, s.runtime, s.actor); err != nil {
		return err
	}
	nation = nationForID(&candidate, n.ID)
	// The same staged shared player-year kernel above owns the single timer
	// tick; record this actual source event, never decrement a second time.
	h := nation.NativeEconomy.PlayerHappiness
	h.LastTick = &ref
	if err := validateNativeNationEconomy(candidate, *nation, s.runtime); err != nil {
		return err
	}
	if err := s.ctx.Err(); err != nil {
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
	*s.state = candidate
	return nil
}
