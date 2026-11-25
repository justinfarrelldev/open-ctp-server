package engine

import (
	"errors"
	"math"
)

func nativeSourceRoadPrioritiesDue(round int32) bool { return round >= 0 && round%5 == 0 }

// CtpAi::BeginTurn1476 calls ComputeRoadPriorities only every fifth SOURCE
// round. ComputeRoadPriorities appends to Governor's transient s_tiQueue,
// not a persisted road grid. With at most one own city, its neighbor loop has
// no nonself candidate and cannot append a road goal, independently of threat,
// continent or UseGovernor values. Positive intercity paths remain unavailable.
func (session *nativeSourceResolutionSession) checkRoadPriorities() (bool, error) {
	if err := session.check(); err != nil {
		return false, err
	}
	s := session.state
	ref, err := CurrentNativeSourceCallbackReference(*s, session.actor, NativeSourceCallbackBeginRoads)
	if err != nil {
		return false, err
	}
	if err := validateNativeDiplomaticParticipants(*s); err != nil {
		return false, err
	}
	row := nativeDiplomaticParticipantFor(s, session.actor)
	if row == nil || row.WorldUnion == nil || row.WorldUnion.LastCheck == nil {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	prior := row.WorldUnion.LastCheck
	if prior.FrameTurn != ref.FrameTurn || prior.Actor != ref.Actor || prior.EventActor != ref.EventActor || prior.EventSerial != ref.EventSerial || prior.PlayerRound != ref.PlayerRound || prior.ParticipantInvocation != ref.ParticipantInvocation || prior.FrameGeneration == math.MaxUint64 || prior.FrameGeneration+1 != ref.FrameGeneration {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	if nativeSourceRoadPrioritiesDue(ref.PlayerRound) {
		cities, err := SourceActorCityRoster(*s, session.actor)
		if errors.Is(err, ErrNativeEconomyUnavailable) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		// The actual source array, not a reconstructed census, proves either
		// no loop or only the self-neighbor branch. No unknown rank is filled.
		if len(cities) > 1 {
			return false, nil
		}
	}
	candidate := *s
	if err := enterNativeSourceCallback(&candidate, NativeSourceCallbackBeginGaia); err != nil {
		return false, err
	}
	if err := session.ctx.Err(); err != nil {
		return false, err
	}
	s.NativeSourceTurn = candidate.NativeSourceTurn
	return true, nil
}
