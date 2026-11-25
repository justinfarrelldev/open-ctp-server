package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeSourcePaidRushDoesNotEnterLegacyFundingClock(t *testing.T) {
	runtime := &rules.RuntimeRules{
		NativeSourceEventsVersion:  rules.NativeSourceEventsVersion,
		NativeTurnLifecycleVersion: rules.NativeTurnLifecycleVersion,
		ProductionQueuePolicy: &rules.RuntimeProductionQueuePolicy{
			Version: rules.ProductionQueuePolicyVersion,
		},
	}
	s := State{}
	s.Phase.Turn = 1
	var paid PaidRushPurchase
	if err := json.Unmarshal([]byte(`{"version":"ctp2-source-paid-rush-front-v1","owner_id":"player-a","entry_id":"front","production_id":"warrior","kind":"unit","gold":0,"production_cost":10,"paid_turn":1}`), &paid); err != nil {
		t.Fatal("valid zero-cost source BuyFront must round trip:", err)
	}
	s.Cities = []City{{ID: "city", OwnerID: "player-a", Queue: []ProductionItem{{ID: "warrior", EntryID: "front", Kind: ProductionUnit}}, PaidRush: &paid,
		NativeEconomy: &NativeCityEconomyState{TurnState: &NativeCityTurnState{BuyFront: true}}}}
	if err := validatePaidRushPurchases(s, runtime); err != nil {
		t.Fatal(err)
	}
	legacy := &rules.RuntimeRules{ProductionTimingVersion: rules.OwnerProductionCadenceVersion, ProductionQueuePolicy: runtime.ProductionQueuePolicy}
	if err := validatePaidRushPurchases(s, legacy); err == nil {
		t.Fatal("legacy clock accepted a source paid front")
	}
	paid.FundedProduction = 2
	if err := validatePaidRushPurchases(s, runtime); err == nil {
		t.Fatal("source paid front accepted legacy funded stock")
	}
	paid.FundedProduction = 0
	s.Cities[0].NativeEconomy.TurnState.BuyFront = false
	if err := validatePaidRushPurchases(s, runtime); err == nil {
		t.Fatal("source paid front accepted without pending or queued BuyFront")
	}
}

func TestNativeGovernorRushSkipsUnproducibleFrontBeforeBudget(t *testing.T) {
	s, r := nativeSourceTradeCitiesFixtureForController(t, nil, ControllerAI)
	actor := "source-owner"
	city, _ := cityByID(s, "source")
	city.Queue = []ProductionItem{{ID: "UNIT_WARRIOR", Kind: ProductionUnit, EntryID: "unit-front", Cost: 30}}
	for i := 0; i < maxArmySize; i++ {
		appendNativeHealthUnit(t, &s, fmt.Sprint("parked-", i), actor, city.TileID)
	}
	// A blocked front cannot be accelerated even if the spending ledger is unavailable.
	n := nationForID(&s, nationForPlayer(s, actor))
	n.NativeEconomy.GoldStats = nil
	offers, err := nativeSourceRushOffers(context.Background(), s, actor, r)
	if err != nil || len(offers) != 0 {
		t.Fatalf("crowded front wanted a rush budget: %v %v", offers, err)
	}
	city.Queue[0] = ProductionItem{ID: "IMPROVE_GRANARY", Kind: ProductionBuilding, EntryID: "building-front", Cost: 30}
	if _, err = nativeSourceRushOffers(context.Background(), s, actor, r); err == nil {
		t.Fatal("genuinely rushable front did not require its budget")
	}
}
