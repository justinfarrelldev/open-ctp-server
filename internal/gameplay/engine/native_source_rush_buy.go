package engine

import (
	"context"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Actual AddBuyFront/PayForBuyFront, never legacy immediate stock. PaidRush is
// the single paid-front binding; TurnState.BuyFront is the source pending flag.
func payNativeSourceBuyFront(s *State, actor string, city *City, r *rules.RuntimeRules) error {
	cost, gold, err := nativeSourceRushBuyPrice(s, actor, city, r)
	if err != nil {
		return err
	}
	n := nationForID(s, nationForPlayer(*s, actor))
	if n.Gold < gold {
		return fmt.Errorf("insufficient gold for rush buy")
	}
	item := city.Queue[0]
	n.Gold -= gold
	n.NativeEconomy = cloneNativeNationEconomy(n.NativeEconomy)
	n.NativeEconomy.GoldStats = cloneNativeGoldStats(n.NativeEconomy.GoldStats)
	n.NativeEconomy.GoldStats.LostToRushBuy += int32(gold)
	city.NativeEconomy = cloneNativeCityEconomy(city.NativeEconomy)
	city.NativeEconomy.TurnState.BuyFront = true
	city.PaidRush = &PaidRushPurchase{Version: rules.NativeSourceRushBuyVersion, OwnerID: actor, EntryID: item.EntryID, ProductionID: item.ID, Kind: item.Kind, Gold: gold, ProductionCost: cost, PaidTurn: s.Phase.Turn}
	return nil
}
func nativeSourceRushBuyPrice(s *State, actor string, city *City, r *rules.RuntimeRules) (cost int, gold int, err error) {
	err = nativeSourceRushBuyPriceInto(s, actor, city, r, &cost, &gold)
	return
}

// Shared exact readonly price calculation for execution and owner quotes.
func nativeSourceRushBuyPriceInto(s *State, actor string, city *City, r *rules.RuntimeRules, costOut, goldOut *int) error {
	if city.OwnerID != actor || !sourceProductionQueuePolicy(r) || city.NativeEconomy == nil || city.NativeEconomy.TurnState == nil || len(city.Queue) == 0 {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	p := city.NativeEconomy.TurnState
	if p.BuyFront || p.BuyFrontEventSerial != 0 || city.PaidRush != nil {
		return fmt.Errorf("production purchase is already paid")
	}
	if err := validateNativeCityEconomy(*s, *city, r); err != nil {
		return err
	}
	n := nationForID(s, nationForPlayer(*s, actor))
	if n == nil || n.NativeEconomy == nil || n.NativeEconomy.GoldStats == nil {
		return ErrNativeEconomyUnavailable
	}
	if err := validateNativeGoldStats(*s, *n, r); err != nil {
		return err
	}
	item := city.Queue[0]
	if item.EntryID == "" || (item.Kind != ProductionUnit && item.Kind != ProductionBuilding && item.Kind != ProductionWonder) {
		return fmt.Errorf("native production front cannot be rushed")
	}
	cost, err := checkedDifficultyProductionCost(*s, actor, item, r)
	if err != nil {
		return err
	}
	if cost <= 0 || cost > math.MaxInt32 || city.StoredProduction < 0 || city.StoredProduction > math.MaxInt32 || n.Gold < 0 || n.Gold > math.MaxInt32 {
		return ErrNativeEconomyUnavailable
	}
	g, known := r.Government(n.GovernmentID)
	if !known {
		return ErrNativeEconomyUnavailable
	}
	coefficient := g.UnitRushModifier
	if item.Kind == ProductionBuilding {
		coefficient = g.BuildingRushModifier
	}
	if item.Kind == ProductionWonder {
		coefficient = g.WonderRushModifier
	}
	if coefficient < 0 || math.IsNaN(coefficient) || math.IsInf(coefficient, 0) {
		return ErrNativeEconomyUnavailable
	}
	mask, err := nativeSourceEffectiveBuildingMask(context.Background(), *s, actor, city.ID, r)
	if err != nil {
		return err
	}
	noPenalty := false
	for index, asset := range r.NativeEconomy.Buildings {
		if mask&(uint64(1)<<uint(index)) == 0 {
			continue
		}
		fields, err := asset.Fields()
		if err != nil {
			return err
		}
		seen := false
		for _, f := range fields {
			if f.Key == "NoRushBuyPenalty" {
				if seen || len(f.Values) != 0 || len(f.Fields) != 0 {
					return ErrNativeEconomyUnavailable
				}
				seen, noPenalty = true, true
			}
		}
	}
	remaining := int64(cost) - int64(city.StoredProduction)
	percent := float64(remaining) / float64(cost)
	if noPenalty {
		percent, coefficient = 0, 1
	}
	amount := coefficient * (1 + percent) * float64(max(int64(0), remaining))
	if math.IsNaN(amount) || math.IsInf(amount, 0) || amount < 0 || amount > math.MaxInt32 {
		return ErrNativeEconomyUnavailable
	}
	gold := int(math.Trunc(amount))
	if n.NativeEconomy.GoldStats.LostToRushBuy < 0 || int64(n.NativeEconomy.GoldStats.LostToRushBuy)+int64(gold) > math.MaxInt32 {
		return ErrNativeEconomyUnavailable
	}
	*costOut, *goldOut = cost, gold
	return nil
}
func nativePaidFrontEventBound(s State, city City) bool {
	if city.NativeEconomy == nil || city.NativeEconomy.TurnState == nil {
		return false
	}
	if s.NativeSourceTurn == nil || s.NativeSourceTurn.Events == nil {
		return false
	}
	p := city.NativeEconomy.TurnState
	found, count := false, 0
	beginBeforeBuy := false
	check := func(e NativeSourceEvent) {
		if !found && e.Kind == NativeSourceEventBeginTurn {
			beginBeforeBuy = true
		}
		if e.Kind == NativeSourceEventBuyFront && e.SubjectID == city.ID {
			count++
			found = e.Serial == p.BuyFrontEventSerial && e.Actor == city.OwnerID && p.LastEnd != nil && p.LastEnd.EventSerial < e.Serial && e.Turn == p.LastEnd.FrameTurn && e.PlayerRound == p.LastEnd.PlayerRound
		}
	}
	frontier := s.NativeSourceTurn.Events
	if frontier.Current != nil {
		check(*frontier.Current)
	}
	for _, e := range frontier.Queue {
		check(e)
	}
	return found && count == 1 && !beginBeforeBuy
}
func nativeSourceBuyFrontInputs(s State, event NativeSourceEvent, r *rules.RuntimeRules) error {
	if event.Kind != NativeSourceEventBuyFront || !nativeSourceScriptsExcludeEvent(r, "BuyFront") {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	c, known := cityByID(s, event.SubjectID)
	if !known || c.OwnerID != event.Actor || c.NativeEconomy == nil || c.NativeEconomy.TurnState == nil {
		return ErrNativeSourceFrameUnavailable
	}
	p := c.NativeEconomy.TurnState
	if p.PendingAIRush != nil {
		if s.NativeSourceTurn == nil || s.NativeSourceTurn.Events == nil || s.NativeSourceTurn.Events.SelectedActor != c.OwnerID || p.PendingAIRush.Serial != event.Serial {
			return ErrNativeSourceFrameUnavailable
		}
		if err := validateNativeSourceAIRush(s, *c, r); err != nil {
			return err
		}
		cost, gold, err := nativeSourceRushBuyPrice(&s, event.Actor, c, r)
		if err != nil {
			return err
		}
		n := nationForID(&s, nationForPlayer(s, event.Actor))
		if cost != p.PendingAIRush.ProductionCost || gold != p.PendingAIRush.QuotedGold || n == nil || n.Gold < gold {
			return ErrNativeSourceFrameUnavailable
		}
		return nil
	}
	if c.PaidRush == nil || c.PaidRush.Version != rules.NativeSourceRushBuyVersion {
		return ErrNativeSourceFrameUnavailable
	}
	end := p.LastEnd
	if p.BuyFront || p.BuyFrontEventSerial != event.Serial || end == nil || end.Actor != event.Actor || end.EventKind != NativeSourceEventEndTurn || end.Callback != NativeSourceCallbackPlayerEnd || end.EventSerial >= event.Serial || end.FrameTurn != event.Turn || end.PlayerRound != event.PlayerRound {
		return ErrNativeSourceFrameUnavailable
	}
	n := nationForID(&s, nationForPlayer(s, event.Actor))
	if n == nil || n.NativeEconomy == nil || n.NativeEconomy.TurnFlags == nil || !n.NativeEconomy.TurnFlags.IsTurnOver || n.NativeEconomy.TurnFlags.LastEnd == nil || *n.NativeEconomy.TurnFlags.LastEnd != *end {
		return ErrNativeSourceFrameUnavailable
	}
	if err := validatePaidRushPurchases(s, r); err != nil {
		return err
	}
	return nil
}
func (s *nativeSourceResolutionSession) runBuyFrontEvent() error {
	if !s.processing {
		return ErrNativeSourceFrameUnavailable
	}
	trial, check, err := s.ownedCallbackTrial()
	if err != nil {
		return err
	}
	ref, err := CurrentNativeSourceCallbackReference(*trial.state, trial.actor, NativeSourceCallbackBuyFront)
	if err != nil {
		return err
	}
	if err = ValidateNativeSourceCallbackReference(*trial.state, ref, ref.Callback, trial.actor); err != nil {
		return err
	}
	event := trial.state.NativeSourceTurn.Events.Current
	if event == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if err = nativeSourceBuyFrontInputs(*trial.state, *event, trial.runtime); err != nil {
		return err
	}
	c, _ := cityByID(*trial.state, event.SubjectID)
	if pending := c.NativeEconomy.TurnState.PendingAIRush; pending != nil {
		cost, gold, err := nativeSourceRushBuyPrice(trial.state, trial.actor, c, trial.runtime)
		if err != nil {
			return err
		}
		if cost != pending.ProductionCost || gold != pending.QuotedGold {
			return ErrNativeSourceFrameUnavailable
		}
		if err = payNativeSourceBuyFront(trial.state, trial.actor, c, trial.runtime); err != nil {
			return err
		}
		c.NativeEconomy.TurnState.PendingAIRush = nil
		c.NativeEconomy.TurnState.BuyFront = false
	}
	// The original early funded-front return leaves m_paidForBuyFront set. Clear
	// our exact paid binding even on that branch; it must not fund a later head.
	c.StoredProduction = max(c.StoredProduction, c.PaidRush.ProductionCost)
	c.PaidRush = nil
	c.NativeEconomy = cloneNativeCityEconomy(c.NativeEconomy)
	c.NativeEconomy.TurnState.BuyFrontEventSerial = 0
	if err = trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err = check(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}
