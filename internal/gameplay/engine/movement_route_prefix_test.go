package engine

import (
	"fmt"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

func TestMinimumDirectRoutePrefixMatchesFullSearchAndRevalidates(t *testing.T) {
	for _, ai := range []bool{false, true} {
		for _, delta := range [][2]int{{3, 0}, {0, -3}, {3, 3}, {-3, 3}, {1, 0}} {
			t.Run(fmt.Sprint(ai, delta), func(t *testing.T) {
				s := playerGeometryMovementState(t)
				if ai {
					s.Players[0].Controller = ControllerAI
				}
				s.Units[0].Movement = 100
				r, err := runtimeRulesForState(s)
				if err != nil {
					t.Fatal(err)
				}
				order := MovementOrder{PlayerID: "player-a", UnitID: "traveller", UnitIDs: []string{"traveller"}, TileID: "4,4", TargetX: 4 + delta[0], TargetY: 4 + delta[1]}
				geometry := prepareMovementRouteGeometry(s, nil)
				for step := 0; step < max(absInt(delta[0]), absInt(delta[1])); step++ {
					prepared, ok := prepareMovementRoute(s, order, r, geometry)
					if !ok {
						t.Fatal("preparation unavailable")
					}
					direct, usable := prepared.minimumDirectPrefix()
					full, found := prepared.search()
					from, _ := tileByID(s, order.TileID)
					dx, dy := order.TargetX-from.X, order.TargetY-from.Y
					wantUsable := absInt(dx) == absInt(dy) || max(absInt(dx), absInt(dy)) == 1 || !ai && (dx == 0 || dy == 0)
					if usable != wantUsable {
						t.Fatal("unique-path eligibility changed", usable, wantUsable)
					}
					if usable && (!found || direct.ID != full.ID) {
						t.Fatal("prefix differs from full source-compatible search", direct, full)
					}
					if !found {
						t.Fatal("reference route unavailable")
					}
					if err := moveUnit(&s, order.PlayerID, moveUnitPayload{UnitID: order.UnitID, Path: []string{full.ID}}, r); err != nil {
						t.Fatal(err)
					}
					order.TileID = full.ID
					if prepareMovementRouteGeometry(s, geometry) != geometry {
						t.Fatal("unchanged command geometry rebuilt")
					}
				}
			})
		}
	}
}
func TestMinimumDirectPrefixNeverCertifiesChangedOrUnknownRoute(t *testing.T) {
	for _, change := range []string{"unseen", "occupant", "zoc", "cost", "wrap"} {
		t.Run(change, func(t *testing.T) {
			s := playerGeometryMovementState(t)
			r, err := runtimeRulesForState(s)
			if err != nil {
				t.Fatal(err)
			}
			order := MovementOrder{PlayerID: "player-a", UnitID: "traveller", UnitIDs: []string{"traveller"}, TileID: "4,4", TargetX: 7, TargetY: 7}
			geometry := prepareMovementRouteGeometry(s, nil)
			before, ok := prepareMovementRoute(s, order, r, geometry)
			if !ok {
				t.Fatal("preparation unavailable")
			}
			if _, ok := before.minimumDirectPrefix(); !ok {
				t.Fatal("positive prefix not exercised")
			}
			switch change {
			case "unseen":
				s.Units[0].VisibilityRange = 1
			case "occupant":
				s.Units = append(s.Units, Unit{ID: "enemy", OwnerID: "player-b", TileID: "6,6", Domain: DomainLand})
			case "zoc":
				s.Units = append(s.Units, Unit{ID: "enemy", OwnerID: "player-b", TileID: "5,6", Domain: DomainLand, ZOC: true})
			case "cost":
				for n := range s.Tiles {
					if s.Tiles[n].ID == "6,6" {
						s.Tiles[n].Terrain = TerrainForest
					}
				}
			case "wrap":
				s.Topology = &topology.Grid{Shape: topology.Donut, Width: 9, Height: 9}
			}
			after, ok := prepareMovementRoute(s, order, r, geometry)
			if !ok {
				t.Fatal("changed facts unavailable unexpectedly")
			}
			if _, ok := after.minimumDirectPrefix(); ok {
				t.Fatal("stale/minimum/unique route falsely certified", change)
			}
		})
	}
}
