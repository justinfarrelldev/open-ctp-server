package engine

import (
	"context"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Confined to one target callback before its first write. Goal selection can
// call Err, so remember whether even the first poll was borrowed. The pinned
// rules belong to the complete turn check, not to the session's caller.
type targetCallbackRead struct {
	ref           NativeSourceCallbackReference
	cursor        *NativeParticipantCursor
	pinned        *rules.RuntimeRules
	uninterrupted bool
}

func (read targetCallbackRead) checkSessionScheduler(s *nativeSourceResolutionSession) error {
	if read.pinned != nil && rules.EqualRuntimeRules(read.pinned, s.runtime) {
		return nil
	}
	return validateNativeSourceSchedulerState(*s.state, s.runtime)
}

// Shared source-order guards for CtpAi's Settle/Explore/Misc calls. The numeric
// reference is necessary context, never authority to construct a source session.
func (s *nativeSourceResolutionSession) targetCallback(kind NativeSourceCallbackKind) (targetCallbackRead, error) {
	var zero targetCallbackRead
	uninterrupted := s.ctx == context.Background()
	if err := s.check(); err != nil {
		return zero, err
	}
	ref, pinned, err := currentSourceReferenceAndRules(*s.state, s.actor, kind)
	if err != nil {
		return zero, err
	}
	if (kind == NativeSourceCallbackExploreTargets || kind == NativeSourceCallbackMiscTargets || kind == NativeSourceCallbackBeginSales) && (s.runtime.NativeSourceSchedulerVersion != rules.NativeSourceSchedulerVersion || s.state.NativeSourceTurn.Scheduler == nil) {
		return zero, nil
	}
	if err := validateNativeDiplomaticParticipants(*s.state, s.runtime); err != nil {
		return zero, err
	}
	player, known := playerByIDValue(*s.state, s.actor)
	if !known {
		return zero, ErrNativeSourceFrameUnavailable
	}
	nation := nationForID(s.state, player.NationID)
	if nation == nil || nation.NativeParticipant == nil || nation.NativeParticipant.Phase != NativeParticipantPhaseMap || nation.NativeParticipant.Pending != nil {
		return zero, ErrNativeSourceFrameUnavailable
	}
	row := nativeDiplomaticParticipantFor(s.state, s.actor)
	if row == nil || row.WorldUnion == nil || row.WorldUnion.LastCheck == nil {
		return zero, ErrNativeSourceTurnCallbacksUnavailable
	}
	var distance, tradeDistance uint64
	switch kind {
	case NativeSourceCallbackSettleTargets:
		distance, tradeDistance = 7, 1
	case NativeSourceCallbackExploreTargets:
		distance, tradeDistance = 8, 2
	case NativeSourceCallbackMiscTargets:
		distance, tradeDistance = 9, 3
	case NativeSourceCallbackBeginSales:
		distance, tradeDistance = 10, 4
	default:
		return zero, ErrNativeSourceFrameUnavailable
	}
	if player.Controller == ControllerHuman {
		distance--
	} else if player.Controller != ControllerAI {
		return zero, ErrNativeSourceFrameUnavailable
	}
	prior := row.WorldUnion.LastCheck
	if prior.FrameTurn != ref.FrameTurn || prior.Actor != ref.Actor || prior.EventActor != ref.EventActor || prior.EventSerial != ref.EventSerial || prior.PlayerRound != ref.PlayerRound || prior.ParticipantInvocation != ref.ParticipantInvocation || prior.FrameGeneration > math.MaxUint64-distance || prior.FrameGeneration+distance != ref.FrameGeneration {
		return zero, ErrNativeSourceTurnCallbacksUnavailable
	}
	if player.Controller == ControllerAI {
		if err := validateNativeGovernorTrade(*s.state, nation.NativeParticipant, s.runtime); err != nil {
			return zero, err
		}
		trade := nation.NativeParticipant.GoodsTrade
		if trade == nil || trade.Callback.EventSerial != ref.EventSerial || trade.Callback.FrameTurn != ref.FrameTurn || trade.Callback.PlayerRound != ref.PlayerRound || trade.Callback.ParticipantInvocation != ref.ParticipantInvocation || trade.Callback.FrameGeneration > math.MaxUint64-tradeDistance || trade.Callback.FrameGeneration+tradeDistance != ref.FrameGeneration {
			return zero, ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	return targetCallbackRead{ref: ref, cursor: nation.NativeParticipant, pinned: pinned, uninterrupted: uninterrupted}, nil
}
