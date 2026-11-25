package engine

import (
	"fmt"
	"math"
	"strconv"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// A source AI opportunity enqueues BuyFront directly, without the human
// prepayment/End flag. This exact producer/front binding is DATA, not permission
// to create a handler, waive CAS, or admit an ordinary caller-selected action.
type NativeSourceAIRushBuy struct {
	Producer       NativeSourceCallbackReference `json:"producer"`
	Serial         uint64                        `json:"serial"`
	EntryID        string                        `json:"entry_id"`
	ProductionID   string                        `json:"production_id"`
	Kind           string                        `json:"kind"`
	ProductionCost int                           `json:"production_cost"`
	QuotedGold     int                           `json:"quoted_gold"`
}

func (p *NativeSourceAIRushBuy) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceAIRushBuy
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeSourceAIRushBuy(next)
	return nil
}

// This city-only reader has exactly one actual own city, so no ambiguous pair
// sort. Army opportunity/refuel/disband branches have their own admission; an
// ordinary unit cannot veto this independent city arithmetic.
// Use the shared corrected production forecast (CTP production-ceil exclusion),
// source retained Gold costs/reserve and the same exact owner overtime price.
func nativeSourceAICityRushCandidate(state State, actor string, r *rules.RuntimeRules) (*City, int, int, error) {
	ids, err := SourceActorCityRoster(state, actor)
	if err != nil {
		return nil, 0, 0, err
	}
	if len(ids) == 0 {
		return nil, 0, 0, nil
	}
	_, err = SourceActorArmyRoster(state, actor)
	if err != nil {
		return nil, 0, 0, err
	}
	_, err = SourceActorUnitRoster(state, actor)
	if err != nil {
		return nil, 0, 0, err
	}
	if len(ids) != 1 {
		return nil, 0, 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	city, _ := cityByID(state, ids[0])
	if city == nil || city.NativeEconomy == nil || city.NativeEconomy.Federal == nil || city.NativeEconomy.TurnState == nil {
		return nil, 0, 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	n := nationForID(&state, nationForPlayer(state, actor))
	if n == nil || n.NativeEconomy == nil || n.NativeEconomy.GoldStats == nil || n.NativeEconomy.Readiness == nil || n.NativeEconomy.Readiness.Material == nil {
		return nil, 0, 0, fmt.Errorf("AI rush requires retained readiness payment: %w", ErrNativeSourceTurnCallbacksUnavailable)
	}
	if err = validateNativeReadinessState(state, *n, r); err != nil {
		return nil, 0, 0, err
	}
	// SpendGoldToRushBuy reads retained Gold levels, not a zero-army or
	// zero-material special case. Production forecast owns the actual paid
	// readiness cost; never subtract it again from these gold statistics.
	if err = validateNativeGoldStats(state, *n, r); err != nil {
		return nil, 0, 0, err
	}
	cursor, err := nativeParticipantCursorFor(state, actor, r)
	if err != nil {
		return nil, 0, 0, err
	}
	program, err := r.NativeController.Program()
	if err != nil {
		return nil, 0, 0, err
	}
	_, strategy, err := program.AdvanceRetainedStrategy(cursor.CurrentStrategy, nil)
	if err != nil {
		return nil, 0, 0, err
	}
	reservePercent := 0.0
	if raw, present := strategy.Scalar("RushBuyReservePercent"); present {
		reservePercent, err = strconv.ParseFloat(raw, 64)
		if err != nil || math.IsNaN(reservePercent) || math.IsInf(reservePercent, 0) || reservePercent < 0 {
			return nil, 0, 0, ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	// One candidate does not consume threat rank or its additive sort bonus.
	stats := n.NativeEconomy.GoldStats
	costs := int64(stats.LostToCleric) + int64(stats.LostToCrime) + int64(stats.MaintenanceThisTurn) + int64(stats.WagesThisTurn) + int64(stats.ScienceThisTurn)
	if costs < 0 || costs > math.MaxInt32 {
		return nil, 0, 0, fmt.Errorf("AI rush reserve statistics invalid: %w", ErrNativeSourceTurnCallbacksUnavailable)
	}
	reserveRaw := float64(costs) * reservePercent
	if math.IsNaN(reserveRaw) || math.IsInf(reserveRaw, 0) || reserveRaw > math.MaxInt32 {
		return nil, 0, 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	reserve := int64(math.Trunc(reserveRaw))
	budget := int64(n.Gold) - reserve
	// CTP-RUSHBUY-002: HowMuchLonger returns INT_MAX for an empty queue,
	// which SpendGoldToRushBuy can overflow by adding its sort bonus. There
	// is no purchasable node. Do not fabricate an estimate or queue a no-op
	// BuyFront; the known empty source list proves no candidate independently.
	if len(city.Queue) == 0 {
		return nil, 0, 0, nil
	}
	inspector, err := NewInspector(state)
	if err != nil {
		return nil, 0, 0, err
	}
	forecast := inspector.Production(city.ID, actor)
	if forecast == nil || forecast.Status == "unavailable" || forecast.Status == "continuous" || forecast.Status == "no-target" {
		return nil, 0, 0, fmt.Errorf("AI rush production estimate unavailable: %w", ErrNativeSourceTurnCallbacksUnavailable)
	}
	if city.PaidRush != nil || city.NativeEconomy.TurnState.BuyFront {
		return nil, 0, 0, nil
	}
	if forecast.Turns != nil && *forecast.Turns <= 1 {
		return nil, 0, 0, nil
	}
	cost, gold, err := nativeSourceRushBuyPrice(&state, actor, city, r)
	if err != nil {
		return nil, 0, 0, err
	}
	if budget < int64(gold) {
		return nil, 0, 0, nil
	}
	if !nativeSourceScriptsExcludeEvent(r, "BuyFront") {
		return nil, 0, 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	return city, cost, gold, nil
}

func (s *nativeSourceResolutionSession) queueNativeSourceAICityRush(ref NativeSourceCallbackReference) error {
	if !s.processing {
		return ErrNativeSourceFrameUnavailable
	}
	if err := ValidateNativeSourceCallbackReference(*s.state, ref, NativeSourceCallbackMatchResources, s.actor); err != nil {
		return err
	}
	city, cost, gold, err := nativeSourceAICityRushCandidate(*s.state, s.actor, s.runtime)
	if err != nil {
		return err
	}
	if city == nil {
		return nil
	}
	if city.NativeEconomy.TurnState.PendingAIRush != nil {
		return ErrNativeSourceFrameUnavailable
	}
	binding := &NativeSourceAIRushBuy{Producer: ref, Serial: s.state.NativeSourceTurn.Events.NextSerial, EntryID: city.Queue[0].EntryID, ProductionID: city.Queue[0].ID, Kind: city.Queue[0].Kind, ProductionCost: cost, QuotedGold: gold}
	id := city.ID
	if err = s.insert(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventBuyFront, Actor: s.actor, SubjectID: id}); err != nil {
		return err
	}
	city, _ = cityByID(*s.state, id)
	city.NativeEconomy = cloneNativeCityEconomy(city.NativeEconomy)
	city.NativeEconomy.TurnState.PendingAIRush = binding
	return nil
}

func validateNativeSourceAIRush(s State, city City, r *rules.RuntimeRules) error {
	p := city.NativeEconomy.TurnState.PendingAIRush
	if p == nil {
		return nil
	}
	ref := p.Producer
	cycles, err := nativeSourceMatchingCycles(r)
	if err != nil {
		return err
	}
	player, known := playerByIDValue(s, city.OwnerID)
	if !known || player.Controller != ControllerAI || p.Serial == 0 || p.ProductionCost <= 0 || p.ProductionCost > math.MaxInt32 || p.QuotedGold < 0 || p.QuotedGold > math.MaxInt32 || ref.Callback != NativeSourceCallbackMatchResources || ref.EventKind != NativeSourceEventProcessMatches || ref.CallbackOrdinal != 1 || ref.MatchCycle != cycles-1 || ref.Actor != city.OwnerID || ref.EventActor != city.OwnerID || ref.SubjectID != "" || ref.FrameStage != NativeSourceStageCallback || ref.EventSerial >= p.Serial || len(city.Queue) == 0 || city.Queue[0].EntryID != p.EntryID || city.Queue[0].ID != p.ProductionID || city.Queue[0].Kind != p.Kind || city.PaidRush != nil || city.NativeEconomy.TurnState.BuyFront || city.NativeEconomy.TurnState.BuyFrontEventSerial != 0 {
		return ErrNativeSourceFrameUnavailable
	}
	cursor, err := nativeParticipantCursorFor(s, city.OwnerID, r)
	if err != nil {
		return err
	}
	if s.NativeSourceTurn == nil || s.NativeSourceTurn.Events == nil || cursor == nil || cursor.SourceRound == nil || ref.Version != rules.NativeSourceEventsVersion || ref.RulesHash != s.Rules.ContentHash || ref.ProgramHash != r.NativeController.CatalogHash || ref.NativeIdentityHash != cursor.NativeIdentityHash || ref.FrameTurn != s.Phase.Turn || ref.PlayerRound != *cursor.SourceRound || ref.PlayerRound < 1 || ref.ParticipantInvocation != cursor.Invocation || ref.EventSerial == 0 || ref.FrameGeneration == 0 || ref.FrameGeneration > s.NativeSourceTurn.Generation || p.Serial >= s.NativeSourceTurn.Events.NextSerial {
		return ErrNativeSourceFrameUnavailable
	}
	frontier := s.NativeSourceTurn.Events
	count := 0
	check := func(event NativeSourceEvent) error {
		if event.Kind == NativeSourceEventBeginTurn && count == 0 {
			return ErrNativeSourceFrameUnavailable
		}
		if event.Kind == NativeSourceEventBuyFront && event.SubjectID == city.ID {
			count++
			if event.Serial != p.Serial || event.Actor != city.OwnerID || event.Turn != ref.FrameTurn || event.PlayerRound != ref.PlayerRound {
				return ErrNativeSourceFrameUnavailable
			}
		}
		return nil
	}
	if frontier.Current != nil {
		if err = check(*frontier.Current); err != nil {
			return err
		}
	}
	for _, event := range frontier.Queue {
		if err = check(event); err != nil {
			return err
		}
	}
	if count != 1 {
		return fmt.Errorf("source AI purchase lacks exactly one bound BuyFront")
	}
	return nil
}
