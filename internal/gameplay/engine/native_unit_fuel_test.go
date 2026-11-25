package engine

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
)

func TestNativeUnitFuelSourceDebitRefuelCrashAreSharedActualCallbacks(t *testing.T) {
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		s := nativePhysicalOrderFixture(t)
		for n := range s.Players {
			if s.Players[n].ID == "player-a" {
				s.Players[n].Controller = controller
			}
		}
		if err := InitializeNativePhysicalOrder(&s); err != nil {
			t.Fatal(err)
		}
		tile := s.Tiles[0].ID
		appendPhysicalUnit(t, &s, "plane", "player-a", tile, 0)
		u, _ := ownedUnit(&s, "player-a", "plane")
		u.MaxFuel = 300
		u.Fuel = 100
		u.Movement = 250
		first := true
		u.FirstMove = &first
		u.Effects = []Effect{{Kind: EffectNoFuelThenCrash}}
		// Actual completed source city placement: no invented friendly-only policy
		// inside the fuel callback; normal movement/occupancy owns that permission.
		s.Cities = []City{{ID: "refuel-city", OwnerID: "player-a", TileID: tile, Population: 1}}
		beforeRNG := append([]RNGDomainState{}, s.RNG...)
		crashed, err := deductNativeUnitMoveCost(&s, "plane", 200, 100)
		if err != nil || crashed {
			t.Fatal(err)
		}
		u, _ = ownedUnit(&s, "player-a", "plane")
		// UnitData::DeductMoveCost only clears movement if fuel is STILL empty
		// after CheckForRefuel. The ordinary250-200 debit remains50.
		if u.Fuel != 300 || u.Movement != 50 || u.FirstMove == nil || *u.FirstMove {
			t.Fatal("refuel changed remaining movement debit or raw fuel", u)
		}
		if !reflect.DeepEqual(beforeRNG, s.RNG) {
			t.Fatal("fuel callback consumed RNG")
		}
		s.Cities = nil
		u.Fuel = 100
		u.Movement = 250
		crashed, err = deductNativeUnitMoveCost(&s, "plane", 50, 100)
		if err != nil || !crashed {
			t.Fatal("actual zero fuel did not crash", err)
		}
		if _, exists := unitByID(s, "plane"); exists {
			t.Fatal("controller retained alive zero-fuel privilege")
		}
		ids, e := SourceActorUnitRoster(s, "player-a")
		assertPhysicalIDs(t, ids, e)
	}
}
func TestNativeUnitFuelSourceNoCrashFlagIsUnlimitedRegardlessLegacyMaxFuel(t *testing.T) {
	unit := Unit{Movement: 300, MaxFuel: 500, Fuel: 500}
	after, crashed, err := nativeUnitMoveBudget(unit, 200, 100, false)
	if err != nil {
		t.Fatal(err)
	}
	if crashed || after.Movement != 100 || after.Fuel != 500 {
		t.Fatal("source nonfuel capability borrowed legacy fuel authority", after, crashed)
	}
}

func TestNativeUnitFuelActualNormalMoveSharesNuclearProfileNoControllerExemption(t *testing.T) {
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		s := nativeNuclearState(t)
		s.Players[0].Controller = controller
		s.Units[0].Fuel = 100
		payload, _ := json.Marshal(moveUnitPayload{UnitID: "weapon", Path: []string{"t1"}})
		next, events, _, err := Apply(s, Command{SchemaVersion: CommandSchemaV1, ID: "actual-fuel-move", ActorPlayerID: "player-a", Type: CommandMoveUnit, Payload: payload}, s.Rules, fixtureSources())
		if err != nil {
			t.Fatal(err)
		}
		if _, exists := unitByID(next, "weapon"); exists || len(events) != 1 {
			t.Fatal("ordinary move retained living zero-fuel controller privilege")
		}
	}
}
func TestNativeNuclearAcceptedEscortCrashUsesSameOrdinaryFuelAndRemoval(t *testing.T) {
	s := nativeNuclearState(t)
	s.Cities[0].Effects = []Effect{{ID: "shield", Kind: EffectProtectFromNukes}}
	escort := s.Units[0]
	escort.ID = "escort"
	escort.Fuel = 100
	escort.ArmyID = "flight"
	s.Units[0].ArmyID = "flight"
	s.Units = append(s.Units, escort)
	s.Armies = []Army{{ID: "flight", OwnerID: "player-a", UnitIDs: []string{"weapon", "escort"}}}
	request := nativeNuclearRequest()
	if err := PreflightNativeNuclearAttack(context.Background(), s, "player-a", request); err != nil {
		t.Fatal("public current escort fuel loss is an accepted source attempt, not blanket unsupported", err)
	}
	payload, _ := json.Marshal(request)
	next, events, _, err := Apply(s, Command{SchemaVersion: CommandSchemaV1, ID: "escort-crash-flight", ActorPlayerID: "player-a", Type: CommandNuclearAttack, Payload: payload}, s.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	if len(next.Units) != 0 || len(next.Armies) != 0 || events[0].Type != EventNuclearAttackFailed || next.Cities[0].Population != 10 {
		t.Fatal("actual protected flight failed to consume weapon/crash exact escort")
	}
}

func TestNativeNuclearActualPrefixWeaponCrashIsAcceptedFizzleNotFakeDetonation(t *testing.T) {
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		s := nativeNuclearState(t)
		s.Players[0].Controller = controller
		s.Units[0].Fuel = 100
		payload, _ := json.Marshal(nativeNuclearRequest())
		next, events, _, err := Apply(s, Command{SchemaVersion: CommandSchemaV1, ID: "prefix-weapon-crash", ActorPlayerID: "player-a", Type: CommandNuclearAttack, Payload: payload}, s.Rules, fixtureSources())
		if err != nil {
			t.Fatal(err)
		}
		if _, exists := unitByID(next, "weapon"); exists || events[0].Type != EventNuclearAttackFailed || next.Cities[0].Population != 10 {
			t.Fatal("chosen weapon crash became fake nuclear goal success")
		}
	}
}
func TestNativeUnitFuelActualCityAndOwnedAirfieldRefuelRetainsExactMovementDebit(t *testing.T) {
	for _, kind := range []string{"city", "own-airfield", "foreign-airfield"} {
		s := nativeNuclearState(t)
		s.Units[0].Fuel = 100
		switch kind {
		case "city":
			s.Cities = append(s.Cities, City{ID: "own-refuel", OwnerID: "player-a", TileID: "t1", Population: 1})
		case "own-airfield":
			// A flat legacy Airport flag is not proof of an applicable native effect.
			s = nativeRefuelCurrentEffectFixture(t)
			s.Tiles[1].Terrain = TerrainPlains
		case "foreign-airfield":
			s.Overlays = []TileOverlay{{ID: "airfield", TileID: "t1", Kind: "improvement", OwnerID: "player-b", ImprovementID: "airfield", Airport: true}}
		}
		payload, _ := json.Marshal(moveUnitPayload{UnitID: "weapon", Path: []string{"t1"}})
		next, _, _, err := Apply(s, Command{SchemaVersion: CommandSchemaV1, ID: "physical-refuel-" + kind, ActorPlayerID: "player-a", Type: CommandMoveUnit, Payload: payload}, s.Rules, fixtureSources())
		if err != nil {
			t.Fatal(err)
		}
		unit, exists := unitByID(next, "weapon")
		if kind == "foreign-airfield" {
			if exists {
				t.Fatal("foreign airfield granted unauthorized refuel")
			}
			continue
		}
		if !exists || unit.TileID != "t1" || unit.Fuel != 1000 || unit.Movement != 200 {
			t.Fatal("actual ordinary refuel changed source fuel or300-100 movement debit", kind, unit)
		}
	}
}

func TestNativeUnitFuelActualCargoRefuelAndOrderedCarrierLoss(t *testing.T) {
	s := nativePhysicalOrderFixture(t)
	if err := InitializeNativePhysicalOrder(&s); err != nil {
		t.Fatal(err)
	}
	tile := s.Tiles[0].ID
	appendPhysicalUnit(t, &s, "carrier", "player-a", tile, 3)
	appendPhysicalUnit(t, &s, "z", "player-a", tile, 0)
	appendPhysicalUnit(t, &s, "a", "player-a", tile, 0)
	for _, id := range []string{"z", "a"} {
		u, _ := ownedUnit(&s, "player-a", id)
		before := *u
		u.TransportID = "carrier"
		u.TileID = ""
		u.Fuel = 100
		u.MaxFuel = 300
		u.Movement = 200
		u.Effects = []Effect{{Kind: EffectNoFuelThenCrash}}
		if err := NativePhysicalUnitMutated(&s, before); err != nil {
			t.Fatal(err)
		}
	}
	crashed, err := deductNativeUnitMoveCost(&s, "z", 100, 100)
	if err != nil || crashed {
		t.Fatal("actual source cargo did not refuel", err)
	}
	cargo, _ := ownedUnit(&s, "player-a", "z")
	if cargo.Fuel != 300 || cargo.Movement != 100 {
		t.Fatal("cargo refuel granted wrong fuel/MP")
	}
	order, err := nativePhysicalRemovalOrder(s, "carrier")
	if err != nil || !reflect.DeepEqual(order, []string{"a", "z", "carrier"}) {
		t.Fatal("actual cargo death plan is not source reverse insertion", order, err)
	}
	carrier, _ := ownedUnit(&s, "player-a", "carrier")
	carrier.Fuel = 100
	carrier.MaxFuel = 300
	carrier.Effects = []Effect{{Kind: EffectNoFuelThenCrash}}
	crashed, err = deductNativeUnitMoveCost(&s, "carrier", 100, 100)
	if err != nil || !crashed {
		t.Fatal(err)
	}
	if len(s.Units) != 0 {
		t.Fatal("carrier source crash retained actual cargo")
	}
	ids, e := SourceActorUnitRoster(s, "player-a")
	assertPhysicalIDs(t, ids, e)
}
func TestNativeUnitFuelSourceNewTurnRefuelRestoresOrdinaryMPNotMidstepZero(t *testing.T) {
	s := nativeNuclearState(t)
	s.Units[0].Fuel = 0
	s.Cities = append(s.Cities, City{ID: "own-reset", OwnerID: "player-a", TileID: "t0", Population: 1})
	rt, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	if err := advanceYearEffects(&s, rt); err != nil {
		t.Fatal(err)
	}
	unit, exists := unitByID(s, "weapon")
	if !exists || unit.Fuel != 1000 || unit.Movement <= 0 || unit.FirstMove == nil || !*unit.FirstMove {
		t.Fatal("new-turn refuel retained midstep stop or resource mismatch", unit)
	}
}
