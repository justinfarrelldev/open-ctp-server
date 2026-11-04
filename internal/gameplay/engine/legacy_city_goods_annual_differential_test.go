package engine

import (
	"bytes"
	"context"
	"sort"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

// Frozen complete prechange annual body, SHA256 6a716d0a68c29007f2c24dac8f8091091e40c139d06e28f916b79c019a11a782.
// Only the function name changes; this is not a second production resolver.
func originalAnnualGoodsRound(state State, completedTurn int) (State, error) {
	if err := ValidateState(state); err != nil {
		return State{}, err
	}
	if state.RecalculatedTurn == state.Phase.Turn {
		return state, nil
	}
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		return State{}, err
	}
	next, err := canonicalClone(state)
	if err != nil {
		return State{}, err
	}
	copyAIObservationTrace(&next, state)
	next, err = WithQueueIdentities(next)
	if err != nil {
		return State{}, err
	}
	advanceTerraform(&next)
	resetFranchiseProduction(&next)
	if err := advancePeaceMovement(&next, runtime); err != nil {
		return State{}, err
	}
	annual, err := newNativeAnnualContext(context.Background(), &next, runtime)
	if err != nil {
		return State{}, err
	}
	cityOrder := cityIDs(next.Cities)
	if annual != nil {
		cityOrder, err = nativePipelineCityOrder(next)
		if err != nil {
			return State{}, err
		}
	} else {
		sort.Strings(cityOrder)
	}
	if annual != nil {
		if err := annual.prepareProduction(cityOrder); err != nil {
			return State{}, err
		}
	}
	for _, cityID := range cityOrder {
		city, ok := cityByID(next, cityID)
		if !ok {
			continue
		}
		if annual != nil {
			city.Goods = annual.cityGoods(city.TileID)
		} else {
			city.Goods = cityGoodsInRadius(next, city.TileID)
		}
		if err := fillGovernorQueue(&next, city, runtime); err != nil {
			return State{}, err
		}
		if err := completeProduction(&next, city, runtime, annual); err != nil {
			return State{}, err
		}
		city, ok = cityByID(next, cityID)
		if !ok {
			continue
		}
		if err := fillGovernorQueue(&next, city, runtime); err != nil {
			return State{}, err
		}
		if runtime != nil && runtime.NativeEconomy != nil {
			if err := advanceNativeCityEconomy(&next, city, runtime, annual); err != nil {
				return State{}, err
			}
			continue
		}
		var franchiseOwnerID string
		var franchiseLoss int
		city.Yields, franchiseOwnerID, franchiseLoss, err = cityYieldAndFranchiseLossWithRuntime(next, *city, runtime)
		if err != nil {
			return State{}, err
		}
		if franchiseLoss > 0 {
			addFranchiseProduction(&next, franchiseOwnerID, franchiseLoss)
		}
		city.Happiness = cityHappiness(next, *city)
		applyCityRiotState(&next, city)
		advanceTemporaryCityEffects(city)
		city.CrimePercent = cityCrimePercent(next, *city)
		city.OvercrowdingLevel = cityOvercrowdingLevel(next, *city)
		if nation := nationForID(&next, nationForPlayer(next, city.OwnerID)); nation != nil {
			advanceConquestDistress(city, *nation)
		}
		advanceObservedCityFood(&next, city, runtime, cityMaxPopulation(next, *city), cityStarvationProtection(next, *city), foodVatPercent(next, *city), cityFoodConsumptionForNation(next, *city))
		if cityPollutionEnabled(runtime) {
			applyCityPollution(&next, *city, runtimePollutionModel(runtime), runtime)
		}
	}
	if annual == nil {
		applyReadinessSupportTax(&next, runtime)
	}
	updateNationMaxCityCounts(&next)
	recordTurnStatistics(&next, completedTurn)
	next.RecalculatedTurn = next.Phase.Turn
	return next, nil
}

func TestLegacyCityGoodsFullAnnualMatchesFrozenOriginal(t *testing.T) {
	for _, shape := range []string{"legacy", topology.Flat, topology.Earth, topology.Donut} {
		for _, dense := range []bool{false, true} {
			t.Run(shape+map[bool]string{false: "-sparse", true: "-dense"}[dense], func(t *testing.T) {
				s := fixtureState()
				world := goodsPreparationState(140, 70, 32)
				s.Tiles = world.Tiles
				s.Cities = world.Cities
				s.Units = nil
				if shape != "legacy" {
					s.Topology = &topology.Grid{Shape: shape, Width: 140, Height: 70}
				}
				for n := range s.Cities {
					s.Cities[n].OwnerID = "player-a"
					s.Cities[n].Population = 1
					if dense {
						s.Cities[n].Goods = []string{"stale-good"}
					}
				}
				if !dense {
					for n := range s.Tiles {
						if n%13 != 0 {
							s.Tiles[n].GoodID = ""
						}
					}
				}
				before, err := CanonicalStateJSON(s)
				if err != nil {
					t.Fatal(err)
				}
				want, err := originalAnnualGoodsRound(s, s.Phase.Turn)
				if err != nil {
					t.Fatal("original annual fixture", err)
				}
				got, err := RecalculateRound(s)
				if err != nil {
					t.Fatal(err)
				}
				wantRaw, err := CanonicalStateJSON(want)
				if err != nil {
					t.Fatal(err)
				}
				gotRaw, err := CanonicalStateJSON(got)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(wantRaw, gotRaw) {
					t.Fatal("complete annual state/RNG/queues/notifications/authority changed")
				}
				after, _ := CanonicalStateJSON(s)
				if !bytes.Equal(before, after) {
					t.Fatal("annual preparation mutated caller")
				}
			})
		}
	}
}
