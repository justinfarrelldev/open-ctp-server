package engine

import (
	"bytes"
	"context"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestSourceCollectionSurroundingRiverAndCompletedImprovementForecastEqualsAccrual(t *testing.T) {
	s, r := sourceCollectionFixture(t)
	r.Movement.Terrains[1].RiverProduction = 2
	s.Tiles[0].River = true
	s.Overlays = []TileOverlay{{ID: "completed-mine", OwnerID: "player-a", TileID: s.Tiles[0].ID, Kind: "improvement", ImprovementID: "MINE", YieldProduction: 4}, {ID: "unfinished-mine", OwnerID: "player-a", TileID: s.Tiles[0].ID, Kind: "improvement", ImprovementID: "FUTURE_MINE", Remaining: 2, YieldProduction: 999}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(*r)
	if err != nil {
		t.Fatal(err)
	}
	s.Rules.Definitions, s.Rules.ContentHash = raw, hash
	// 15 center + ceil((8*15+2river+4completed)*3/6) = 78.
	// The unfinished improvement remains unfinished during this actual year.
	before, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	i, err := NewInspector(s)
	if err != nil {
		t.Fatal(err)
	}
	p := i.Production("home", "player-a")
	report, err := i.OwnEconomicForecast(context.Background(), OwnEconomicForecastRequest{Version: SharedEconomicForecastVersion, PlayerID: "player-a", CityID: "home", Revision: s.Revision, Turn: s.Phase.Turn, RulesHash: s.Rules.ContentHash})
	if err != nil || p.Rate == nil || *p.Rate != 78 || report == nil || report.Cities[0].NetProduction != 78 {
		t.Fatal("surrounding river/completed improvement aggregate or ceil differs", p, report, err)
	}
	after, _ := CanonicalStateJSON(s)
	if !bytes.Equal(before, after) {
		t.Fatal("modifier forecast changed resource/overlay state")
	}
	next, err := RecalculateRound(s)
	if err != nil {
		t.Fatal(err)
	}
	if next.Cities[0].StoredProduction != 78 || next.Cities[0].Yields.Production != 78 {
		t.Fatal("actual modifier collection differs from estimate", next.Cities[0].StoredProduction, next.Cities[0].Yields.Production)
	}
}
func TestSourceCollectionGoodsNotScaledByZeroPartialTerrainUtilization(t *testing.T) {
	s, r := sourceCollectionFixture(t)
	s.Cities[0].Specialists = map[string]int{"POP_ENTERTAINER": 3}
	s.Tiles[0].GoodID = "neighbor-good"
	s.Tiles[1].GoodID = "neighbor-good"
	value, goods, err := collectSourceCityResources(s, s.Cities[0], r)
	if err != nil || value.Production != 15 || !reflect.DeepEqual(goods, []string{"neighbor-good"}) {
		t.Fatal("source iterator goods were scaled by partial workers or duplicated", value, goods, err)
	}
}
