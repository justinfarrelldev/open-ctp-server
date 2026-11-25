package engine

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestSourceCollectionOrdinaryBirthGoodsOnlyActualCenter(t *testing.T) {
	s, _ := sourceCollectionFixture(t)
	s.Cities = nil
	for n := range s.Tiles {
		s.Tiles[n].OwnerID = ""
		s.Tiles[n].InfluenceCityID = ""
		if s.Tiles[n].ID == "site" {
			s.Tiles[n].GoodID = "center-good"
		} else {
			s.Tiles[n].GoodID = "neighbor-good"
		}
	}
	s.Units = []Unit{{ID: "pioneer", OwnerID: "player-a", TileID: "site", Domain: DomainLand, Movement: 100, MaxMovement: 100, Health: 10, MaxHealth: 10, Effects: []Effect{{Kind: EffectSettler}, {Kind: EffectSettleSize, Value: 3}}}}
	raw, _ := json.Marshal(FoundCityPayload{UnitID: "pioneer", CityID: "home", Name: "Goods Town"})
	next, _, _, err := Apply(s, Command{SchemaVersion: CommandSchemaV1, ID: "found", ActorPlayerID: "player-a", Type: CommandFoundCity, Payload: raw}, s.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(next.Cities[0].Goods, []string{"center-good"}) {
		t.Fatal("ordinary birth borrowed surrounding goods before real collection", next.Cities[0].Goods)
	}
	next, err = RecalculateRound(next)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(next.Cities[0].Goods, []string{"center-good", "neighbor-good"}) {
		t.Fatal("actual first collection failed to publish surrounding goods", next.Cities[0].Goods)
	}
}

func TestSourceCollectionAnnualGoodsUsesWorkerRadiusAndPhysicalInfluence(t *testing.T) {
	s, r := sourceCollectionFixture(t)
	r.CityTerritory.Sizes = append(r.CityTerritory.Sizes, rules.RuntimeCityInfluenceSize{ID: "two", Population: 18, IntRadius: 2, SquaredRadius: 5})
	r.CityTerritory.Collection.MaxWorkers = append(r.CityTerritory.Collection.MaxWorkers, 18)
	raw, hash, err := rules.CanonicalRuntimeDefinitions(*r)
	if err != nil {
		t.Fatal(err)
	}
	s.Rules = RulesPin{Version: r.CompatibilityVersion, Definitions: raw, ContentHash: hash}
	s.Cities[0].Population = 13
	s.Tiles = nil
	for y := -2; y <= 2; y++ {
		for x := -2; x <= 2; x++ {
			id := string(rune('a' + (y+2)*5 + x + 2))
			if x == 0 && y == 0 {
				id = "site"
			}
			tile := Tile{ID: id, X: x, Y: y, Terrain: "TERRAIN_MOUNTAIN", OwnerID: "player-a", InfluenceCityID: "home"}
			if x == 2 && y == 0 {
				tile.GoodID = "outer-good"
			}
			if x == 1 && y == 0 {
				tile.GoodID = "duplicate-good"
			}
			if x == -1 && y == 0 {
				tile.GoodID = "duplicate-good"
			}
			if x == 1 && y == 1 {
				tile.GoodID = "foreign-good"
				tile.OwnerID = "player-b"
				tile.InfluenceCityID = "other"
			}
			if x == 2 && y == 2 {
				tile.ID = "other-center"
				tile.OwnerID = "player-b"
				tile.InfluenceCityID = "other"
			}
			s.Tiles = append(s.Tiles, tile)
		}
	}
	s.Cities = append(s.Cities, City{ID: "other", TileID: "other-center", OwnerID: "player-b", Population: 1, StoredFood: 50})
	next, err := RecalculateRound(s)
	if err != nil {
		t.Fatal(err)
	}
	city, ok := cityByID(next, "home")
	if !ok {
		t.Fatal("actual city disappeared")
	}
	if !reflect.DeepEqual(city.Goods, []string{"duplicate-good", "outer-good"}) {
		t.Fatal("source goods used fixed nine-cell radius, foreign claims or duplicate commodities", city.Goods)
	}
}
