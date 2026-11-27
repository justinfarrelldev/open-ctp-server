package engine

import (
	"context"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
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

type nativeRushOffer struct {
	city       *City
	cost, gold int
}

func nativeSourceRushOffers(ctx context.Context, state State, actor string, r *rules.RuntimeRules) ([]nativeRushOffer, error) {
	ids, err := SourceActorCityRoster(state, actor)
	if err != nil {
		return nil, err
	}
	rushable := make([]string, 0, len(ids))
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		city, ok := cityByID(state, id)
		if !ok || city.NativeEconomy == nil || city.NativeEconomy.TurnState == nil {
			return nil, ErrNativeEconomyUnavailable
		}
		if len(city.Queue) == 0 || city.PaidRush != nil || city.NativeEconomy.TurnState.BuyFront || city.NativeEconomy.TurnState.PendingAIRush != nil || nativeCityBuildSuspended(city) || nativeSourceUnitWaitsForStack(state, *city, r) {
			continue
		}
		kind := city.Queue[0].Kind
		if kind == ProductionUnit || kind == ProductionBuilding || kind == ProductionWonder {
			rushable = append(rushable, id)
		}
	}
	if len(rushable) == 0 {
		return nil, nil
	}
	n := nationForID(&state, nationForPlayer(state, actor))
	if n == nil || n.NativeEconomy == nil || n.NativeEconomy.GoldStats == nil || n.NativeEconomy.Readiness == nil || n.NativeEconomy.Readiness.Material == nil {
		return nil, fmt.Errorf("AI rush requires retained readiness payment: %w", ErrNativeSourceTurnCallbacksUnavailable)
	}
	if err = validateNativeReadinessState(state, *n, r); err != nil {
		return nil, err
	}
	// SpendGoldToRushBuy reads retained Gold levels, not a zero-army or
	// zero-material special case. Production forecast owns the actual paid
	// readiness cost; never subtract it again from these gold statistics.
	if err = validateNativeGoldStats(state, *n, r); err != nil {
		return nil, err
	}
	cursor, err := nativeParticipantCursorFor(state, actor, r)
	if err != nil {
		return nil, err
	}
	program, err := r.NativeController.Program()
	if err != nil {
		return nil, err
	}
	_, strategy, err := program.AdvanceRetainedStrategy(cursor.CurrentStrategy, nil)
	if err != nil {
		return nil, err
	}
	reservePercent := 0.0
	if raw, present := strategy.Scalar("RushBuyReservePercent"); present {
		reservePercent, err = strconv.ParseFloat(raw, 64)
		if err != nil || math.IsNaN(reservePercent) || math.IsInf(reservePercent, 0) || reservePercent < 0 {
			return nil, ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	budget := retail.RushBudget{Savings: int64(n.Gold), ReservePercent: reservePercent}
	stats := n.NativeEconomy.GoldStats
	budget.Expenses = []int64{int64(stats.LostToCleric), int64(stats.LostToCrime), int64(stats.MaintenanceThisTurn), int64(stats.WagesThisTurn), int64(stats.ScienceThisTurn)}
	if raw, ok := strategy.Scalar("RushBuyThreatBonus"); ok {
		budget.ThreatBonus, err = strconv.ParseInt(raw, 10, 32)
		if err != nil {
			return nil, err
		}
	}
	inspector, err := NewInspectorContext(ctx, state)
	if err != nil {
		return nil, err
	}
	quotes := map[string]nativeRushOffer{}
	var candidates []retail.RushCity
	for ordinal, id := range rushable {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		city, _ := cityByID(state, id)
		forecast := inspector.Production(id, actor)
		if forecast == nil || forecast.Status == "unavailable" || forecast.Status == "continuous" || forecast.Status == "no-target" {
			continue
		}
		turns := int64(math.MaxInt32)
		if forecast.Turns != nil {
			turns = int64(*forecast.Turns)
		}
		if turns <= 1 {
			continue
		}
		cost, gold, err := nativeSourceRushBuyPrice(&state, actor, city, r)
		if err != nil {
			return nil, err
		}
		quotes[id] = nativeRushOffer{city, cost, gold}
		candidates = append(candidates, retail.RushCity{ID: id, Ordinal: uint64(ordinal), Turns: turns, Cost: int64(gold)})
	}
	if len(candidates) > 1 && budget.ThreatBonus != 0 {
		ranks, err := prepareNativeGovernorRanks(ctx, state, actor, r, ids)
		if err != nil {
			return nil, err
		}
		for i, c := range candidates {
			candidates[i].ThreatRank = ranks[c.ID].Threat
		}
	}
	chosen, err := retail.PlanRushBuys(budget, candidates)
	if err != nil {
		return nil, err
	}
	if len(chosen) > 0 && !nativeSourceScriptsExcludeEvent(r, "BuyFront") {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	offers := make([]nativeRushOffer, 0, len(chosen))
	for _, id := range chosen {
		offers = append(offers, quotes[id])
	}
	return offers, nil
}

func (s *nativeSourceResolutionSession) queueNativeSourceAICityRush(ref NativeSourceCallbackReference) error {
	if !s.processing {
		return ErrNativeSourceFrameUnavailable
	}
	if err := ValidateNativeSourceCallbackReference(*s.state, ref, NativeSourceCallbackMatchResources, s.actor); err != nil {
		return err
	}
	offers, err := nativeSourceRushOffers(s.ctx, *s.state, s.actor, s.runtime)
	if err != nil {
		return err
	}
	events := make([]NativeSourceEvent, 0, len(offers))
	for i, offer := range offers {
		city := offer.city
		item := city.Queue[0]
		city.NativeEconomy = cloneNativeCityEconomy(city.NativeEconomy)
		city.NativeEconomy.TurnState.PendingAIRush = &NativeSourceAIRushBuy{Producer: ref, Serial: s.state.NativeSourceTurn.Events.NextSerial + uint64(i), EntryID: item.EntryID, ProductionID: item.ID, Kind: item.Kind, ProductionCost: offer.cost, QuotedGold: offer.gold}
		events = append(events, NativeSourceEvent{Kind: NativeSourceEventBuyFront, Actor: s.actor, SubjectID: city.ID})
	}
	return s.insertBatch(nativeSourceTail, events)
}

func validateNativeSourceAIRush(s State, city City, r *rules.RuntimeRules) error {
	read := participantValidationRead{state: &s, runtime: r}
	return read.validateNativeSourceAIRush(city)
}

func (read *participantValidationRead) validateNativeSourceAIRush(city City) error {
	s, r := *read.state, read.runtime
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
	cursor, err := read.cursor(city.OwnerID)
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
