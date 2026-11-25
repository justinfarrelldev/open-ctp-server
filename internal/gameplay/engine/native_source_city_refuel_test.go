package engine

import (
	"context"
	"errors"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeSourceCityRefuelFixture(t *testing.T) (State, *rules.RuntimeRules) {
	t.Helper()
	s := nativeSourceRefuelSightFixture(t)
	s.Cities = []City{{ID: "home-base", OwnerID: "player-a", TileID: "t1", Population: 1}}
	s.Overlays = nil
	runtime, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	return s, runtime
}

func TestNativeSourceCityRefuelUsesOwnedAdjacentCityAndOrdinaryMove(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*State)
	}{
		{name: "one owned city"},
		{name: "foreign city", change: func(s *State) { s.Cities[0].OwnerID = "player-b" }},
		{name: "city is origin", change: func(s *State) { s.Cities[0].TileID = "t0" }},
		{name: "city is distant", change: func(s *State) { s.Cities[0].TileID = "t2" }},
		{name: "destination has a hut", change: func(s *State) { s.Tiles[1].Ruin = &Ruin{} }},
		{name: "multiple cities", change: func(s *State) { s.Cities = append(s.Cities, City{ID: "other-base", OwnerID: "player-a", TileID: "t2"}) }},
		{name: "competing airfield", change: func(s *State) {
			s.Overlays = []TileOverlay{{ID: "airfield", TileID: "t2", Kind: "improvement", OwnerID: "player-a", ImprovementID: "AIRFIELD"}}
		}},
		{name: "friendly occupant", change: func(s *State) { s.Units = append(s.Units, Unit{OwnerID: "player-a", TileID: "t1"}) }},
		{name: "first move would overrun", change: func(s *State) {
			if err := SetNativeUnitMovement(&s.Units[0], 99); err != nil {
				panic(err)
			}
			first := true
			s.Units[0].FirstMove = &first
		}},
		{name: "fuel would not refill on arrival", change: func(s *State) { s.Units[0].Fuel++ }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, runtime := nativeSourceCityRefuelFixture(t)
			if tc.change != nil {
				tc.change(&s)
			}
			unit := s.Units[0]
			offer, err := nativeSourceObservedRefuelArrival(s, unit.OwnerID, unit, runtime)
			if err != nil || (offer != nil) != (tc.change == nil) {
				t.Fatalf("offer=%+v err=%v", offer, err)
			}
			if offer == nil {
				return
			}
			if offer.CityID != s.Cities[0].ID || offer.to != s.Cities[0].TileID || offer.UnitID != unit.ID {
				t.Fatalf("wrong city arrival: %+v", offer)
			}
			if err := offer.requireLockedArrival(s, unit.OwnerID, runtime); err != nil {
				t.Fatal(err)
			}
			if err := moveUnitContext(context.Background(), &s, unit.OwnerID, moveUnitPayload{UnitID: offer.UnitID, Path: []string{offer.to}}, runtime); err != nil {
				t.Fatal(err)
			}
			arrived := s.Units[0]
			if err := offer.verifyArrival(arrived); err != nil || arrived.TileID != "t1" || arrived.Fuel != 1000 || arrived.NativeMovement.Current != 200 {
				t.Fatalf("ordinary move did not debit movement and refuel at the city: %+v %v", arrived, err)
			}
		})
	}
}

func TestNativeSourceCityRefuelLockedArrivalRejectsHiddenBlockerAndReboundCity(t *testing.T) {
	s, runtime := nativeSourceCityRefuelFixture(t)
	unit := s.Units[0]
	offer, err := nativeSourceObservedRefuelArrival(s, unit.OwnerID, unit, runtime)
	if err != nil || offer == nil {
		t.Fatalf("initial offer=%+v err=%v", offer, err)
	}
	s.Units = append(s.Units, Unit{ID: "hidden", OwnerID: "player-b", TileID: "t1", NativeVision: &NativeUnitVision{Version: nativeUnitVisionVersion}})
	observed, err := nativeSourceObservedRefuelArrival(s, unit.OwnerID, unit, runtime)
	if err != nil || observed == nil || *observed != *offer {
		t.Fatalf("hidden blockage changed observed offer=%+v err=%v", observed, err)
	}
	if err := offer.requireLockedArrival(s, unit.OwnerID, runtime); !errors.Is(err, ErrNativeSourceFrameUnavailable) {
		t.Fatalf("locked city arrival admitted a hidden blocker: %v", err)
	}
	s.Units = s.Units[:1]
	s.Cities[0].ID = "replacement-base"
	if err := offer.requireLockedArrival(s, unit.OwnerID, runtime); !errors.Is(err, ErrNativeSourceFrameUnavailable) {
		t.Fatalf("locked city arrival rebound the facility on the same tile: %v", err)
	}
}
