package engine

import (
	"fmt"
	"sort"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// PaidRushPurchase binds an exact paid front. Owner end funds it; only ordinary
// owner-begin production may create the result.
type PaidRushPurchase struct {
	Version        string `json:"version"`
	OwnerID        string `json:"owner_id"`
	EntryID        string `json:"entry_id"`
	ProductionID   string `json:"production_id"`
	Kind           string `json:"kind"`
	Gold           int    `json:"gold"`
	ProductionCost int    `json:"production_cost"`
	PaidTurn       int    `json:"paid_turn"`
	// On source queues, retain the added shields until this exact front builds.
	FundedProduction int `json:"funded_production,omitempty"`
}

func (p *PaidRushPurchase) UnmarshalJSON(raw []byte) error {
	type plain PaidRushPurchase
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return fmt.Errorf("invalid paid rush purchase: %w", err)
	}
	if !validPaidRushPurchase((*PaidRushPurchase)(&next)) {
		return fmt.Errorf("invalid paid rush purchase")
	}
	*p = PaidRushPurchase(next)
	return nil
}
func validPaidRushPurchase(p *PaidRushPurchase) bool {
	if p == nil || p.OwnerID == "" || p.EntryID == "" || p.ProductionID == "" || (p.Kind != ProductionUnit && p.Kind != ProductionBuilding && p.Kind != ProductionWonder) || p.ProductionCost <= 0 || p.PaidTurn <= 0 {
		return false
	}
	switch p.Version {
	case rules.OwnerProductionCadenceVersion:
		return p.Gold > 0 && p.FundedProduction >= 0 && p.FundedProduction <= p.ProductionCost
	case rules.NativeSourceRushBuyVersion:
		return p.Gold >= 0 && p.FundedProduction == 0
	default:
		return false
	}
}
func ownerProductionCadence(runtime *rules.RuntimeRules) bool {
	return runtime != nil && runtime.ProductionTimingVersion == rules.OwnerProductionCadenceVersion
}

// beginCityProduction preserves the existing governor/build/governor order while
// rebinding the city after completion effects. Callers determine the real clock.
func beginCityProduction(s *State, cityID string, runtime *rules.RuntimeRules, annual *nativeAnnualContext) error {
	city, known := cityByID(*s, cityID)
	if !known {
		return nil
	}
	if err := fillGovernorQueue(s, city, runtime); err != nil {
		return err
	}
	if err := completeProduction(s, city, runtime, annual); err != nil {
		return err
	}
	city, known = cityByID(*s, cityID)
	if !known {
		return nil
	}
	if err := recordProductionTurnBaseline(s, city, runtime); err != nil {
		return err
	}
	return fillGovernorQueue(s, city, runtime)
}

func ownerProductionBoundaryActors(before, after turns.State) (ends, begins []string) {
	switch before.Mode {
	case turns.ModeSequential, turns.ModeLongTurn:
		if after.Turn != before.Turn || after.ActiveIndex != before.ActiveIndex {
			return []string{before.ActivePlayer()}, []string{after.ActivePlayer()}
		}
	case turns.ModeSimultaneous, turns.ModeHybrid:
		// Conflict subturn changes are not another yearly production begin.
		if after.Turn > before.Turn {
			return before.ActiveOrder, after.ActiveOrder
		}
	}
	return nil, nil
}
func endOwnerProduction(s *State, actor string, runtime *rules.RuntimeRules) error {
	if err := validatePaidRushPurchases(*s, runtime); err != nil {
		return err
	}
	for n := range s.Cities {
		city := &s.Cities[n]
		paid := city.PaidRush
		if city.OwnerID != actor || paid == nil || paid.FundedProduction > 0 {
			continue
		}
		if sourceProductionQueuePolicy(runtime) && city.StoredProduction < paid.ProductionCost {
			funded := *paid
			funded.FundedProduction = paid.ProductionCost - city.StoredProduction
			city.PaidRush = &funded
		} else {
			city.PaidRush = nil
		}
		city.StoredProduction = max(city.StoredProduction, paid.ProductionCost)
	}
	return nil
}
func beginOwnerProduction(s *State, actor string, runtime *rules.RuntimeRules) error {
	// Native callbacks need their genuine annual/source context, never this legacy
	// scheduler helper as an invented source-work or factory admission.
	if runtime.NativeEconomy != nil || nativeSourceTurnSelected(runtime) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	ids := []string{}
	for _, city := range s.Cities {
		if city.OwnerID == actor {
			ids = append(ids, city.ID)
		}
	}
	sort.Strings(ids)
	for _, id := range ids {
		city, known := cityByID(*s, id)
		if !known || city.OwnerID != actor {
			continue
		}
		if city.PaidRush != nil && city.PaidRush.FundedProduction == 0 {
			return fmt.Errorf("owner production requires paid purchase owner-end funding")
		}
		if err := beginCityProduction(s, id, runtime, nil); err != nil {
			return err
		}
	}
	return nil
}
func applyOwnerProductionEnds(s *State, before, after turns.State, runtime *rules.RuntimeRules) error {
	if !ownerProductionCadence(runtime) || s.Terminal.Ended {
		return nil
	}
	ends, _ := ownerProductionBoundaryActors(before, after)
	for _, actor := range ends {
		if err := endOwnerProduction(s, actor, runtime); err != nil {
			return err
		}
	}
	return nil
}
func applyOwnerProductionBegins(s *State, before, after turns.State, runtime *rules.RuntimeRules) error {
	if !ownerProductionCadence(runtime) || s.Terminal.Ended {
		return nil
	}
	_, begins := ownerProductionBoundaryActors(before, after)
	for _, actor := range begins {
		player, known := playerByID(s, actor)
		if !known || player.Lifecycle != PlayerActive {
			continue
		}
		if err := beginOwnerProduction(s, actor, runtime); err != nil {
			return err
		}
		resetUnitActionStatesForActor(s, runtime, actor)
		if err := resetLegacyTurnUnits(s, runtime, actor); err != nil {
			return err
		}
		if winner, reason := evaluateVictory(*s, runtime); winner != "" {
			endGame(s, winner, reason)
		}
		advanceMovementOrdersForActor(s, runtime, actor)
	}
	return nil
}

// Forced loss is not a refund, and cannot convert paid work into free stock.
func discardPaidRush(city *City) {
	if city.PaidRush != nil {
		city.StoredProduction -= city.PaidRush.FundedProduction
		city.PaidRush = nil
	}
}

func discardRushIfFrontRemoved(city *City) {
	p := city.PaidRush
	if p != nil && (len(city.Queue) == 0 || city.Queue[0].EntryID != p.EntryID) {
		discardPaidRush(city)
	}
}

func validatePaidRushPurchases(s State, runtime *rules.RuntimeRules) error {
	for _, city := range s.Cities {
		p := city.PaidRush
		if p == nil {
			continue
		}
		if !validPaidRushPurchase(p) || p.OwnerID != city.OwnerID || p.PaidTurn > s.Phase.Turn || len(city.Queue) == 0 || city.Queue[0].EntryID != p.EntryID || city.Queue[0].ID != p.ProductionID || city.Queue[0].Kind != p.Kind {
			return fmt.Errorf("invalid paid rush purchase binding")
		}
		if p.Version == rules.NativeSourceRushBuyVersion {
			if !nativeSourceTurnSelected(runtime) || !sourceProductionQueuePolicy(runtime) || city.NativeEconomy == nil || city.NativeEconomy.TurnState == nil {
				return fmt.Errorf("invalid source paid rush purchase binding")
			}
			history := city.NativeEconomy.TurnState
			pending := history.BuyFront && history.BuyFrontEventSerial == 0
			queued := !history.BuyFront && history.BuyFrontEventSerial != 0 && nativePaidFrontEventBound(s, city)
			if !pending && !queued {
				return fmt.Errorf("source paid rush purchase lacks its BuyFront callback")
			}
			continue
		}
		if !ownerProductionCadence(runtime) {
			return fmt.Errorf("invalid paid rush production clock")
		}
		if p.FundedProduction > 0 && (!sourceProductionQueuePolicy(runtime) || city.StoredProduction < p.ProductionCost) {
			return fmt.Errorf("invalid funded production binding")
		}
		// A selected queue locks the actual price at payment. A later
		// difficulty/strength change must not invalidate an unrelated turn.
		if !sourceProductionQueuePolicy(runtime) {
			cost, err := checkedDifficultyProductionCost(s, city.OwnerID, city.Queue[0], runtime)
			if err != nil || cost != p.ProductionCost {
				return fmt.Errorf("paid rush production price changed")
			}
		}
	}
	return nil
}
