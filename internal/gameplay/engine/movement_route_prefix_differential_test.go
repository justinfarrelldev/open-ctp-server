package engine

import (
	"math/rand"
	"testing"
)

func TestMinimumDirectPrefixDifferentialPinsDomainsCapsAndObstacles(t *testing.T) {
	positives := 0
	for seed := int64(0); seed < 128; seed++ {
		s := playerGeometryMovementState(t)
		r, err := runtimeRulesForState(s)
		if err != nil {
			t.Fatal(err)
		}
		r.Movement.RetailMovementVersion = int(seed % 2)
		if seed%3 == 0 {
			s.Players[0].Controller = ControllerAI
		}
		if seed%4 == 0 {
			s.Units[0].Domain = DomainAir
		}
		if seed%5 == 0 {
			s.Units[0].MaxMovement = 1
		} // cap keeps expensive terrain primary-minimal
		for n := range r.Movement.Terrains {
			r.Movement.Terrains[n].Domains = append(r.Movement.Terrains[n].Domains, DomainAir)
		}
		random := rand.New(rand.NewSource(seed))
		for n := range s.Tiles {
			if random.Intn(5) == 0 {
				s.Tiles[n].Terrain = TerrainForest
			}
		}
		if seed%7 == 0 {
			s.Units = append(s.Units, Unit{ID: "detected", OwnerID: "player-b", TileID: "6,6", Domain: DomainLand, ZOC: seed%14 == 0})
		}
		for _, delta := range [][2]int{{3, 0}, {0, -3}, {3, 3}, {-3, 3}, {1, 0}, {-2, -1}} {
			order := MovementOrder{PlayerID: "player-a", UnitID: "traveller", UnitIDs: []string{"traveller"}, TileID: "4,4", TargetX: 4 + delta[0], TargetY: 4 + delta[1]}
			prepared, ok := prepareMovementRoute(s, order, r, nil)
			if !ok {
				t.Fatal("missing preparation", seed)
			}
			got, usable := prepared.minimumDirectPrefix()
			if !usable {
				continue
			}
			positives++
			want, found := prepared.search()
			if !found || got.ID != want.ID {
				t.Fatal("shortcut changed full A* choice", seed, delta, got, want, found)
			}
		}
	}
	if positives < 100 {
		t.Fatal("insufficient positive shortcut cases", positives)
	}
}
