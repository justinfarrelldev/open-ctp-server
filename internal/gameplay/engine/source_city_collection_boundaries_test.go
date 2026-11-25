package engine

import (
	"context"
	"encoding/json"
	"testing"
)

func TestSourceCollectionOrdinaryFoundingClaimsRealSurroundings(t *testing.T) {
	s, _ := sourceCollectionFixture(t)
	s.Cities = nil
	for n := range s.Tiles {
		s.Tiles[n].OwnerID = ""
		s.Tiles[n].InfluenceCityID = ""
	}
	s.Units = []Unit{{ID: "pioneer", OwnerID: "player-a", TileID: "site", Domain: DomainLand, Movement: 100, MaxMovement: 100, Health: 10, MaxHealth: 10, Effects: []Effect{{Kind: EffectSettler}, {Kind: EffectSettleSize, Value: 3}}}}
	raw, _ := json.Marshal(FoundCityPayload{UnitID: "pioneer", CityID: "home", Name: "Source Town"})
	next, _, _, err := Apply(s, Command{SchemaVersion: CommandSchemaV1, ID: "found", ActorPlayerID: "player-a", Type: CommandFoundCity, Payload: raw}, s.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	if len(next.Cities) != 1 || next.Cities[0].Population != 3 || len(next.Cities[0].WorkedTileIDs) != 0 {
		t.Fatal("ordinary birth invented manual worked tiles")
	}
	claimed := 0
	for _, tile := range next.Tiles {
		if tile.InfluenceCityID == "home" {
			claimed++
		}
	}
	if claimed != 9 {
		t.Fatal("ordinary territory did not actually claim source radius", claimed)
	}
	i, err := NewInspector(next)
	if err != nil {
		t.Fatal(err)
	}
	report, err := i.OwnEconomicForecast(context.Background(), OwnEconomicForecastRequest{Version: SharedEconomicForecastVersion, PlayerID: "player-a", CityID: "home", Revision: next.Revision, Turn: next.Phase.Turn, RulesHash: next.Rules.ContentHash})
	if err != nil || report == nil || report.Cities[0].GrossProduction != 75 {
		t.Fatal("actual new city ignored surrounding terrain", report, err)
	}
}

func TestSourceCollectionUsesPhysicalClaimsAndRejectsMissingCenter(t *testing.T) {
	s, r := sourceCollectionFixture(t)
	s.Tiles[0].InfluenceCityID = "other-city"
	got, _, err := collectSourceCityResources(s, s.Cities[0], r)
	if err != nil || got.Production != 68 {
		t.Fatal("physical foreign city overlap ignored / ceil lost", got, err)
	}
	for n := range s.Tiles {
		if s.Tiles[n].ID == "site" {
			s.Tiles[n].InfluenceCityID = ""
		}
	}
	if _, _, err := collectSourceCityResources(s, s.Cities[0], r); err == nil {
		t.Fatal("missing actual center repaired from city census")
	}
}
