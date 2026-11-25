package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"math"
)

// Shared source-order guards for CtpAi's Settle/Explore/Misc calls. The numeric
// reference is necessary context, never authority to construct a source session.
func (s *nativeSourceResolutionSession) targetCallback(kind NativeSourceCallbackKind) (NativeSourceCallbackReference, *NativeParticipantCursor, error) {
	var zero NativeSourceCallbackReference
	if err := s.check(); err != nil {
		return zero, nil, err
	}
	ref, err := CurrentNativeSourceCallbackReference(*s.state, s.actor, kind)
	if err != nil {
		return zero, nil, err
	}
	if (kind == NativeSourceCallbackExploreTargets || kind == NativeSourceCallbackMiscTargets || kind == NativeSourceCallbackBeginSales) && (s.runtime.NativeSourceSchedulerVersion != rules.NativeSourceSchedulerVersion || s.state.NativeSourceTurn.Scheduler == nil) {
		return ref, nil, nil
	}
	if err := validateNativeDiplomaticParticipants(*s.state, s.runtime); err != nil {
		return zero, nil, err
	}
	player, known := playerByIDValue(*s.state, s.actor)
	if !known {
		return zero, nil, ErrNativeSourceFrameUnavailable
	}
	nation := nationForID(s.state, player.NationID)
	if nation == nil || nation.NativeParticipant == nil || nation.NativeParticipant.Phase != NativeParticipantPhaseMap || nation.NativeParticipant.Pending != nil {
		return zero, nil, ErrNativeSourceFrameUnavailable
	}
	row := nativeDiplomaticParticipantFor(s.state, s.actor)
	if row == nil || row.WorldUnion == nil || row.WorldUnion.LastCheck == nil {
		return zero, nil, ErrNativeSourceTurnCallbacksUnavailable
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
		return zero, nil, ErrNativeSourceFrameUnavailable
	}
	if player.Controller == ControllerHuman {
		distance--
	} else if player.Controller != ControllerAI {
		return zero, nil, ErrNativeSourceFrameUnavailable
	}
	prior := row.WorldUnion.LastCheck
	if prior.FrameTurn != ref.FrameTurn || prior.Actor != ref.Actor || prior.EventActor != ref.EventActor || prior.EventSerial != ref.EventSerial || prior.PlayerRound != ref.PlayerRound || prior.ParticipantInvocation != ref.ParticipantInvocation || prior.FrameGeneration > math.MaxUint64-distance || prior.FrameGeneration+distance != ref.FrameGeneration {
		return zero, nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	if player.Controller == ControllerAI {
		if err := validateNativeGovernorTrade(*s.state, nation.NativeParticipant, s.runtime); err != nil {
			return zero, nil, err
		}
		trade := nation.NativeParticipant.GoodsTrade
		if trade == nil || trade.Callback.EventSerial != ref.EventSerial || trade.Callback.FrameTurn != ref.FrameTurn || trade.Callback.PlayerRound != ref.PlayerRound || trade.Callback.ParticipantInvocation != ref.ParticipantInvocation || trade.Callback.FrameGeneration > math.MaxUint64-tradeDistance || trade.Callback.FrameGeneration+tradeDistance != ref.FrameGeneration {
			return zero, nil, ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	return ref, nation.NativeParticipant, nil
}
