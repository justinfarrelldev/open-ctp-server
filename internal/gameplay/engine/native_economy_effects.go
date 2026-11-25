package engine

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type nativeEconomicEffects struct {
	capitol                                                                                                                           bool
	decreaseEmpireSize                                                                                                                float64
	populationPollution, productionPollution, flatPollution                                                                           float64
	noPollutionUnhappiness                                                                                                            bool
	starvationProtection                                                                                                              int
	wonderBrokerages, wonderCathedrals                                                                                                float64
	food, production, commerce, science, sciencePerPop                                                                                float64
	wonderFood, wonderProduction, wonderKnowledge, wonderHappy, wonderCrime, wonderSpecialists, localScientists, localTradeMultiplier float64
	featProduction, featCommerce, featHappiness                                                                                       float64
	lowerCrime, lowerPeace                                                                                                            float64
	goldPerCitizen, happiness, upkeep, value, overcrowding, maxPopulation                                                             int
	brokerage, cathedral, doubleTelevangelists, noUnhappy, allContent                                                                 bool
	buildingEverywhere                                                                                                                []string
}

func (e *nativeEconomicEffects) add(a nativeEconomicEffects) {
	e.capitol = e.capitol || a.capitol
	e.decreaseEmpireSize += a.decreaseEmpireSize
	e.populationPollution += a.populationPollution
	e.productionPollution += a.productionPollution
	e.flatPollution += a.flatPollution
	e.noPollutionUnhappiness = e.noPollutionUnhappiness || a.noPollutionUnhappiness
	e.starvationProtection += a.starvationProtection
	e.wonderBrokerages += a.wonderBrokerages
	e.wonderCathedrals += a.wonderCathedrals
	e.food += a.food
	e.production += a.production
	e.commerce += a.commerce
	e.science += a.science
	e.sciencePerPop += a.sciencePerPop
	e.wonderFood += a.wonderFood
	e.wonderProduction += a.wonderProduction
	e.wonderKnowledge += a.wonderKnowledge
	e.wonderHappy += a.wonderHappy
	e.wonderCrime += a.wonderCrime
	e.wonderSpecialists += a.wonderSpecialists
	e.localScientists += a.localScientists
	e.localTradeMultiplier += a.localTradeMultiplier
	e.lowerCrime += a.lowerCrime
	e.lowerPeace += a.lowerPeace
	e.goldPerCitizen += a.goldPerCitizen
	e.happiness += a.happiness
	e.upkeep += a.upkeep
	e.value += a.value
	e.overcrowding += a.overcrowding
	e.maxPopulation += a.maxPopulation
	e.brokerage = e.brokerage || a.brokerage
	e.cathedral = e.cathedral || a.cathedral
	e.doubleTelevangelists = e.doubleTelevangelists || a.doubleTelevangelists
	e.noUnhappy = e.noUnhappy || a.noUnhappy
	e.allContent = e.allContent || a.allContent
	e.buildingEverywhere = append(e.buildingEverywhere, a.buildingEverywhere...)
}

func nativeAssetEffects(asset rules.NativeEconomyAsset, wonder bool, pipeline ...bool) (nativeEconomicEffects, error) {
	fields, err := asset.Fields()
	if err != nil {
		return nativeEconomicEffects{}, err
	}
	var result nativeEconomicEffects
	seen := map[string]bool{}
	for _, field := range fields {
		if field.Key == "OffenseBonusAir" && (len(pipeline) == 0 || !pipeline[0]) {
			return result, fmt.Errorf("unsupported core field OffenseBonusAir")
		}
		// Non-economic fields are explicitly excluded, not treated as unknown yields.
		switch field.Key {
		case "NoRushBuyPenalty", "Description", "DefaultIcon", "EnableAdvance", "ObsoleteAdvance", "PrerequisiteBuilding", "ProductionCost", "Upkeep", "Sound", "Movie", "CantBuildInSea", "CantBuildOnLand", "CoastalBuilding", "RequiresLandCity", "RequiresWaterCity", "IsReligious", "DefendersPercent", "OffenseBonusLand", "OffenseBonusWater", "OffenseBonusAir", "CityWalls", "ProtectFromNukes", "ProtectFromBioAgents", "ProtectFromNanoVirus", "PreventConversion", "PreventSlavery", "DefendAgainstSpies", "PopulationPollutionPercent", "ProductionPollutionPercent", "PollutionAmount", "PollutionPercent", "LowerPeaceMovement", "RaiseOvercrowdingLevel", "RaiseMaxPopulation":
			pollution := len(pipeline) > 0 && pipeline[0] && (field.Key == "PopulationPollutionPercent" || field.Key == "ProductionPollutionPercent" || field.Key == "PollutionAmount" || field.Key == "PollutionPercent")
			if !pollution && field.Key != "LowerPeaceMovement" && field.Key != "RaiseOvercrowdingLevel" && field.Key != "RaiseMaxPopulation" {
				continue
			}
		}
		if seen[field.Key] {
			return result, fmt.Errorf("duplicate native economic effect %s", field.Key)
		}
		seen[field.Key] = true
		switch field.Key {
		case "Capitol":
			result.capitol = true
			continue
		case "NoPollutionUnhappiness":
			if len(pipeline) > 0 && pipeline[0] {
				result.noPollutionUnhappiness = true
			}
			continue
		case "Brokerage":
			result.brokerage = true
			continue
		case "Cathedral":
			result.cathedral = true
			continue
		case "DoubleTelevangelists":
			result.doubleTelevangelists = true
			continue
		case "NoUnhappyPeople":
			result.noUnhappy = true
			continue
		case "AllCitizensContent":
			result.allContent = true
			continue
		case "BuildingEverywhere":
			if len(field.Values) != 1 {
				return result, fmt.Errorf("native wonder building reference invalid")
			}
			result.buildingEverywhere = append(result.buildingEverywhere, field.Values[0])
			continue
		// These capabilities do not alter this city's source economic pipeline.
		case "NuclearPlant", "Television", "ForceField", "Airport", "AllowGrunts", "HealUnits", "GlobalRadar", "IncreaseBoatMovement", "IncreaseHp", "IncreaseRegard", "FreeSlaves", "EliminateNukes", "ProtectFromBarbarians", "ReformCities", "RevoltingCitiesJoinPlayer", "SpiesEverywhere", "EmbassiesEverywhereEvenAtWar", "CloseEmbassies", "EnableParkRangers", "StartGaiaController", "ReduceReadinessCost", "PollutersToParks":
			continue
		}
		if len(field.Values) != 1 || len(field.Fields) != 0 {
			return result, fmt.Errorf("unsupported active native economic field %s", field.Key)
		}
		value, err := strconv.ParseFloat(field.Values[0], 64)
		if err != nil || math.IsNaN(value) || math.IsInf(value, 0) || math.Abs(value) > 1e6 {
			return result, fmt.Errorf("invalid native economic coefficient %s", field.Key)
		}
		switch field.Key {
		case "FoodVat":
			if len(pipeline) == 0 || !pipeline[0] {
				return result, fmt.Errorf("unsupported core FoodVat")
			}
			// Released code consumes this flag only in starvation-warning UI;
			// no source food/vat-pollution production callback writes it.
		case "TemporaryFullHappiness":
			if len(pipeline) == 0 || !pipeline[0] {
				return result, fmt.Errorf("unsupported core temporary happiness")
			}
			// Actual wonder completion creates the timed city effect once.
		case "DecEmpireSize", "DecreaseEmpireSize":
			if len(pipeline) == 0 || !pipeline[0] {
				return result, fmt.Errorf("unsupported core empire distance modifier")
			}
			result.decreaseEmpireSize = value
		case "PopulationPollutionPercent":
			result.populationPollution = value
		case "ProductionPollutionPercent":
			result.productionPollution = value
		case "PollutionPercent":
			result.populationPollution = value
			result.productionPollution = value
		case "PollutionAmount":
			result.flatPollution = value
		case "StarvationProtection":
			if len(pipeline) == 0 || !pipeline[0] {
				return result, fmt.Errorf("unsupported core starvation protection")
			}
			result.starvationProtection = int(value)
		case "FoodPercent":
			result.food = value
		case "ProductionPercent":
			result.production = value
		case "CommercePercent":
			result.commerce = value
		case "SciencePercent":
			result.science = value
		case "IncreaseSciencePerPop":
			result.sciencePerPop = value
		case "GoldPerCitizen":
			result.goldPerCitizen = int(value)
		case "HappyInc":
			result.happiness = int(value)
		case "LowerCrime":
			result.lowerCrime = value
		case "LowerPeaceMovement":
			result.lowerPeace = value
		case "RaiseOvercrowdingLevel":
			result.overcrowding = int(value)
		case "RaiseMaxPopulation":
			result.maxPopulation = int(value)
		case "IncreaseFoodAllCities":
			result.wonderFood = value
		case "IncreaseProduction":
			result.wonderProduction = value
		case "IncreaseBrokerages":
			result.wonderBrokerages = value
		case "IncreaseCathedrals":
			result.wonderCathedrals = value
		case "IncKnowledgePercent":
			result.wonderKnowledge = value
		case "IncHappinessEmpire":
			result.wonderHappy = value
		case "DecCrimePercent":
			result.wonderCrime = value
		case "IncreaseSpecialists":
			result.wonderSpecialists = value
		case "IncreaseScientists":
			result.localScientists = value
		case "MultiplyTradeRoutes":
			result.localTradeMultiplier = value
		// Owner treasury callbacks are executed separately, never added to city trade.
		case "RandomAdvanceChance", "OtherCivRandomAdvanceChance", "BonusGold", "GoldPerWaterTradeRoute", "GoldPerInternationalTradeRoute", "GoldPerTelevision":
			if !wonder {
				return result, fmt.Errorf("native wonder-only income field on building")
			}
		default:
			return result, fmt.Errorf("unsupported active native economic field %s", field.Key)
		}
	}
	return result, nil
}

func (i *NativeEconomicInspector) cityEffects(city City, nation Nation) (nativeEconomicEffects, error) {
	i.effectsMu.Lock()
	defer i.effectsMu.Unlock()
	key := "city:" + city.ID
	if effects, known := i.effects[key]; known {
		return effects, nil
	}
	ownWonders := map[string]Wonder{}
	for _, w := range i.state.Wonders {
		if w.OwnerID == city.OwnerID && !w.Destroyed {
			ownWonders[w.ID] = w
		}
	}
	buildings := map[string]bool{}
	actual := map[string]bool{}
	for _, b := range city.Buildings {
		buildings[b.ID] = true
		actual[b.ID] = true
	}
	knownAdvance := map[string]bool{}
	for _, id := range nation.Advances {
		knownAdvance[id] = true
	}
	var result nativeEconomicEffects
	for _, asset := range i.runtime.NativeEconomy.Wonders {
		w, owned := ownWonders[asset.ID]
		if !owned {
			continue
		}
		// wonderutil_IsObsolete is global ordinary mechanics, unlike the
		// owner-specific building obsolescence below. Do not silently reuse
		// the owner's knownAdvance set for source wonder effects.
		obsolete, err := nativeSourceWonderObsolete(i.state, asset.ObsoleteBy)
		if err != nil {
			return result, err
		}
		if obsolete {
			continue
		}
		effects, err := nativeAssetEffects(asset, true, nativePipeline(i.runtime))
		if err != nil {
			return result, err
		}
		for _, id := range effects.buildingEverywhere {
			if _, known := i.buildings[id]; !known {
				return result, fmt.Errorf("native wonder effective-building reference missing")
			}
			buildings[id] = true
		}
		if w.CityID == city.ID {
			result.value += asset.Cost
		} else {
			effects.localScientists = 0
			effects.localTradeMultiplier = 0
			effects.populationPollution = 0
			effects.productionPollution = 0
			effects.flatPollution = 0
		}
		result.add(effects)
	}
	for _, asset := range i.runtime.NativeEconomy.Buildings {
		if !buildings[asset.ID] {
			continue
		}
		obsolete := false
		for _, id := range asset.ObsoleteBy {
			obsolete = obsolete || knownAdvance[id]
		}
		if obsolete {
			continue
		}
		effects, err := nativeAssetEffects(asset, false, nativePipeline(i.runtime))
		if err != nil {
			return result, err
		}
		if effects.brokerage {
			effects.commerce += effects.commerce * result.wonderBrokerages * .01
		}
		if effects.cathedral {
			effects.happiness += int(float64(effects.happiness) * result.wonderCathedrals * .01)
		}
		result.value += asset.Cost
		if actual[asset.ID] {
			result.upkeep += asset.Upkeep
		}
		result.add(effects)
	}
	for id := range buildings {
		if _, known := i.buildings[id]; !known {
			return result, fmt.Errorf("native effective building pin missing")
		}
	}
	for _, effect := range nation.Effects {
		if strings.HasPrefix(effect.ID, "government:") {
			continue
		}
		if strings.HasPrefix(effect.ID, "feat:") {
			switch effect.Kind {
			case EffectYieldProductionPercent:
				result.featProduction += float64(effect.Value)
			case EffectYieldGoldPercent:
				result.featCommerce += float64(effect.Value)
			case EffectHappiness:
				result.featHappiness += float64(effect.Value)
			default:
				return result, fmt.Errorf("unsupported native feat effect %s", effect.Kind)
			}
			continue
		}
		switch effect.Kind {
		case EffectMaxSciencePercent:
		default:
			return result, fmt.Errorf("unsupported native nation economic effect %s", effect.Kind)
		}
	}
	i.effects[key] = result
	return result, nil
}
