package engine

import (
	"fmt"
	"testing"
)

func TestExhaustedRouteWaitUsesOnlyFreshCompleteReachabilityProof(t *testing.T) {
	s := playerGeometryMovementState(t)
	s.Players[0].Controller = ControllerAI
	r, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	order := MovementOrder{PlayerID: "player-a", UnitID: "traveller", UnitIDs: []string{"traveller"}, TileID: "4,4", TargetX: 7, TargetY: 4}
	geometry := prepareMovementRouteGeometry(s, nil)
	prepared, ok := prepareMovementRoute(s, order, r, geometry)
	if !ok {
		t.Fatal("preparation unavailable")
	}
	if _, found := prepared.search(); !found || len(prepared.path) == 0 {
		t.Fatal("actual full-search path proof missing")
	}
	path := append([]string(nil), prepared.path...)
	for _, change := range []string{"ready", "exhausted", "occupied", "unknown", "wrong-end", "intermediate-zoc"} {
		t.Run(change, func(t *testing.T) {
			current := s
			current.Units = append([]Unit(nil), s.Units...)
			proof := append([]string(nil), path...)
			if change != "ready" {
				current.Units[0].Movement = 0
				current.Units[0].FirstMove = nil
			}
			switch change {
			case "occupied":
				current.Units = append(current.Units, Unit{ID: "enemy", OwnerID: "player-b", TileID: proof[0], Domain: DomainLand})
			case "unknown":
				current.Units[0].VisibilityRange = 0
			case "wrong-end":
				proof = proof[:len(proof)-1]
			case "intermediate-zoc":
				first, _ := tileByID(current, proof[0])
				neighbor := fmt.Sprintf("%d,%d", first.X, first.Y-1)
				if containsString(proof, neighbor) {
					t.Fatal("ZOC fixture overlaps proof occupancy")
				}
				current.Units = append(current.Units, Unit{ID: "enemy", OwnerID: "player-b", TileID: neighbor, Domain: DomainLand, ZOC: true})
			}
			now, ok := prepareMovementRoute(current, order, r, geometry)
			if !ok {
				t.Fatal("preparation unavailable")
			}
			if got, want := now.canWaitOnPath(proof), change == "exhausted"; got != want {
				t.Fatal("path became stale/decision authority", got, want, change)
			}
		})
	}
}
