package engine

import (
	"math"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestProductionForecastExcludesOriginalCeilMaterialsMismatch(t *testing.T) {
	s, r := additiveCityFixture(t, "TERRAIN_MOUNTAIN")
	r.Movement.Terrains[1].Production = 1
	r.Movement.Terrains[1].CityProduction = 0
	raw, hash, err := rules.CanonicalRuntimeDefinitions(*r)
	if err != nil {
		t.Fatal(err)
	}
	s.Rules.Definitions, s.Rules.ContentHash = raw, hash
	percent := 20
	s.Nations[0].PublicWorksPercent = &percent
	s.Cities[0].StoredFood = 50
	s.Cities[0].Queue = []ProductionItem{{ID: "SAMURAI", Kind: ProductionUnit, Cost: 460}}
	// Released HowMuchLonger subtracts ceil(1*.2), yielding zero/infinite wait.
	// Actual ComputeMaterialsPaid truncates (1*.2+.000001), leaving one shield.
	originalProjectedRate := 1 - int(math.Ceil(1*.2))
	actualSourceMaterials := int(math.Trunc(1*.2 + .000001))
	if originalProjectedRate != 0 || actualSourceMaterials != 0 {
		t.Fatal("source counterexample changed")
	}
	i, err := NewInspector(s)
	if err != nil {
		t.Fatal(err)
	}
	head := i.Production("home", "player-a")
	candidates := i.ProductionOptions("home", "player-a", true)
	if head.Rate == nil || *head.Rate != 1 || head.Turns == nil || *head.Turns != 460 || candidates == nil || candidates.CandidateForecasts == nil || candidates.CandidateForecasts.Rate == nil || *candidates.CandidateForecasts.Rate != 1 {
		t.Fatal("original over-rounded materials estimate was copied", head, candidates)
	}
	next, err := RecalculateRound(s)
	if err != nil {
		t.Fatal(err)
	}
	if next.Cities[0].StoredProduction != 1 || next.Nations[0].PublicWorks != s.Nations[0].PublicWorks {
		t.Fatal("forecast does not match actual production/materials writer", next.Cities[0].StoredProduction, next.Nations[0].PublicWorks)
	}
}
