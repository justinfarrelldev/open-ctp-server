package engine

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestGovernorCityCountersRetainHistoryAndExpireEffects(t *testing.T) {
	p := newNativeCityTurnState("home")
	p.FranchiseTurns = 0
	c := City{ID: "home", NativeEconomy: &NativeCityEconomyState{TurnState: p, Infection: &NativeCityInfection{BioTurns: 2, NanoTurns: -1}}, Effects: []Effect{{ID: "franchise:other", Kind: EffectFranchise}, {Kind: EffectInjunction, Turns: 1}}}
	applyTemporaryFullHappiness(&State{Cities: []City{c}}, "", "wonder", 2)
	if c.NativeEconomy.TurnState != p {
		t.Fatal("wonder discarded city history")
	}
	advanceNativeSourceCityConditions(&c, 3)
	if c.NativeEconomy.Infection.BioTurns != 1 || c.NativeEconomy.Infection.NanoTurns != -1 || p.FranchiseTurns != -1 || len(c.Effects) != 0 {
		t.Fatal(c)
	}
}

func TestGovernorSupportRetiresTransportAndCargoCosts(t *testing.T) {
	s := nativeKillState(t)
	s.Units = append(s.Units, Unit{ID: "carrier", TypeID: "UNIT_WARRIOR", OwnerID: "player-a", TileID: s.Tiles[0].ID, Domain: DomainLand, CargoCapacity: 2, CargoDomains: []string{DomainLand}, Health: 10, MaxHealth: 10})
	if err := NativePhysicalUnitAppended(&s, "carrier"); err != nil {
		t.Fatal(err)
	}
	appendNativeMaterialCargo(t, &s, "passenger", "carrier")
	if err := killNativeReadinessOverBudget(context.Background(), &s, "player-a", 0); err != nil {
		t.Fatal(err)
	}
	if len(s.Units) != 0 || s.Nations[0].NativeEconomy.Readiness.Material.Cost != 0 {
		t.Fatal("retired cargo still billed")
	}
}
func TestGovernorWonderRetiresNukeThroughPhysicalDeath(t *testing.T) {
	s := nativeKillState(t)
	appendNativeHealthUnit(t, &s, "nuke", "player-a", s.Tiles[0].ID)
	s.Units[0].Effects = []Effect{{Kind: EffectNuclearAttack}}
	r, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	if err := applyWonderCompletionEffects(&s, Wonder{OwnerID: "player-a", Effects: []Effect{{Kind: EffectEliminateNukes}}}, r); err != nil {
		t.Fatal(err)
	}
	if s.NativePhysicalOrderError != nil || len(s.Units) != 0 || s.Nations[0].NativeEconomy.Readiness.Material.Cost != 0 {
		t.Fatal(s.NativePhysicalOrderError)
	}
}

func TestNativeParkWonderReclaimsOwnPollutionNotForeignCities(t *testing.T) {
	s := State{Tiles: []Tile{{ID: "home", OwnerID: "a", Pollution: 4}, {ID: "foreign", OwnerID: "b", Pollution: 8}}, Cities: []City{{ID: "other", OwnerID: "b", TileID: "foreign"}}}
	if err := applyWonderCompletionEffects(&s, Wonder{ID: "park", OwnerID: "a", Effects: []Effect{{Kind: EffectPollutersToParks, Value: 1}}}, &rules.RuntimeRules{NativeSourceEventsVersion: rules.NativeSourceEventsVersion}); err != nil {
		t.Fatal(err)
	}
	if len(s.Cities) != 1 || parkForTile(s, "home") == nil || s.Tiles[1].Pollution != 8 {
		t.Fatal("used foreign census or failed to reclaim home tile")
	}
}

func TestReadinessWonderRepricesExistingSupportAndTeardown(t *testing.T) {
	s := nativeKillState(t)
	appendNativeHealthUnit(t, &s, "unit", "player-a", s.Tiles[0].ID)
	r, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	w := Wonder{ID: "discount", OwnerID: "player-a", Effects: []Effect{{Kind: EffectReduceReadinessCost, Value: 50}}}
	s.Wonders = []Wonder{w}
	if err := applyWonderCompletionEffects(&s, w, r); err != nil {
		t.Fatal(err)
	}
	if s.Nations[0].NativeEconomy.Readiness.Material.Cost != 2.25 {
		t.Fatal("new discount not applied to living unit")
	}
	if err := destroyWonderAt(&s, 0, r); err != nil {
		t.Fatal(err)
	}
	if s.Nations[0].NativeEconomy.Readiness.Material.Cost != 4.5 {
		t.Fatal("discount persisted after destruction")
	}
}

func TestCityBeginKeepsInjoinedProductionAndSlaveAssignment(t *testing.T) {
	s, r := nativeSourceTradeCitiesFixture(t, func(r *rules.RuntimeRules) { r.NativeEconomy.Constants.RiotLevel = 1000 })
	c, _ := cityByID(s, "source")
	c.Population = 3
	c.Specialists = map[string]int{"POP_SLAVE": 1}
	c.NativeEconomy.Infection.BioTurns = 2
	c.NativeEconomy.Infection.NanoTurns = 1
	c.NativeEconomy.TurnState.FranchiseTurns = 0
	c.NativeEconomy.TurnState.UprisingPending = true
	c.Effects = append(c.Effects, Effect{ID: "franchise:destination-owner", Kind: EffectFranchise}, Effect{ID: "injunction", Kind: EffectInjunction})
	c.StoredProduction = 6
	c.Queue = []ProductionItem{{ID: "infra", EntryID: "source:infra", Kind: ProductionInfrastructure, Cost: 1}}
	before := s.RetailRNG.Calls
	session := enterNativeSourceCityTradeBegin(t, &s, r)
	if s.RetailRNG.Calls <= before {
		t.Fatal("no ordinary below-threshold riot roll")
	}
	if err := session.runCityBeginEvent(callbackNeedsAdmission); err != nil {
		t.Fatal(err)
	}
	c, _ = cityByID(s, "source")
	if !c.Rioting || c.NativeEconomy.TurnState.UprisingPending || c.StoredProduction != 6 || !nativeCityBuildSuspended(c) || c.Specialists["POP_SLAVE"] != 1 {
		t.Fatal("injoined city added production or reassigned slaves")
	}
}
