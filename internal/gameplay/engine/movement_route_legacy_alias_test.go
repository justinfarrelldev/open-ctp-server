package engine

import "testing"

func TestMovementRouteLegacyAliasesPreserveFirstIDAndDisableShortcutProofs(t *testing.T) {
	s := playerGeometryMovementState(t)
	s.Tiles = append(s.Tiles, Tile{ID: "6,6", X: 30, Y: 30, Terrain: TerrainForest, Open: true})
	s.Units = append(s.Units, Unit{ID: "enemy", OwnerID: "player-b", TileID: "6,6", Domain: DomainLand, ZOC: true})
	r, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	index := prepareMovementSpatialIndex(s, "player-a", r)
	to, _ := tileByID(s, "5,5")
	got, want := index.inEnemyZOC(s, r, "player-a", to, []string{DomainLand}), inEnemyZOC(s, r, "player-a", to.ID, []string{DomainLand})
	if got != want {
		t.Fatal("duplicate ID switched original FIRST source position", got, want)
	}
	order := MovementOrder{PlayerID: "player-a", UnitID: "traveller", UnitIDs: []string{"traveller"}, TileID: "4,4", TargetX: 7, TargetY: 4}
	prepared, ok := prepareMovementRoute(s, order, r, nil)
	if !ok {
		t.Fatal("preparation unavailable")
	}
	if _, ok := prepared.minimumDirectPrefix(); ok {
		t.Fatal("legacy alias acquired a unique-coordinate proof")
	}
}
func TestMovementSpatialIndexRetainsFirstCityAtLegacySharedTile(t *testing.T) {
	s := playerGeometryMovementState(t)
	s.Cities = []City{{ID: "first", OwnerID: "player-a", TileID: "5,5"}, {ID: "second", OwnerID: "player-b", TileID: "5,5"}}
	s.Units[0].Effects = append(s.Units[0].Effects, Effect{Kind: EffectCantCaptureCity})
	r, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	index := prepareMovementSpatialIndex(s, "player-a", r)
	to, _ := tileByID(s, "5,5")
	movers := []*Unit{&s.Units[0]}
	domains := []string{DomainLand}
	if got, want := index.canEnter(s, r, "player-a", movers, domains, to), canEnterMovementTile(s, r, "player-a", movers, domains, to); got != want {
		t.Fatal("legacy FIRST city was replaced", got, want)
	}
}

func TestMovementRouteLegacyCoordinateAliasesRetainOrdinaryZOC(t *testing.T) {
	s := playerGeometryMovementState(t)
	s.Tiles = append(s.Tiles, Tile{ID: "alias", X: 5, Y: 5, Terrain: TerrainPlains, Open: true})
	s.Units = append(s.Units, Unit{ID: "enemy", OwnerID: "player-b", TileID: "6,6", Domain: DomainLand, ZOC: true})
	r, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	index := prepareMovementSpatialIndex(s, "player-a", r)
	for _, id := range []string{"5,5", "alias"} {
		to, _ := tileByID(s, id)
		if got, want := index.inEnemyZOC(s, r, "player-a", to, []string{DomainLand}), inEnemyZOC(s, r, "player-a", id, []string{DomainLand}); got != want {
			t.Fatal("coordinate alias lost ZOC", id, got, want)
		}
	}
}
