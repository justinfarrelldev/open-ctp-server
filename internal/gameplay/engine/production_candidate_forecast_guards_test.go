package engine

import (
	"math"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestProductionCandidateForecastsKeepKnownZeroUnknownAndPermissionsDistinct(t *testing.T) {
	for _, kind := range []string{"normal", "PW100", "injunction", "zero", "unknown"} {
		t.Run(kind, func(t *testing.T) {
			s, r := additiveCityFixture(t, "TERRAIN_MOUNTAIN")
			switch kind {
			case "PW100":
				v := 100
				s.Nations[0].PublicWorksPercent = &v
			case "injunction":
				s.Cities[0].Effects = []Effect{{ID: "order", Kind: EffectInjunction}}
			case "zero":
				for n := range r.Movement.Terrains {
					r.Movement.Terrains[n].Production = 0
					r.Movement.Terrains[n].CityProduction = 0
				}
			case "unknown":
				r.NativeEconomy = &rules.RuntimeNativeEconomy{Version: rules.NativeEconomyVersionV2}
			}
			// Explicit unit-level unknown native context; no invented economy provenance.
			i := &Inspector{state: s, runtime: r}
			if q := i.ProductionOptions("home", "player-b", true); q != nil {
				t.Fatal("foreign candidates exposed", q)
			}
			if q := i.ProductionOptions("home", "player-a", false); q == nil || q.Status != "unavailable" || q.CandidateForecasts != nil || len(q.Items) != 0 {
				t.Fatal("unauthorized candidate observation", q)
			}
			q := i.ProductionOptions("home", "player-a", true)
			if q == nil || q.Status != "complete" || q.CandidateForecasts == nil {
				t.Fatal("legal choices unavailable", q)
			}
			f := q.CandidateForecasts
			expected := "stalled"
			if kind == "normal" {
				expected = "available"
			}
			if kind == "unknown" {
				expected = "unavailable"
			}
			if f.Status != expected {
				t.Fatal("rate status differs", kind, f)
			}
			if kind == "unknown" {
				if f.Rate != nil {
					t.Fatal("unknown source rate became zero")
				}
			} else if f.Rate == nil {
				t.Fatal("known rate omitted")
			}
			for _, e := range f.Estimates {
				if e.AdjustedCost == nil {
					t.Fatal("known cost disappeared", e)
				}
				if expected == "available" {
					if e.Status != "estimated" || e.Turns == nil {
						t.Fatal("known duration missing", e)
					}
				} else if e.Turns != nil || e.Status != expected {
					t.Fatal("zero/unknown turns laundered", kind, e)
				}
			}
		})
	}
}

func TestProductionCandidateForecastsIgnoreHeadStockAndOwnReturnedPointers(t *testing.T) {
	s, _ := additiveCityFixture(t, "TERRAIN_MOUNTAIN")
	s.Cities[0].StoredProduction = 1000
	s.Cities[0].Queue = []ProductionItem{{ID: "SAMURAI", Kind: ProductionUnit, Cost: 460}}
	i, err := NewInspector(s)
	if err != nil {
		t.Fatal(err)
	}
	first := i.ProductionOptions("home", "player-a", true)
	second := i.ProductionOptions("home", "player-a", true)
	replacement := i.ProductionReplacementOptions("home", "player-a", true)
	if !reflect.DeepEqual(first.CandidateForecasts, second.CandidateForecasts) || !reflect.DeepEqual(first.CandidateForecasts, replacement.CandidateForecasts) {
		t.Fatal("append/replacement fullcost observation drifted")
	}
	*first.CandidateForecasts.Rate = 999
	*first.CandidateForecasts.Estimates[0].AdjustedCost = 1
	*first.CandidateForecasts.Estimates[0].Turns = 1
	again := i.ProductionOptions("home", "player-a", true)
	if !reflect.DeepEqual(again.CandidateForecasts, second.CandidateForecasts) {
		t.Fatal("borrowed result changed later observations")
	}
	if head := i.Production("home", "player-a"); head == nil || head.Status != "completed" {
		t.Fatal("head forecast should still use stored production", head)
	}
}

func TestProductionCandidateForecastRebindsFreshRateRevisionAndKeepsPriorSnapshot(t *testing.T) {
	s, _ := additiveCityFixture(t, "TERRAIN_MOUNTAIN")
	i, err := NewInspector(s)
	if err != nil {
		t.Fatal(err)
	}
	before := i.ProductionOptions("home", "player-a", true)
	next := s
	next.Revision++
	next.Phase.Turn++
	next.Nations = append([]Nation(nil), s.Nations...)
	half := 50
	next.Nations[0].PublicWorksPercent = &half
	fresh, err := NewInspector(next)
	if err != nil {
		t.Fatal(err)
	}
	after := fresh.ProductionOptions("home", "player-a", true)
	if before.Revision != s.Revision || after.Revision != next.Revision || before.ContentHash != after.ContentHash || before.CandidateForecasts.Turn != s.Phase.Turn || after.CandidateForecasts.Turn != next.Phase.Turn || *before.CandidateForecasts.Rate != 30 || *after.CandidateForecasts.Rate != 15 {
		t.Fatal("current observation reused/restamped stale rate", before, after)
	}
	if before.CandidateForecasts.Estimates[2].ItemID != "SAMURAI" || *before.CandidateForecasts.Estimates[2].Turns != 16 || *after.CandidateForecasts.Estimates[2].Turns != 31 {
		t.Fatal("fresh effective rate did not affect full-cost candidate")
	}
}

func TestPureProductionReplacementQueryDoesNotActivateEconomicObservation(t *testing.T) {
	s, _ := additiveCityFixture(t, "TERRAIN_MOUNTAIN")
	q, err := InspectProductionReplacement(s, "home", "player-a", true)
	if err != nil || q == nil || q.Status != "complete" || len(q.Items) != 3 {
		t.Fatal("pure eligibility query failed", q, err)
	}
	if q.CandidateForecasts != nil {
		t.Fatal("private eligibility-only replacement query activated unrelated economy", q.CandidateForecasts)
	}
}

func TestProductionCandidateForecastsUseSafeDifficultyPrices(t *testing.T) {
	s, r := additiveCityFixture(t, "TERRAIN_MOUNTAIN")
	s.Players[0].Controller = ControllerAI
	s.Cities[0].Yields.Production = 30
	difficulty := &rules.DifficultyEffects{MaxBehind: .5, MinBehind: .75, MinAhead: 1.25, MaxAhead: 2,
		Production: []rules.DifficultyAIBand{{MinBehind: 2, MaxBehind: 2, MinAhead: 2, MaxAhead: 2}}}
	r.StartingAdvances = &rules.RuntimeStartingAdvances{DifficultyID: "fixture", Difficulties: []rules.StartingAdvanceDifficulty{{ID: "fixture", Effects: difficulty}}}
	i := &Inspector{state: s, runtime: r}
	items := []ProductionItem{{ID: "SAMURAI", Kind: ProductionUnit, Cost: 460}, {ID: "huge", Kind: ProductionUnit, Cost: math.MaxInt}, {ID: "CAPITALIZATION", Kind: ProductionCapitalization}, {ID: "PYRAMIDS", Kind: ProductionWonder, Cost: 2160}}
	f := i.productionCandidateForecasts(s.Cities[0], "player-a", items)
	if e := f.Estimates[0]; e.AdjustedCost == nil || *e.AdjustedCost != difficultyProductionCost(s, "player-a", items[0], r) || *e.AdjustedCost != 920 || e.Turns == nil || *e.Turns != 31 {
		t.Fatal("candidate ignored actual difficulty price", e)
	}
	if e := f.Estimates[1]; e.Status != "unavailable" || e.AdjustedCost != nil || e.Turns != nil {
		t.Fatal("overflow became cheap/completed", e)
	}
	if e := f.Estimates[2]; e.Status != "continuous" || e.AdjustedCost != nil || e.Turns != nil {
		t.Fatal("continuous candidate invented finite completion", e)
	}

	difficulty.Production[0].MaxBehind = 3
	baseCost := difficultyProductionCost(s, "player-a", items[0], r)
	before := (&Inspector{state: s, runtime: r}).productionCandidateForecasts(s.Cities[0], "player-a", items)
	s.Cities = append(s.Cities, City{ID: "foreign", OwnerID: "player-b", Yields: Yield{Production: 90}})
	if cost := difficultyProductionCost(s, "player-a", items[0], r); cost == baseCost {
		t.Fatal("fixture failed to vary the real relative price")
	}
	fresh := &Inspector{state: s, runtime: r}
	after := fresh.productionCandidateForecasts(s.Cities[0], "player-a", items)
	if e := after.Estimates[0]; !reflect.DeepEqual(before, after) || e.Status != "unavailable" || e.AdjustedCost != nil || e.Turns != nil {
		t.Fatal("candidate price exposed private foreign strength", e)
	}
	if e := after.Estimates[3]; e.AdjustedCost == nil || *e.AdjustedCost != 2160 || e.Turns == nil || *e.Turns != 72 {
		t.Fatal("a fixed wonder price was withheld with relative unit prices", e)
	}
}

func TestProductionCandidateRateWithholdsUnrepresentableAllocation(t *testing.T) {
	s, r := additiveCityFixture(t, "TERRAIN_MOUNTAIN")
	percent := 20
	s.Nations[0].PublicWorksPercent = &percent
	i := &Inspector{state: s, runtime: r, currentYields: map[string]Yield{"home": {Production: math.MaxInt}}}
	f := i.ProductionOptions("home", "player-a", true).CandidateForecasts
	if f.Status != "unavailable" || f.Rate != nil || f.Estimates[0].Status != "unavailable" || f.Estimates[0].AdjustedCost == nil || f.Estimates[0].Turns != nil {
		t.Fatal("wrapped production rate was published", f)
	}
}
