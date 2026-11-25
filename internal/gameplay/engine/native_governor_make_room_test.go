package engine

import (
	"context"
	"fmt"
	"testing"
)

func TestGovernorMakeRoomMovesAffordableWholeArmyOrWaits(t *testing.T) {
	for _, mode := range []string{"open", "exhausted", "capacity", "enemy city", "undetected city", "ordered", "single full army"} {
		t.Run(mode, func(t *testing.T) {
			s := correctedMovementState(t)
			r, err := runtimeRulesForState(s)
			if err != nil {
				t.Fatal(err)
			}
			s.Tiles = s.Tiles[:2]
			s.Cities = []City{{ID: "home", TileID: "t0", OwnerID: "player-a", Population: 4, StoredProduction: 30, Queue: []ProductionItem{{Kind: ProductionUnit, ID: "warrior", Cost: 30}}}}
			var ids []string
			s.Units = nil
			s.Armies = nil
			for i := 0; i < maxArmySize; i++ {
				id := fmt.Sprintf("soldier-%d", i)
				a := "reserve"
				if i < 2 && mode != "single full army" {
					a = "scouts"
				}
				army, ok := armyByID(&s, a)
				if !ok {
					s.Armies = append(s.Armies, Army{ID: a, OwnerID: "player-a", NativeBegin: &NativeArmyBeginFlags{Version: nativeArmyBeginVersion}, NativeOrders: &NativeArmyOrders{Version: nativeArmyOrdersVersion, Empty: true}})
					army = &s.Armies[len(s.Armies)-1]
				}
				army.UnitIDs = append(army.UnitIDs, id)
				u := Unit{ID: id, ArmyID: a, OwnerID: "player-a", Domain: DomainLand, TileID: "t0", Movement: 2, MaxMovement: 2}
				if mode == "exhausted" && (i == 0 || i == 2) {
					u.Movement = 0
				}
				s.Units = append(s.Units, u)
				ids = append(ids, id)
			}
			switch mode {
			case "capacity":
				for i := 1; i < maxArmySize; i++ {
					s.Units = append(s.Units, Unit{ID: fmt.Sprint("resident", i), OwnerID: "player-a", TileID: "t1"})
				}
			case "enemy city":
				s.Cities = append(s.Cities, City{ID: "foreign", OwnerID: "player-b", TileID: "t1"})
			case "undetected city":
				s.Cities = append(s.Cities, City{ID: "foreign", OwnerID: "player-b", TileID: "t1", NativeEconomy: &NativeCityEconomyState{}})
				a := s.Armies[0]
				p, _ := prepareGovernorRoomRoute(s, MovementOrder{UnitID: a.UnitIDs[0], PlayerID: "player-a", UnitIDs: a.UnitIDs}, r)
				to, found, err := governorRoomDestination(context.Background(), p, s.Tiles[0])
				if err != nil || !found || to.ID != "t1" {
					t.Fatal("governor inspected an undetected city", to.ID, err)
				}
			case "ordered":
				for _, a := range s.Armies {
					s.MovementOrders = append(s.MovementOrders, MovementOrder{PlayerID: "player-a", ArmyID: a.ID, UnitIDs: a.UnitIDs})
				}
			}
			if err := governorMoveCrowdedArmy(context.Background(), &s, s.Cities[0], ids, r); err != nil {
				t.Fatal(err)
			}
			for i, id := range ids {
				u, _ := unitByID(s, id)
				moved := mode == "open" && i < 2 || mode == "single full army"
				if (u.TileID == "t1") != moved || moved && u.Movement != 1 {
					t.Fatalf("%s tile=%s budget=%d", id, u.TileID, u.Movement)
				}
			}
			if s.Cities[0].StoredProduction != 30 || len(s.Cities[0].Queue) != 1 {
				t.Fatal("room-making consumed production")
			}
		})
	}
}

func TestGovernorFieldArmyWithoutOrdersCannotBlockCityGarrisons(t *testing.T) {
	s := nativeArmyRosterFixture(t)
	appendPhysicalUnit(t, &s, "field-army", "player-a", "t0", 0)
	s.Cities = []City{{ID: "home", OwnerID: "player-a", TileID: "t1"}}
	s.Armies[0].NativeOrders = nil
	session := nativeSourceResolutionSession{state: &s, actor: "player-a", runtime: mustNativeRuntime(t, s), ctx: context.Background()}
	if err := applyNativeSourceCurrentGarrisons(&session); err != nil {
		t.Fatalf("field army was required to supply city garrison orders: %v", err)
	}
}

func TestGovernorCityCapacityCountsOnlyPresentMapUnits(t *testing.T) {
	s := correctedMovementState(t)
	r, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	city := City{TileID: "t0", Queue: []ProductionItem{{ID: r.Units[0].ID, Kind: ProductionUnit}}}
	s.Units = nil
	for i := 0; i < maxArmySize-1; i++ {
		s.Units = append(s.Units, Unit{TileID: "t0"})
	}
	s.Units = append(s.Units, Unit{TileID: "t0", InSpace: true}, Unit{TileID: "t0", TransportID: "carrier"})
	if nativeSourceUnitWaitsForStack(s, city, r) {
		t.Fatal("off-map unit prevented production")
	}
	s.Units = append(s.Units, Unit{TileID: "t0"})
	if !nativeSourceUnitWaitsForStack(s, city, r) {
		t.Fatal("full map cell admitted unit production")
	}
}

func TestGovernorMakesPhysicalSpaceForFundedFront(t *testing.T) {
	s := nativeArmyRosterFixture(t)
	r := mustNativeRuntime(t, s)
	city := City{ID: "home", OwnerID: "player-a", TileID: "t0", Population: 1, StoredProduction: 30, Queue: []ProductionItem{{ID: r.Units[0].ID, Kind: ProductionUnit, Cost: 30}}}
	s.Cities = []City{city}
	for i := 0; i < maxArmySize; i++ {
		appendPhysicalUnit(t, &s, fmt.Sprintf("guard-%d", i), city.OwnerID, city.TileID, 0)
	}
	for i := range s.Armies {
		s.Armies[i].NativeBegin = &NativeArmyBeginFlags{Version: nativeArmyBeginVersion}
		s.Armies[i].NativeOrders = &NativeArmyOrders{Version: nativeArmyOrdersVersion, Empty: true}
	}
	session := nativeSourceResolutionSession{ctx: context.Background(), state: &s, actor: city.OwnerID, runtime: r}
	if !nativeSourceUnitWaitsForStack(s, city, r) {
		t.Fatal("funded front not held")
	}
	if err := session.makeRoomForGovernorProduction([]string{city.ID}); err != nil {
		t.Fatal(err)
	}
	if nativeSourceUnitWaitsForStack(s, city, r) {
		t.Fatal("funded front still blocked")
	}
	units, err := SourceCellUnitRoster(s, "t1")
	if err != nil || len(units) != 1 || units[0] != "guard-0" {
		t.Fatalf("destination roster=%v err=%v", units, err)
	}
}
