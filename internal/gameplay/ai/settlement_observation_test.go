package ai

import (
	"context"
	"strconv"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func settlementProjectionFixture() visibility.Projection {
	p := visibility.Projection{ViewerPlayerID: "own", World: &visibility.WorldProjection{Width: 9, Height: 9}, Rules: &visibility.RulesProjection{Movement: &rules.RuntimeMovement{Configured: true, SettlementScoreVersion: rules.CellSettlementScoreVersion, Terrains: []rules.RuntimeTerrain{{ID: "land", Cost: 100, Domains: []string{"land"}, StartScore: 10, RiverStartScore: 3, CityStartScore: 7}}}, CityTerritory: &rules.RuntimeCityTerritory{Version: rules.CityTerritoryVersion, BorderIntRadius: 1, BorderSquaredRadius: 1, Sizes: []rules.RuntimeCityInfluenceSize{{ID: "size", Population: 20, IntRadius: 0, SquaredRadius: 0}}}}}
	for x := 0; x < 9; x++ {
		for y := 0; y < 9; y++ {
			river := false
			good := ""
			p.Tiles = append(p.Tiles, visibility.TileProjection{ID: strconv.Itoa(x) + "," + strconv.Itoa(y), X: x, Y: y, Terrain: "land", River: &river, GoodID: &good})
		}
	}
	return p
}
func TestSettlementObservationFeedsSourceScoreAndSelection(t *testing.T) {
	// Real viewer DTO -> source score facts -> footprint/exclusion -> selection.
	// No canonical map/economic handle is passed to any controller component.
	p := settlementProjectionFixture()
	p.Cities = []visibility.CityProjection{{ID: "city", OwnerID: "own", TileID: "4,4", Population: 5}}
	observation, err := ObserveSettlement(context.Background(), p, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(observation.Cells) != 81 || len(observation.Cities) != 1 || observation.Cities[0].InfluenceRadius == nil || *observation.Cities[0].InfluenceRadius != 0 {
		t.Fatal("public settlement facts incomplete")
	}
	var cityScore int64
	for _, cell := range observation.Cells {
		if cell.ID == "4,4" && cell.Score != nil {
			cityScore = *cell.Score
		}
	}
	if cityScore != 17 {
		t.Fatalf("city coefficient=%d", cityScore)
	}
	area, err := retail.RestoreEmpireBounds(retail.EmpireBoundsCheckpoint{Version: retail.EmpireBoundsVersion, Grid: observation.Grid, Initialized: true, XStart: 6, XLength: 1, YStart: 4, YLength: 1})
	if err != nil {
		t.Fatal(err)
	}
	candidates, err := retail.EvaluateSettlementCandidates(context.Background(), observation, area, 4)
	if err != nil {
		t.Fatal(err)
	}
	// Radius2 footprint includes city's +7, giving137 then truncating half=68.
	if len(candidates) != 1 || candidates[0].Value == nil || *candidates[0].Value != 68 {
		t.Fatalf("source producer/scoring=%+v", candidates)
	}
	result, err := retail.SelectSettlementTargets(context.Background(), observation.Grid, candidates, retail.SettlementPolicy{})
	if err != nil || len(result.Targets) != 1 || result.Targets[0].Value != 70 {
		t.Fatalf("source producer/selection=%+v %v", result, err)
	}
}
func TestSettlementObservationUnknownFlagsAndLegacyPinsStayUnknown(t *testing.T) {
	p := settlementProjectionFixture()
	p.Tiles[0].River = nil
	observed, err := ObserveSettlement(context.Background(), p, 1)
	if err != nil || observed.Cells[0].Score != nil {
		t.Fatal("unknown river scored")
	}
	p = settlementProjectionFixture()
	p.Tiles[0].GoodID = nil
	observed, err = ObserveSettlement(context.Background(), p, 1)
	if err != nil || observed.Cells[0].Score != nil {
		t.Fatal("unknown good presence scored")
	}
	p = settlementProjectionFixture()
	p.Rules.Movement.SettlementScoreVersion = ""
	observed, err = ObserveSettlement(context.Background(), p, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, cell := range observed.Cells {
		if cell.Score != nil {
			t.Fatal("old pin fabricated complete coefficients")
		}
	}
	p = settlementProjectionFixture()
	p.Cities = []visibility.CityProjection{{ID: "city", OwnerID: "own", TileID: "4,4", Population: 5}}
	p.Rules.CityTerritory = nil
	observed, err = ObserveSettlement(context.Background(), p, 1)
	if err != nil || observed.Cities[0].InfluenceRadius != nil {
		t.Fatal("missing city radii guessed")
	}
}
