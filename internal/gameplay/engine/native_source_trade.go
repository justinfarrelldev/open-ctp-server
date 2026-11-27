package engine

import (
	"errors"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

var ErrNativeFreightUnavailable = errors.New("native freight pool history unavailable")

const nativeGovernorTradeVersion = "ctp2-source-governor-trade-v1"

// NativeGovernorTrade is retained numeric demand, NEVER event/body authority.
// This callback-bound result is never fabricated at construction. The separate
// GovernorNeededFreight scalar has an explicit safe genuine-birth initialization
// for CTP-GOVERNOR-001, without claiming ManageGoodsTradeRoutes executed.
type NativeGovernorTrade struct {
	Version       string                        `json:"version"`
	NeededFreight float64                       `json:"needed_freight"`
	Callback      NativeSourceCallbackReference `json:"callback"`
}

func (p *NativeGovernorTrade) UnmarshalJSON(raw []byte) error {
	type plain NativeGovernorTrade
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeGovernorTrade(next)
	return nil
}
func cloneNativeGovernorTrade(p *NativeGovernorTrade) *NativeGovernorTrade {
	if p == nil {
		return nil
	}
	next := *p
	return &next
}
func validateNativeGovernorTrade(s State, cursor *NativeParticipantCursor, r *rules.RuntimeRules) error {
	p := cursor.GoodsTrade
	if p == nil {
		return nil
	}
	ref := p.Callback
	ordinal, known := nativeSourceCallbackOrdinal(ref.EventKind, ref.Callback)
	if p.Version != nativeGovernorTradeVersion || math.IsNaN(p.NeededFreight) || math.IsInf(p.NeededFreight, 0) || p.NeededFreight < -math.MaxInt32 {
		return fmt.Errorf("invalid source governor freight demand")
	}
	if r == nil || r.NativeController == nil || r.NativeTradeRoutes == nil || r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || ref.Version != rules.NativeSourceEventsVersion || ref.EventKind != NativeSourceEventBeginTurn || ref.Callback != NativeSourceCallbackBeginTrade || !known || ref.CallbackOrdinal != ordinal || ref.Actor != cursor.PlayerID || ref.EventActor != ref.Actor || ref.RulesHash != s.Rules.ContentHash || ref.NativeIdentityHash != cursor.NativeIdentityHash || ref.ProgramHash != r.NativeController.CatalogHash {
		return fmt.Errorf("unbound source governor trade namespace")
	}
	if cursor.SourceRound == nil || ref.PlayerRound < 0 || ref.PlayerRound > *cursor.SourceRound || ref.FrameTurn < cursor.Genesis.Turn || ref.FrameTurn > s.Phase.Turn || ref.ParticipantInvocation == 0 || ref.ParticipantInvocation > cursor.Invocation || ref.FrameStage != NativeSourceStageCallback || ref.MatchCycle != 0 || s.NativeSourceTurn == nil || s.NativeSourceTurn.Events == nil || ref.FrameGeneration == 0 || ref.FrameGeneration > s.NativeSourceTurn.Generation || ref.EventSerial == 0 || ref.EventSerial >= s.NativeSourceTurn.Events.NextSerial {
		return fmt.Errorf("invalid retained governor trade frontier")
	}
	return nil
}

// OwnNativeFreight returns Player.GetTotalFreight/GetUnusedFreight ingredients
// from the actual retained pool, not snapshot defaults or source-city ownership
// after a payer/city capture. Missing old membership remains UNKNOWN.
func OwnNativeFreight(s State, actor string) (total, used int32, err error) {
	r, err := readOnlyRuntimeForState(s)
	if err != nil {
		return 0, 0, err
	}
	if !nativeTradeEnabled(r) || s.NativeTradeRoutes == nil {
		return 0, 0, ErrNativeFreightUnavailable
	}
	if err := validateNativeTradePool(s, r); err != nil {
		return 0, 0, err
	}
	index, known := nativeTraderActor(s.NativeTradeRoutes, actor)
	if !known {
		return 0, 0, ErrNativeFreightUnavailable
	}
	n := nationForID(&s, nationForPlayer(s, actor))
	if n == nil || n.TradeTransportPoints < 0 || int64(n.TradeTransportPoints) > math.MaxInt32 {
		return 0, 0, ErrNativeFreightUnavailable
	}
	// The basic genuine-empty pool knows initial used0. Existing routes require
	// lifecycle payer/used-point accounting, never the old source-city heuristic.
	if s.NativeTradeRoutes.Lifecycle == nil && (len(s.TradeRoutes) != 0 || s.NativeTradeRoutes.Actors[index].UsedTransportPoints != 0) {
		return 0, 0, ErrNativeFreightUnavailable
	}
	return int32(n.TradeTransportPoints), s.NativeTradeRoutes.Actors[index].UsedTransportPoints, nil
}

func (session *nativeSourceResolutionSession) checkGoodsTrade() (bool, error) {
	if err := session.check(); err != nil {
		return false, err
	}
	s := session.state
	ref, _, err := session.callbackDispatchAdmission().inputReference(session, NativeSourceCallbackBeginTrade)
	if err != nil {
		return false, err
	}
	if err := validateNativeDiplomaticParticipants(*s, session.runtime); err != nil {
		return false, err
	}
	player, known := playerByIDValue(*s, session.actor)
	if !known {
		return false, ErrNativeSourceFrameUnavailable
	}
	actorNation := nationForID(s, player.NationID)
	if actorNation == nil || actorNation.NativeParticipant == nil || actorNation.NativeParticipant.Phase != NativeParticipantPhaseMap || actorNation.NativeParticipant.Pending != nil {
		return false, ErrNativeSourceFrameUnavailable
	}
	row := nativeDiplomaticParticipantFor(s, session.actor)
	if row == nil || row.WorldUnion == nil || row.WorldUnion.LastCheck == nil {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	distance := uint64(6)
	if player.Controller == ControllerHuman {
		distance = 5
	} else if player.Controller != ControllerAI {
		return false, ErrNativeSourceFrameUnavailable
	}
	prior := row.WorldUnion.LastCheck
	if prior.FrameTurn != ref.FrameTurn || prior.Actor != ref.Actor || prior.EventActor != ref.EventActor || prior.EventSerial != ref.EventSerial || prior.PlayerRound != ref.PlayerRound || prior.ParticipantInvocation != ref.ParticipantInvocation || prior.FrameGeneration > math.MaxUint64-distance || prior.FrameGeneration+distance != ref.FrameGeneration {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	candidate := *s
	if player.Controller == ControllerAI {
		input, known, err := prepareNativeGoodsTradePolicy(session.ctx, *s, session.actor, session.runtime)
		if err != nil || !known {
			return false, err
		}
		plan, err := retail.PlanGoodsTrade(session.ctx, input)
		if err != nil {
			return false, err
		}
		candidate.Nations = append([]Nation(nil), s.Nations...)
		nation := nationForID(&candidate, player.NationID)
		if nation == nil || nation.NativeParticipant == nil || nation.NativeParticipant.Phase != NativeParticipantPhaseMap {
			return false, ErrNativeSourceFrameUnavailable
		}
		nation.NativeParticipant = cloneNativeParticipantCursor(nation.NativeParticipant)
		nation.NativeParticipant.GoodsTrade = &NativeGovernorTrade{Version: nativeGovernorTradeVersion, NeededFreight: plan.NeededFreight, Callback: ref}
		nation.NativeParticipant.GovernorNeededFreight = copyMapValue(&plan.NeededFreight)
		// The actual owning callback alone binds these numeric choices to REAL
		// GLOBAL TAIL arguments. No cancellation/create/death runs inline here.
		events := make([]NativeSourceEvent, 0, len(plan.Cancel)+len(plan.Send))
		for _, id := range plan.Cancel {
			events = append(events, NativeSourceEvent{Kind: NativeSourceEventKillTradeRoute, Actor: session.actor, TradeRouteID: id, TradeRemovalCause: NativeRouteRemovedSender})
		}
		for _, send := range plan.Send {
			events = append(events, NativeSourceEvent{Kind: NativeSourceEventSendGood, Actor: session.actor, TradeSourceCityID: send.SourceCityID, TradeDestinationCityID: send.DestinationCityID, TradeGoodID: send.GoodID})
		}
		handler := *session
		handler.state = &candidate
		handler.processing = true
		if err := handler.insertBatch(nativeSourceTail, events); err != nil {
			return false, err
		}
	}
	if err := session.callbackDispatchAdmission().ordinal(&candidate, NativeSourceCallbackSettleTargets); err != nil {
		return false, err
	}
	if err := session.pollContext(); err != nil {
		return false, err
	}
	s.Nations = candidate.Nations
	s.NativeSourceTurn = candidate.NativeSourceTurn
	return true, nil
}
