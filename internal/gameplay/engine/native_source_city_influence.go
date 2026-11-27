package engine

import (
	"bytes"
	"math"
	"reflect"
)

// CtpAi_GrowCityEvent316 -> SettleMap::HandleCityGrowth148 -> MapAnalysis726.
// AI001/020 exclude the hidden global score cache and its wrong reused center:
// settlement scores are rebuilt from current authorized observations by the
// existing source settlement producer. Only historical OWN bounds are retained
// here, at the actual queued callback. No second population/territory mutation
// or synthetic population observation is emitted.
func (s *nativeSourceResolutionSession) runCityInfluenceChangedEvent() error {
	if s == nil || s.state == nil {
		return ErrNativeSourceFrameUnavailable
	}
	baseline, err := nativeWorldRuntimeSnapshot(*s.state, s.runtime)
	if err != nil {
		return err
	}
	if s.state.AIObservationTrace != nil && s.state.AIObservationTrace.nuclearExecution != nil {
		return ErrNativeSourceFrameUnavailable
	}
	var traceBefore State
	copyAIObservationTrace(&traceBefore, *s.state)
	if err := s.check(); err != nil {
		return err
	}
	if s.state.NativePhysicalOrderError != nil {
		return s.state.NativePhysicalOrderError
	}
	if !s.processing {
		return ErrNativeSourceFrameUnavailable
	}
	frontier := s.state.NativeSourceTurn.Events
	current := frontier.Current
	if current == nil || current.Kind != NativeSourceEventCityInfluenceChanged || current.Actor != s.actor || frontier.SelectedActor != s.actor || frontier.Pause != "" {
		return ErrNativeSourceFrameUnavailable
	}
	ref, err := CurrentNativeSourceCallbackReference(*s.state, s.actor, NativeSourceCallbackCityInfluenceChanged)
	if err != nil {
		return err
	}
	if current.PlayerRound != ref.PlayerRound || s.state.NativeSourceTurn.Generation == math.MaxUint64 || frontier.Consumed == math.MaxUint64 {
		return ErrNativeSourceFrameUnavailable
	}
	if !nativeCityEventScriptClosureAvailable(s.runtime, NativeSourceEventCityInfluenceChanged) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	event := *current
	trial, err := s.cloneTileReadTrial()
	if err != nil {
		return err
	}
	if city, exists := cityByID(*trial.state, event.SubjectID); exists {
		if err := validateNativeCityEconomyIdentity(*trial.state, *city, trial.runtime); err != nil {
			return err
		}
		if trial.runtime.NativeEconomy == nil || len(trial.runtime.NativeEconomy.Sizes) == 0 || city.Population < 0 || city.Population > math.MaxInt32 || trial.state.Topology == nil {
			return ErrNativeEconomyUnavailable
		}
		if _, known := tileByID(*trial.state, city.TileID); !known {
			return ErrNativeEconomyUnavailable
		}
		if err := validateNativeSourceEmpireBounds(*trial.state, trial.runtime); err != nil {
			return err
		}
		// A loaded absence or partial historical rectangle is not empty history.
		// Never reconstruct it by enumerating today's cities/foreign private map.
		identity, err := nativeIdentityFor(*trial.state, city.OwnerID, trial.runtime)
		if err != nil {
			return err
		}
		if identity == nil {
			return ErrNativeSourceFrameUnavailable
		}
		bounds := trial.state.NativeSourceTurn.EmpireBounds
		owner, known := playerByIDValue(*trial.state, city.OwnerID)
		if bounds == nil || !known || owner.NativeIndex == nil || *owner.NativeIndex < 0 || *owner.NativeIndex >= len(bounds.Slots) || *owner.NativeIndex != identity.NativeIndex || !bounds.Slots[*owner.NativeIndex].Known {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		recordNativeSourceCityBounds(trial.state, AICityPopulationChanged, *city)
		if trial.state.NativePhysicalOrderError != nil {
			return trial.state.NativePhysicalOrderError
		}
		if !trial.state.NativeSourceTurn.EmpireBounds.Slots[*owner.NativeIndex].Known {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	if err := trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err := s.pollContext(); err != nil {
		return err
	}
	after, err := nativeWorldRuntimeSnapshot(*s.state, s.runtime)
	if err != nil {
		return err
	}
	if s.state.NativePhysicalOrderError != nil {
		return s.state.NativePhysicalOrderError
	}
	if s.state.AIObservationTrace != nil && s.state.AIObservationTrace.nuclearExecution != nil {
		return ErrNativeSourceFrameUnavailable
	}
	var traceAfter State
	copyAIObservationTrace(&traceAfter, *s.state)
	if !bytes.Equal(baseline, after) || s.state.NativeSourcePreflight || !reflect.DeepEqual(traceBefore.AIObservationTrace, traceAfter.AIObservationTrace) {
		return ErrNativeSourceFrameUnavailable
	}
	*s.state = *trial.state
	return nil
}
