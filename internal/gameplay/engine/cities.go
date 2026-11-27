package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const (
	ProductionUnit           = "unit"
	ProductionBuilding       = "building"
	ProductionWonder         = "wonder"
	ProductionCapitalization = "capitalization"
	ProductionInfrastructure = "infrastructure"

	retailBaseContentment    = 75
	retailRiotLevel          = 73
	retailRiotChancePerPoint = 10

	EffectSettler                         = "settler"
	EffectSettleSize                      = "settle_size"
	EffectSettleBuilding                  = "settle_building"
	EffectYieldFood                       = "yield_food"
	EffectYieldProduction                 = "yield_production"
	EffectYieldGold                       = "yield_gold"
	EffectYieldGoldPerPopulation          = "yield_gold_per_population"
	EffectHappiness                       = "happiness"
	EffectExertsMartialLaw                = "exerts_martial_law"
	EffectMartialLawMaxUnits              = "martial_law_max_units"
	EffectMartialLawEffect                = "martial_law_effect"
	EffectMartialLawThreshold             = "martial_law_threshold"
	EffectTooManyCitiesThreshold          = "too_many_cities_threshold"
	EffectTooManyCitiesCoefficient        = "too_many_cities_coefficient"
	EffectEmpireDistanceScale             = "empire_distance_scale"
	EffectMinEmpireDistance               = "min_empire_distance"
	EffectMaxEmpireDistance               = "max_empire_distance"
	EffectAtHomeRadius                    = "at_home_radius"
	EffectOverseasCoef                    = "overseas_coef"
	EffectWorkdayExpectation              = "workday_expectation"
	EffectPositiveWorkdayCoef             = "positive_workday_coef"
	EffectNegativeWorkdayCoef             = "negative_workday_coef"
	EffectWagesExpectation                = "wages_expectation"
	EffectPositiveWagesCoef               = "positive_wages_coef"
	EffectNegativeWagesCoef               = "negative_wages_coef"
	EffectRationsExpectation              = "rations_expectation"
	EffectPositiveRationsCoef             = "positive_rations_coef"
	EffectNegativeRationsCoef             = "negative_rations_coef"
	EffectWarDiscontentMaxUnits           = "war_discontent_max_units"
	EffectWarDiscontentPerUnit            = "war_discontent_per_unit"
	EffectConquestDistress                = "conquest_distress"
	EffectConquestDistressDecay           = "conquest_distress_decay"
	EffectReadyPeaceHP                    = "ready_peace_hp"
	EffectReadyAlertHP                    = "ready_alert_hp"
	EffectReadyWarHP                      = "ready_war_hp"
	EffectCrimePercent                    = "crime_percent"
	EffectCrimeCoef                       = "crime_coef"
	EffectCrimeOffset                     = "crime_offset"
	EffectMaxPopulation                   = "max_population"
	EffectOvercrowdingLevel               = "overcrowding_level"
	EffectStarvationProtection            = "starvation_protection"
	EffectAirport                         = "airport"
	EffectMounted                         = "mounted"
	EffectNoFuelThenCrash                 = "no_fuel_then_crash"
	EffectLossMoveToDmgNone               = "loss_move_to_dmg_none"
	EffectLossMoveToDmgTwo                = "loss_move_to_dmg_two"
	EffectCantBuild                       = "cant_build"
	EffectCanBeGifted                     = "can_be_gifted"
	EffectAdvertise                       = "advertise"
	EffectGLHidden                        = "gl_hidden"
	EffectHasPopAndCanBuild               = "has_pop_and_can_build"
	EffectImmuneToHostileTerrain          = "immune_to_hostile_terrain"
	EffectNoIndex                         = "no_index"
	EffectOnlyBuildOne                    = "only_build_one"
	EffectThrowParty                      = "throw_party"
	EffectVictoryEnslavement              = "victory_enslavement"
	EffectCantCaptureCity                 = "cant_capture_city"
	EffectCanBeSued                       = "can_be_sued"
	EffectCanBeExpelled                   = "can_be_expelled"
	EffectCanEntrench                     = "can_entrench"
	EffectCanPillage                      = "can_pillage"
	EffectBuildingRemovesPopulation       = "building_removes_population"
	EffectBuildingEverywhere              = "building_everywhere"
	EffectIgnoreZOC                       = "ignore_zoc"
	EffectCombatDefenseVsMountedPercent   = "combat_defense_vs_mounted_percent"
	EffectCombatDefenseVsAirPercent       = "combat_defense_vs_air_percent"
	EffectWoodenShip                      = "wooden_ship"
	EffectSubmarine                       = "submarine"
	EffectStealth                         = "stealth"
	EffectCanSeeStealth                   = "can_see_stealth"
	EffectInvisibleForGlobeSat            = "invisible_for_globe_sat"
	EffectCanAttackLand                   = "can_attack_land"
	EffectCanAttackSea                    = "can_attack_sea"
	EffectCanAttackAir                    = "can_attack_air"
	EffectCanAttackSpace                  = "can_attack_space"
	EffectCanAttackUnderwater             = "can_attack_underwater"
	EffectDefendLand                      = "defend_land"
	EffectDefendSea                       = "defend_sea"
	EffectDefendAir                       = "defend_air"
	EffectDefendSpace                     = "defend_space"
	EffectDefendUnderwater                = "defend_underwater"
	EffectCanBombardLand                  = "can_bombard_land"
	EffectCanBombardSea                   = "can_bombard_sea"
	EffectCanBombardAir                   = "can_bombard_air"
	EffectCanBombardSpace                 = "can_bombard_space"
	EffectCanBombardUnderwater            = "can_bombard_underwater"
	EffectCanCounterBombard               = "can_counter_bombard"
	EffectIsFlanker                       = "is_flanker"
	EffectCanBeachAssault                 = "can_beach_assault"
	EffectParatrooper                     = "paratrooper"
	EffectParatrooperTransport            = "paratrooper_transport"
	EffectSpaceLaunchTurns                = "space_launch_turns"
	EffectSingleUse                       = "single_use"
	EffectDeathEffectsHappy               = "death_effects_happy"
	EffectExplodes                        = "explodes"
	EffectNuclearAttack                   = "nuclear_attack"
	EffectCanPirate                       = "can_pirate"
	EffectCivilian                        = "civilian"
	EffectIsTrader                        = "is_trader"
	EffectNoSlaves                        = "no_slaves"
	EffectIsTelevangelist                 = "is_televangelist"
	EffectActiveDefenseRequiresEnabler    = "active_defense_requires_enabler"
	EffectEnableCarrierDefenses           = "enable_carrier_defenses"
	EffectCombatAttackVsWoodenShipPercent = "combat_attack_vs_wooden_ship_percent"
	EffectCityWalls                       = "city_walls"
	EffectReduceCityWalls                 = "reduce_city_walls"
	EffectIgnoreCityWalls                 = "ignore_city_walls"
	EffectProtectFromNukes                = "protect_from_nukes"
	EffectProtectFromBioAgents            = "protect_from_bio_agents_percent"
	EffectProtectFromNanoVirus            = "protect_from_nano_virus_percent"
	EffectPreventConversion               = "prevent_conversion_percent"
	EffectPreventSlavery                  = "prevent_slavery_percent"
	EffectForceField                      = "force_field"
	EffectFoodVatPercent                  = "food_vat_percent"
	EffectAllowGrunts                     = "allow_grunts"
	EffectBrokerage                       = "brokerage"
	EffectCapitol                         = "capitol"
	EffectCathedral                       = "cathedral"
	EffectDoubleTelevangelists            = "double_televangelists"
	EffectIsReligious                     = "is_religious"
	EffectLowerPeaceMovementPercent       = "lower_peace_movement_percent"
	EffectNuclearPlant                    = "nuclear_plant"
	EffectTelevision                      = "television"
	EffectBonusGold                       = "bonus_gold"
	EffectEliminateNukes                  = "eliminate_nukes"
	EffectCloseEmbassies                  = "close_embassies"
	EffectEmbassiesEverywhere             = "embassies_everywhere"
	EffectEnableParkRangers               = "enable_park_rangers"
	EffectFreeSlaves                      = "free_slaves"
	EffectGlobalRadar                     = "global_radar"
	EffectIncreaseBoatMovement            = "increase_boat_movement"
	EffectIncreaseHP                      = "increase_hp"
	EffectIncreaseBrokerages              = "increase_brokerages"
	EffectIncreaseRegard                  = "increase_regard"
	EffectIncreaseScientists              = "increase_scientists"
	EffectPreventConversionEmpire         = "prevent_conversion_empire"
	EffectProhibitSlavers                 = "prohibit_slavers"
	EffectProtectFromBarbarians           = "protect_from_barbarians"
	EffectReduceReadinessCost             = "reduce_readiness_cost"
	EffectReformCities                    = "reform_cities"
	EffectRevoltingCitiesJoinPlayer       = "revolting_cities_join_player"
	EffectSpiesEverywhere                 = "spies_everywhere"
	EffectStartGaiaController             = "start_gaia_controller"
	EffectTemporaryFullHappiness          = "temporary_full_happiness"
	EffectPollutersToParks                = "polluters_to_parks"
	EffectNoPollutionUnhappiness          = "no_pollution_unhappiness"
	EffectGoldPerWaterTradeRoute          = "gold_per_water_trade_route"
	EffectGoldPerInternationalTradeRoute  = "gold_per_international_trade_route"
	EffectGoldPerTelevision               = "gold_per_television"
	EffectDecreaseEmpireSize              = "decrease_empire_size"
	EffectPollutionPercent                = "pollution_percent"
	EffectPollutionUnhappyCoef            = "pollution_unhappy_coef"
	EffectPollutionPopulationPercent      = "pollution_population_percent"
	EffectPollutionProductionPercent      = "pollution_production_percent"
	EffectPollution                       = "pollution"
	EffectYieldFoodPercent                = "yield_food_percent"
	EffectYieldProductionPercent          = "yield_production_percent"
	EffectYieldGoldPercent                = "yield_gold_percent"
	EffectCombat                          = "combat"
	EffectVision                          = "vision"
	EffectProduction                      = "production"
	EffectVictory                         = "victory"
	EffectResearch                        = "research"
	EffectResearchPercent                 = "research_percent"
	EffectMaxSciencePercent               = "max_science_percent"
	EffectBonus                           = "bonus"
	EffectCombatAttack                    = "combat_attack"
	EffectCombatAttackLand                = "combat_attack_land"
	EffectCombatAttackSea                 = "combat_attack_sea"
	EffectCombatAttackAir                 = "combat_attack_air"
	EffectCombatDefense                   = "combat_defense"
)

type Yield struct {
	HasGoldFlow          bool `json:"has_gold_flow,omitempty"`
	GrossGoldBeforeCosts int  `json:"gross_gold_before_costs,omitempty"`
	GoldCrimePercent     int  `json:"gold_crime_percent,omitempty"`
	Food                 int  `json:"food,omitempty"`
	Production           int  `json:"production,omitempty"`
	Gold                 int  `json:"gold,omitempty"`
	Science              int  `json:"science,omitempty"`
	Combat               int  `json:"combat,omitempty"`
	Vision               int  `json:"vision,omitempty"`
	Victory              int  `json:"victory,omitempty"`
}

type ProductionItem struct {
	ID           string   `json:"id"`
	EntryID      string   `json:"entry_id,omitempty"`
	Kind         string   `json:"kind"`
	Cost         int      `json:"cost"`
	Upkeep       int      `json:"upkeep,omitempty"`
	Prerequisite string   `json:"prerequisite,omitempty"`
	ObsoletedBy  string   `json:"obsoleted_by,omitempty"`
	Scope        string   `json:"scope,omitempty"`
	Effects      []Effect `json:"effects,omitempty"`
}

type Building struct {
	ID          string   `json:"id"`
	Upkeep      int      `json:"upkeep,omitempty"`
	ObsoletedBy string   `json:"obsoleted_by,omitempty"`
	Effects     []Effect `json:"effects,omitempty"`
}

type Wonder struct {
	ID          string   `json:"id"`
	OwnerID     string   `json:"owner_id"`
	CityID      string   `json:"city_id"`
	Scope       string   `json:"scope,omitempty"`
	ObsoletedBy string   `json:"obsoleted_by,omitempty"`
	Destroyed   bool     `json:"destroyed,omitempty"`
	Effects     []Effect `json:"effects,omitempty"`
}

type FoundCityPayload struct {
	UnitID string `json:"unit_id"`
	CityID string `json:"city_id"`
	Name   string `json:"name"`
}

type QueueProductionPayload struct {
	CityID string         `json:"city_id"`
	Item   ProductionItem `json:"item"`
}

type CancelProductionPayload struct {
	CityID  string `json:"city_id"`
	ItemID  string `json:"item_id,omitempty"`
	EntryID string `json:"entry_id,omitempty"`
}

type RushBuyPayload struct {
	CityID string `json:"city_id"`
}

type SetSpecialistsPayload struct {
	CityID      string         `json:"city_id"`
	Specialists map[string]int `json:"specialists"`
}

type CreateTradeRoutePayload struct {
	SourceCityID      string `json:"source_city_id"`
	DestinationCityID string `json:"destination_city_id"`
}

func applyCityCommand(state *State, command Command, runtime *rules.RuntimeRules) (string, error) {
	return applyCityCommandContext(context.Background(), state, command, runtime)
}

func applyCityCommandContext(ctx context.Context, state *State, command Command, runtime *rules.RuntimeRules, sourceOptions ...Sources) (string, error) {
	if ctx == nil {
		return "", errors.New("city command requires context")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := activeActor(*state, command.ActorPlayerID); err != nil {
		return "", err
	}
	switch command.Type {
	case CommandFoundCity:
		var payload FoundCityPayload
		if err := decodePayload(command.Payload, &payload); err != nil {
			return "", err
		}
		first := 0
		if state.AIObservationTrace != nil {
			first = len(state.AIObservationTrace.cities)
		}
		var sources *Sources
		if len(sourceOptions) != 0 {
			sources = &sourceOptions[0]
		}
		if sources != nil {
			matched, err := nativeSourceMatchedFoundingAdmission(*state, command, runtime, *sources)
			if err != nil {
				return "", err
			}
			if matched {
				if err := applyNativeSourceMatchedFounding(state, command, runtime, *sources); err != nil {
					return "", err
				}
				if nativeSourceQueuedFounding(*state, command) {
					return eventNativeFoundingTaskQueued, nil
				}
				return "city.founded", annotateActualAIFounding(state, command, payload, runtime, first)
			}
		}
		if err := foundCityWithSourcesContext(ctx, state, command.ActorPlayerID, payload, sources, runtime); err != nil {
			return "", err
		}
		return "city.founded", annotateActualAIFounding(state, command, payload, runtime, first)
	case CommandRenameCity:
		var payload RenameCityPayload
		if err := decodePayload(command.Payload, &payload); err != nil {
			return "", err
		}
		return "city.renamed", renameCity(state, command.ActorPlayerID, payload)
	case CommandDisbandCity:
		var payload CityIdentityPayload
		if err := decodePayload(command.Payload, &payload); err != nil {
			return "", err
		}
		return "city.disbanded", disbandCityContext(ctx, state, command.ActorPlayerID, payload, runtime)
	case CommandQueueProduction:
		var payload QueueProductionPayload
		if err := decodePayload(command.Payload, &payload); err != nil {
			return "", err
		}
		if err := queueProduction(state, command.ActorPlayerID, payload, runtime); err != nil {
			return "", err
		}
		recordAIProductionInsertion(state, command, payload.CityID)
		return "production.queued", nil
	case CommandCancelProduction:
		var payload CancelProductionPayload
		if err := decodePayload(command.Payload, &payload); err != nil {
			return "", err
		}
		return "production.cancelled", cancelProduction(state, command.ActorPlayerID, payload, runtime)
	case CommandEditProduction:
		var payload EditProductionPayload
		if err := decodePayload(command.Payload, &payload); err != nil {
			// Decoder text can contain user-authored field names. Keep this
			// private diagnostic static rather than logging arbitrary input.
			return "", productionFailure("queue_shape", "production edit payload has an invalid shape")
		}
		before := aiProductionEditEntries(state, command.ActorPlayerID, payload.CityID)
		if err := editProduction(state, command.ActorPlayerID, payload, runtime); err != nil {
			return "", err
		}
		recordAIProductionEdit(state, command, payload.CityID, before)
		return "production.edited", nil
	case CommandSellBuilding:
		var payload SellBuildingPayload
		if err := decodePayload(command.Payload, &payload); err != nil {
			return "", err
		}
		return "building.sold", sellNativeBuilding(state, command.ActorPlayerID, payload)
	case CommandRushBuy:
		var payload RushBuyPayload
		if err := decodePayload(command.Payload, &payload); err != nil {
			return "", err
		}
		return EventProductionRushed, rushBuyProduction(state, command.ActorPlayerID, payload, runtime)
	case CommandSetSpecialists:
		var payload SetSpecialistsPayload
		if err := decodePayload(command.Payload, &payload); err != nil {
			return "", err
		}
		return EventSpecialistsChanged, setSpecialistsContext(ctx, state, command.ActorPlayerID, payload, runtime)
	case CommandCreateTradeRoute:
		if nativeRouteLifecycleSelected(runtime) {
			var payload CreateNativeTradeRoutePayload
			if err := decodePayload(command.Payload, &payload); err != nil {
				return "", err
			}
			return EventTradeRouteCreated, createNativeResourceRouteContext(ctx, state, command.ActorPlayerID, payload, runtime)
		}
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(command.Payload, &raw); err != nil {
			return "", err
		}
		if _, present := raw["good_id"]; present {
			return "", errors.New("explicit resource trade requires native lifecycle profile")
		}
		var payload CreateTradeRoutePayload
		if err := decodePayload(command.Payload, &payload); err != nil {
			return "", err
		}
		return EventTradeRouteCreated, createTradeRoute(state, command.ActorPlayerID, payload, runtime)
	default:
		return "", fmt.Errorf("unsupported command type %q", command.Type)
	}
}

func createTradeRoute(state *State, actor string, payload CreateTradeRoutePayload, runtime *rules.RuntimeRules) error {
	if nativeTradeEnabled(runtime) {
		// The source profile requires actual route-pool/city-list/cell-object
		// callbacks. A pure path quote is not permission for legacy physics.
		return fmt.Errorf("native trade route creation callbacks unavailable: %w", ErrNativeEconomyUnavailable)
	}
	if payload.SourceCityID == "" || payload.DestinationCityID == "" || payload.SourceCityID == payload.DestinationCityID {
		return errors.New("trade route payload is invalid")
	}
	source, ok := cityByID(*state, payload.SourceCityID)
	if !ok || source.OwnerID != actor {
		return errors.New("trade route source is unavailable")
	}
	destination, ok := cityByID(*state, payload.DestinationCityID)
	if !ok {
		return errors.New("trade route destination is unavailable")
	}
	if !tradeRouteAgreementAllows(*state, actor, destination.OwnerID) {
		return errors.New("trade route agreement is required")
	}
	for _, route := range state.TradeRoutes {
		if route.SourceCityID == source.ID && route.DestinationCityID == destination.ID {
			return errors.New("trade route already exists")
		}
	}
	maxOutgoing, maxIncoming := tradeRouteCaps(*state, actor, runtime)
	if maxOutgoing > 0 && tradeRouteOutgoingCount(*state, source.ID) >= maxOutgoing {
		return errors.New("outgoing trade cap reached")
	}
	if maxIncoming > 0 && tradeRouteIncomingCount(*state, destination.ID) >= maxIncoming {
		return errors.New("incoming trade cap reached")
	}
	routeID := "trade:" + source.ID + ":" + destination.ID
	if tradeRouteIDExists(*state, routeID) {
		return errors.New("trade route already exists")
	}
	goodID := tradeRouteGoodID(*source, *destination)
	transportCost := tradeRouteTransportCost(*state, *source, *destination, runtime)
	if err := requireTradeTransportCapacity(*state, actor, transportCost); err != nil {
		return err
	}
	state.TradeRoutes = append(state.TradeRoutes, TradeRoute{ID: routeID, SourceCityID: source.ID, DestinationCityID: destination.ID, GoodID: goodID, Gold: tradeRouteGold(goodID), CrossesWater: tradeRouteCrossesWater(*state, *source, *destination), TransportCost: transportCost})
	return nil
}

func tradeRouteTransportCost(state State, source, destination City, runtime *rules.RuntimeRules) int {
	if runtime == nil || runtime.Constants.CaravanCoefPercent <= 0 {
		return 0
	}
	sourceTile, sourceOK := tileByID(state, source.TileID)
	destinationTile, destinationOK := tileByID(state, destination.TileID)
	if !sourceOK || !destinationOK {
		return 0
	}
	distance := state.TileDistance(sourceTile, destinationTile)
	if distance < 1 {
		distance = 1
	}
	return (distance*100*runtime.Constants.CaravanCoefPercent + 50) / 100
}

func requireTradeTransportCapacity(state State, actor string, transportCost int) error {
	if transportCost <= 0 {
		return nil
	}
	nationID := nationForPlayer(state, actor)
	if nationID == "" {
		return nil
	}
	nation := nationForID(&state, nationID)
	if nation == nil {
		return nil
	}
	if usedTradeTransportPoints(state, nationID)+transportCost > nation.TradeTransportPoints {
		return errors.New("trade transport capacity is insufficient")
	}
	return nil
}

func usedTradeTransportPoints(state State, nationID string) int {
	used := 0
	for _, route := range state.TradeRoutes {
		source, ok := cityByID(state, route.SourceCityID)
		if !ok || nationForPlayer(state, source.OwnerID) != nationID {
			continue
		}
		used += route.TransportCost
	}
	return used
}

func tradeRouteCaps(state State, actor string, runtime *rules.RuntimeRules) (maxOutgoing, maxIncoming int) {
	if runtime == nil {
		return 0, 0
	}
	nationID := nationForPlayer(state, actor)
	if nationID == "" {
		return 0, 0
	}
	governmentID := ""
	for _, nation := range state.Nations {
		if nation.ID == nationID {
			governmentID = nation.GovernmentID
			break
		}
	}
	if governmentID == "" {
		return 0, 0
	}
	government, ok := runtime.Government(governmentID)
	if !ok {
		return 0, 0
	}
	return government.MaxOutgoingTrade, government.MaxIncomingTrade
}

func tradeRouteOutgoingCount(state State, cityID string) int {
	count := 0
	for _, route := range state.TradeRoutes {
		if route.SourceCityID == cityID {
			count++
		}
	}
	return count
}

func tradeRouteIncomingCount(state State, cityID string) int {
	count := 0
	for _, route := range state.TradeRoutes {
		if route.DestinationCityID == cityID {
			count++
		}
	}
	return count
}

func tradeRouteGoodID(source, destination City) string {
	if len(source.Goods) == 0 {
		return ""
	}
	goods := append([]string(nil), source.Goods...)
	sort.Strings(goods)
	for _, good := range goods {
		if good != "" && !containsString(destination.Goods, good) {
			return good
		}
	}
	for _, good := range goods {
		if good != "" {
			return good
		}
	}
	return ""
}

func tradeRouteGold(goodID string) int {
	if goodID == "" {
		return 0
	}
	return 1
}

func tradeRouteAgreementAllows(state State, sourceOwnerID, destinationOwnerID string) bool {
	if nativeDiplomaticEmbargo(state, sourceOwnerID, destinationOwnerID) || nativeDiplomaticEmbargo(state, destinationOwnerID, sourceOwnerID) {
		return false
	}

	if sourceOwnerID == destinationOwnerID {
		return true
	}
	left, right := sourceOwnerID, destinationOwnerID
	if right < left {
		left, right = right, left
	}
	for _, war := range state.Policy.Wars {
		if war.A == left && war.B == right {
			return false
		}
	}
	relation := relationForPlayers(state, sourceOwnerID, destinationOwnerID)
	if relation == nil || !relation.Contact {
		return false
	}
	return relation.Trade || relation.Treaty == "trade" || relation.Treaty == "union"
}

func tradeRouteIDExists(state State, routeID string) bool {
	for _, route := range state.TradeRoutes {
		if route.ID == routeID {
			return true
		}
	}
	return false
}

func tradeRouteCrossesWater(state State, source, destination City) bool {
	sourceTile, sourceOK := tileByID(state, source.TileID)
	destinationTile, destinationOK := tileByID(state, destination.TileID)
	if !sourceOK || !destinationOK {
		return false
	}
	if isWaterTerrain(sourceTile.Terrain) || isWaterTerrain(destinationTile.Terrain) {
		return true
	}
	if sourceTile.X == destinationTile.X || sourceTile.Y == destinationTile.Y {
		dx, dy := state.TileDelta(sourceTile, destinationTile)
		for x, y := 0, 0; ; x, y = x+combatSign(dx-x), y+combatSign(dy-y) {
			point, valid := state.coordinate(sourceTile.X+x, sourceTile.Y+y)
			tile, ok := tileAtXY(state, point[0], point[1])
			if valid && ok && isWaterTerrain(tile.Terrain) {
				return true
			}
			if x == dx && y == dy {
				break
			}
		}
	}
	return false
}

func isWaterTerrain(terrain string) bool {
	switch terrain {
	case TerrainOcean, "TERRAIN_WATER_SHALLOW", "TERRAIN_WATER_DEEP", "TERRAIN_WATER_SHELF", "TERRAIN_WATER_BEACH", "TERRAIN_WATER_KELP", "TERRAIN_WATER_REEF":
		return true
	default:
		return false
	}
}

func setSpecialists(state *State, actor string, payload SetSpecialistsPayload, runtime *rules.RuntimeRules) error {
	return setSpecialistsContext(context.Background(), state, actor, payload, runtime)
}

func setSpecialistsContext(ctx context.Context, state *State, actor string, payload SetSpecialistsPayload, runtime *rules.RuntimeRules) error {
	if ctx == nil {
		return errors.New("specialist update requires context")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if payload.CityID == "" {
		return errors.New("specialist payload is invalid")
	}
	city, ok := cityByID(*state, payload.CityID)
	if !ok || city.OwnerID != actor {
		return errors.New("city is unavailable")
	}
	if runtime != nil && (runtime.PopulationVersion == rules.SharedPopulationVersion || runtime.NativeEconomy != nil || sourceCityCollectionSelected(runtime)) {
		if _, err := conservedPopulation(*city, payload.Specialists); err != nil {
			return err
		}
	}
	total := 0
	next := make(map[string]int, len(payload.Specialists))
	for kind, count := range payload.Specialists {
		if !supportedSpecialist(kind) || count < 0 {
			return errors.New("specialist payload is invalid")
		}
		if count == 0 {
			continue
		}
		next[kind] = count
		total += count
	}
	if total > positivePopulation(city.Population) {
		return errors.New("specialist payload is invalid")
	}
	var goods *NativeCityGoods
	if runtime != nil && runtime.NativeEconomy != nil && runtime.NativeGoods != nil {
		if state.NativeSourcePreflight {
			return errors.New("probe cannot publish specialist size callbacks")
		}
		inspector, err := newNativeEconomicInspectorContext(ctx, *state, runtime, nil)
		if err != nil {
			return err
		}
		// ChangeSpecialists -> AdjustSizeIndices recollects PHYSICAL city size,
		// even when its terrain-working population becomes zero. No new worker
		// forecast or source production callback is executed here.
		size := runtime.NativeEconomy.Sizes[nativeSizeIndex(runtime.NativeEconomy, city.Population)]
		goods, err = inspector.collectGoodsAtRadius(ctx, *city, size.IntRadius)
		if err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(next) == 0 {
		city.Specialists = nil
	} else {
		city.Specialists = next
	}
	if goods != nil {
		city.NativeEconomy = cloneNativeCityEconomy(city.NativeEconomy)
		city.NativeEconomy.Goods = goods
	}
	return nil
}

func foundCity(state *State, actor string, payload FoundCityPayload, runtimeOptions ...*rules.RuntimeRules) error {
	return foundCityContext(context.Background(), state, actor, payload, runtimeOptions...)
}

func foundCityContext(ctx context.Context, state *State, actor string, payload FoundCityPayload, runtimeOptions ...*rules.RuntimeRules) error {
	return foundCityWithSourcesContext(ctx, state, actor, payload, nil, runtimeOptions...)
}
func foundCityWithSourcesContext(ctx context.Context, state *State, actor string, payload FoundCityPayload, sources *Sources, runtimeOptions ...*rules.RuntimeRules) error {
	if ctx == nil {
		return errors.New("founding requires context")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	var runtime *rules.RuntimeRules
	if len(runtimeOptions) > 0 {
		runtime = runtimeOptions[0]
	}
	if payload.UnitID == "" || payload.CityID == "" {
		return errors.New("found city unit and city id are required")
	}
	if payload.Name == "" {
		payload.Name = defaultCityName(*state, actor, runtime)
	}
	name, err := normalizedCityName(payload.Name)
	if err != nil {
		return err
	}
	payload.Name = name
	if _, exists := cityByID(*state, payload.CityID); exists {
		return errors.New("city id already exists")
	}
	unit, err := ownedUnit(state, actor, payload.UnitID)
	if err != nil {
		return errors.New("unit cannot found a city")
	}
	var sourceArmy *Army
	if army, known := armyByID(state, unit.ArmyID); known {
		sourceArmy = army
	}
	if !foundingUnitEligiblePrepared(state, *unit, runtime, sourceArmy) {
		return errors.New("unit cannot found a city")
	}
	tile, ok := tileByID(*state, unit.TileID)
	if !ok || !foundingSiteAvailable(*state, tile) {
		return errors.New("city site is unavailable")
	}
	tileID := unit.TileID
	cityTypeID := unit.SettleCityTypeID
	population, buildings := foundedCitySeed(unit.Effects)
	initialPopulation := population
	if runtime != nil && runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion {
		if err := nativeSourceCityInitializationInputs(*state, actor, population, buildings, runtime, sources); err != nil {
			return err
		}
		// CityData's constructor is zero-population. Initialize queues MakePop;
		// neither founding nor the constructor may apply those tails inline.
		population = 0
		if !nativeSourceCityCtorBound(state, actor, payload.CityID, runtime, sources) {
			return queueNativeSourceFounding(ctx, state, actor, payload, runtime, sources)
		}
	} else {
		removeUnitAndCargo(state, unit.ID)
	}
	// Native Settle's CreateCity runs BEFORE its separately queued KillUnit.
	// The founder remains live through the real constructor and CreateCity POST.
	city := City{ID: payload.CityID, TypeID: cityTypeID, Name: payload.Name, OwnerID: actor, FounderID: actor, TileID: tileID, Population: population, Buildings: buildings, Goods: initialCityGoods(*state, tileID, runtime)}
	seedStartingAgeCityBuildings(*state, &city, runtime)
	if err := recordProductionTurnBaseline(state, &city, runtime); err != nil {
		return err
	}
	state.Cities = append(state.Cities, city)
	recordAICityObservation(state, AICityCreated, city, 0)
	for index := range state.Tiles {
		if state.Tiles[index].ID == tileID {
			state.Tiles[index].Ruin = nil
			break
		}
	}
	initializeCityTerritory(state, city, runtime)
	if err := initializeNativeCityEconomyContext(ctx, state, city.ID, runtime, sources); err != nil {
		return err
	}
	if runtime != nil && runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion {
		return queueNativeSourceInitialCityPopulation(ctx, state, actor, city.ID, initialPopulation, runtime, sources)
	}
	return nil
}

func cityGoodsInRadius(state State, tileID string) []string {
	center, ok := tileByID(state, tileID)
	if !ok {
		return nil
	}
	goods := make([]string, 0)
	seen := make(map[string]bool)
	for _, tile := range state.Tiles {
		if tile.GoodID == "" {
			continue
		}
		if tile.ID != center.ID && !state.adjacent(center, tile) {
			continue
		}
		if !seen[tile.GoodID] {
			goods = append(goods, tile.GoodID)
			seen[tile.GoodID] = true
		}
	}
	sort.Strings(goods)
	return goods
}

func normalizeCityConversionOwner(city *City) {
	if city == nil {
		return
	}
	if city.ConvertedToPlayerID != "" && city.ConvertedToPlayerID == city.OwnerID {
		city.ConvertedToPlayerID = ""
		city.ConvertedBy = ""
	}
}

func foundedCitySeed(effects []Effect) (int, []Building) {
	population := 1
	buildings := make([]Building, 0)
	seenBuildings := make(map[string]bool)
	for _, effect := range effects {
		switch effect.Kind {
		case EffectSettleSize:
			if effect.Value > 0 {
				population = effect.Value
			}
		case EffectSettleBuilding:
			if effect.ID != "" && !seenBuildings[effect.ID] {
				buildings = append(buildings, Building{ID: effect.ID})
				seenBuildings[effect.ID] = true
			}
		}
	}
	return population, buildings
}

func seedStartingAgeCityBuildings(state State, city *City, runtime *rules.RuntimeRules) {
	if city == nil || runtime == nil || len(runtime.Ages) == 0 {
		return
	}
	startAgeID := runtime.StartAgeID
	if nationID := nationForPlayer(state, city.OwnerID); nationID != "" {
		if nation := nationForID(&state, nationID); nation != nil && nation.CurrentAgeID != "" {
			startAgeID = nation.CurrentAgeID
		}
	}
	if startAgeID == "" {
		return
	}
	startAge, ok := runtime.Age(startAgeID)
	if !ok || startAge.Index <= 0 {
		return
	}
	seen := make(map[string]bool, len(city.Buildings))
	for _, building := range city.Buildings {
		seen[building.ID] = true
	}
	for _, production := range runtime.Production {
		if production.Kind != ProductionBuilding || production.ID == "" || seen[production.ID] || runtimeProductionHasEffect(production, EffectCapitol) || !productionEnabledBeforeAge(production, *runtime, startAge) {
			continue
		}
		item := applyRuntimeProductionDefaults(ProductionItem{ID: production.ID, Kind: ProductionBuilding}, runtime)
		if err := requireProductionUnlock(state, *city, item, runtime); err != nil {
			continue
		}
		city.Buildings = append(city.Buildings, Building{ID: item.ID, Upkeep: item.Upkeep, ObsoletedBy: item.ObsoletedBy, Effects: item.Effects})
		seen[item.ID] = true
	}
}

func runtimeProductionHasEffect(production rules.RuntimeProduction, kind string) bool {
	for _, effect := range production.Effects {
		if effect.Kind == kind {
			return true
		}
	}
	return false
}

func productionEnabledBeforeAge(production rules.RuntimeProduction, runtime rules.RuntimeRules, startAge rules.RuntimeAgeDefinition) bool {
	for _, prerequisite := range production.Prerequisites {
		advance, ok := runtime.Advance(prerequisite)
		if !ok || advance.AgeID == "" {
			continue
		}
		age, ok := runtime.Age(advance.AgeID)
		if ok && age.Index < startAge.Index {
			return true
		}
	}
	return false
}

func queueProduction(state *State, actor string, payload QueueProductionPayload, runtime *rules.RuntimeRules) error {
	return queueProductionPrepared(state, actor, payload, runtime, nil)
}
func queueProductionPrepared(state *State, actor string, payload QueueProductionPayload, runtime *rules.RuntimeRules, build *playerUnitBuildFacts) error {
	city, ok := cityByID(*state, payload.CityID)
	if !ok || city.OwnerID != actor {
		return errors.New("city is not owned by actor")
	}
	item, err := validateProductionAppendPrepared(*state, actor, *city, payload.Item, runtime, build)
	if err != nil {
		return err
	}
	identified, err := identifiedQueue(*city)
	if err != nil {
		return err
	}
	identified.Queue = append(identified.Queue, item)
	identified, err = identifiedQueue(identified)
	if err != nil {
		return err
	}
	*city = identified
	return nil
}

// validateProductionAppend is shared by execution and read-only inspection. It
// allocates no queue identities, consumes no sources and never mutates state.
func validateProductionAppend(state State, actor string, city City, item ProductionItem, runtime *rules.RuntimeRules) (ProductionItem, error) {
	return validateProductionAppendPrepared(state, actor, city, item, runtime, nil)
}
func validateProductionAppendPrepared(state State, actor string, city City, item ProductionItem, runtime *rules.RuntimeRules, build *playerUnitBuildFacts) (ProductionItem, error) {
	if item.EntryID != "" {
		return ProductionItem{}, productionFailure("queue_identity", "production append identity is invalid")
	}
	if len(city.Queue) >= MaxProductionQueueEntries {
		return ProductionItem{}, productionFailure("queue_capacity", "production queue is full")
	}
	if err := productionEligibilityPrepared(state, actor, city, &item, runtime, build); err != nil {
		var failure *ProductionError
		if errors.As(err, &failure) {
			return ProductionItem{}, err
		}
		return ProductionItem{}, &ProductionError{Code: "production_prerequisite", Detail: err}
	}
	return item, nil
}

func productionEligibility(state State, actor string, city City, input *ProductionItem, runtime *rules.RuntimeRules) error {
	return productionEligibilityPrepared(state, actor, city, input, runtime, nil)
}
func productionEligibilityPrepared(state State, actor string, city City, input *ProductionItem, runtime *rules.RuntimeRules, build *playerUnitBuildFacts) error {
	payload := QueueProductionPayload{Item: *input}
	if runtime != nil {
		canonical, err := canonicalProductionItem(runtime, payload.Item.ID)
		if err != nil {
			return err
		}
		if payload.Item.Kind != "" && payload.Item.Kind != canonical.Kind {
			return productionFailure("queue_shape", "production kind does not match rules")
		}
		payload.Item = canonical
	}
	if err := validateProductionItem(payload.Item); err != nil {
		return err
	}
	payload.Item = applyRuntimeProductionDefaults(payload.Item, runtime)
	if err := validateProductionItem(payload.Item); err != nil {
		return err
	}
	if runtime != nil && runtime.UnitBuildPolicyVersion == rules.OriginalUnitBuildPolicyVersion && payload.Item.Kind == ProductionUnit {
		if build == nil {
			build = preparePlayerUnitBuildFacts(state, runtime, actor)
		}
		if build == nil || !build.known {
			return productionFailure("player_unit_build_unknown", "native player build facts unavailable")
		}
		definition, known := runtime.Unit(payload.Item.ID)
		if !known {
			return productionFailure("player_unit_build", "native unit record unavailable")
		}
		decision := build.decide(definition)
		if !decision.Known {
			return productionFailure("player_unit_build_unknown", "native player unit build facts unavailable")
		}
		if !decision.CanBuild {
			return productionFailure("player_unit_build", "native player unit build prerequisites not met")
		}
	}
	if err := requireProductionUnlock(state, city, payload.Item, runtime); err != nil {
		return err
	}
	if productionRemovesPopulation(payload.Item, runtime) && city.Population <= 1 {
		return errors.New("city population is insufficient")
	}
	if payload.Item.Kind == ProductionUnit && (anyActiveWonderEffect(state, EffectFreeSlaves) || anyActiveWonderEffect(state, EffectProhibitSlavers)) && productionHasFreeSlavesBlockedEffect(payload.Item, runtime) {
		return errors.New("production prerequisite: global slavery prohibition")
	}
	if payload.Item.Kind == ProductionUnit && productionGovernmentMismatch(state, actor, payload.Item, runtime) {
		return errors.New("production prerequisite: government mismatch")
	}
	if payload.Item.Kind == ProductionUnit && !productionCityGoodSatisfied(state, city, payload.Item, runtime) {
		return errors.New("production prerequisite: required city good unavailable")
	}
	if payload.Item.Kind == ProductionUnit && productionHasRuntimeUnitEffect(payload.Item, runtime, EffectHasPopAndCanBuild) {
		return errors.New("production prerequisite: special population unit is not city-buildable")
	}
	if payload.Item.Kind == ProductionUnit && productionHasNuclearAttackEffect(payload.Item, runtime) && NuclearAttacksEliminated(state, actor) {
		return errors.New("production prerequisite: nuclear units eliminated")
	}
	if payload.Item.Kind == ProductionUnit && productionHasSlaverEffect(payload.Item, runtime) && playerHasUnitEffect(state, actor, EffectNoSlaves) {
		return errors.New("production prerequisite: incompatible no-slaves unit")
	}
	if payload.Item.Kind == ProductionUnit && productionHasNoSlavesEffect(payload.Item, runtime) && playerHasSlaverUnit(state, actor) {
		return errors.New("production prerequisite: incompatible slaver unit")
	}
	if payload.Item.Kind == ProductionUnit && productionHasCreateParkEffect(payload.Item, runtime) && !anyActiveWonderEffect(state, EffectEnableParkRangers) {
		return errors.New("production prerequisite: park rangers not enabled")
	}
	if payload.Item.Kind == ProductionBuilding && productionHasNuclearPlantEffect(payload.Item) && anyActiveWonderEffect(state, EffectEliminateNukes) {
		return errors.New("production prerequisite: nuclear plants eliminated")
	}
	if payload.Item.Kind == ProductionBuilding && cityHasBuilding(city, payload.Item.ID) {
		return errors.New("building already exists")
	}
	if payload.Item.Kind == ProductionWonder && runtime != nil && (runtime.Bloodlust || runtime.NetworkGame) && hasEffect(payload.Item.Effects, EffectStartGaiaController) {
		return errors.New("production prerequisite: Gaia Controller is disabled by game settings")
	}
	if payload.Item.Kind == ProductionWonder && wonderExists(state, payload.Item.ID) {
		return errors.New("wonder already exists")
	}
	for _, item := range city.Queue {
		if item.ID == payload.Item.ID && payload.Item.Kind != ProductionUnit {
			return errors.New("production item already queued")
		}
	}
	*input = payload.Item
	return nil
}

func productionGovernmentMismatch(state State, actor string, item ProductionItem, runtime *rules.RuntimeRules) bool {
	if item.Kind != ProductionUnit || runtime == nil {
		return false
	}
	unit, ok := runtime.Unit(item.ID)
	if !ok || len(unitRequiredGovernmentIDs(unit)) == 0 {
		return false
	}
	nationID := nationForPlayer(state, actor)
	nation := nationForID(&state, nationID)
	return nation == nil || !containsString(unitRequiredGovernmentIDs(unit), nation.GovernmentID)
}

func productionCityGoodSatisfied(state State, city City, item ProductionItem, runtime *rules.RuntimeRules) bool {
	if item.Kind != ProductionUnit || runtime == nil {
		return true
	}
	unit, ok := runtime.Unit(item.ID)
	if !ok || unit.NeedsCityGoodID == "" {
		return true
	}
	return containsString(cityAvailableGoods(state, city), unit.NeedsCityGoodID)
}

func cityAvailableGoods(state State, city City) []string {
	goods := append([]string(nil), city.Goods...)
	seen := make(map[string]bool, len(goods))
	for _, good := range goods {
		seen[good] = true
	}
	for _, route := range state.TradeRoutes {
		if route.DestinationCityID != city.ID {
			continue
		}
		goodID := route.GoodID
		if goodID == "" {
			if source, ok := cityByID(state, route.SourceCityID); ok {
				goodID = tradeRouteGoodID(*source, city)
			}
		}
		if goodID != "" && !seen[goodID] {
			seen[goodID] = true
			goods = append(goods, goodID)
		}
	}
	sort.Strings(goods)
	return goods
}

func productionHasCreateParkEffect(item ProductionItem, runtime *rules.RuntimeRules) bool {
	if item.Kind != ProductionUnit || runtime == nil {
		return hasEffect(item.Effects, EffectSpecialCreatePark)
	}
	unit, ok := runtime.Unit(item.ID)
	if !ok {
		return hasEffect(item.Effects, EffectSpecialCreatePark)
	}
	for _, effect := range unit.Effects {
		if effect.Kind == EffectSpecialCreatePark {
			return true
		}
	}
	return false
}

func productionHasNuclearPlantEffect(item ProductionItem) bool {
	return item.Kind == ProductionBuilding && hasEffect(item.Effects, EffectNuclearPlant)
}

func productionHasRuntimeUnitEffect(item ProductionItem, runtime *rules.RuntimeRules, effectKind string) bool {
	if item.Kind != ProductionUnit || runtime == nil {
		return hasEffect(item.Effects, effectKind)
	}
	unit, ok := runtime.Unit(item.ID)
	if !ok {
		return hasEffect(item.Effects, effectKind)
	}
	return runtimeUnitHasEffect(unit, effectKind)
}

func productionHasNuclearAttackEffect(item ProductionItem, runtime *rules.RuntimeRules) bool {
	if item.Kind != ProductionUnit || runtime == nil {
		return hasEffect(item.Effects, EffectNuclearAttack)
	}
	unit, ok := runtime.Unit(item.ID)
	if !ok {
		return hasEffect(item.Effects, EffectNuclearAttack)
	}
	return runtimeUnitHasEffect(unit, EffectNuclearAttack)
}

func productionHasFreeSlavesBlockedEffect(item ProductionItem, runtime *rules.RuntimeRules) bool {
	if item.Kind != ProductionUnit || runtime == nil {
		return effectsContainFreeSlavesBlocked(item.Effects)
	}
	unit, ok := runtime.Unit(item.ID)
	if !ok {
		return effectsContainFreeSlavesBlocked(item.Effects)
	}
	for _, effect := range unit.Effects {
		if effect.Kind == EffectSpecialSlaveRaid || effect.Kind == EffectSpecialSettlerSlaveRaid || effect.Kind == EffectSpecialSlaveUprising {
			return true
		}
	}
	return false
}

func productionHasSlaverEffect(item ProductionItem, runtime *rules.RuntimeRules) bool {
	if item.Kind != ProductionUnit || runtime == nil {
		return effectsContainSlavery(item.Effects)
	}
	unit, ok := runtime.Unit(item.ID)
	if !ok {
		return effectsContainSlavery(item.Effects)
	}
	for _, effect := range unit.Effects {
		if effect.Kind == EffectSpecialSlaveRaid || effect.Kind == EffectSpecialSettlerSlaveRaid {
			return true
		}
	}
	return false
}

func productionHasNoSlavesEffect(item ProductionItem, runtime *rules.RuntimeRules) bool {
	if item.Kind != ProductionUnit || runtime == nil {
		return hasEffect(item.Effects, EffectNoSlaves)
	}
	unit, ok := runtime.Unit(item.ID)
	if !ok {
		return hasEffect(item.Effects, EffectNoSlaves)
	}
	return runtimeUnitHasEffect(unit, EffectNoSlaves)
}

func playerHasNationEffect(state State, playerID, effectKind string) bool {
	nation := nationForID(&state, nationForPlayer(state, playerID))
	return nation != nil && hasEffect(nation.Effects, effectKind)
}

func playerHasUnitEffect(state State, ownerID, effectKind string) bool {
	for _, unit := range state.Units {
		if unit.OwnerID == ownerID && hasEffect(unit.Effects, effectKind) {
			return true
		}
	}
	return false
}

func playerHasSlaverUnit(state State, ownerID string) bool {
	for _, unit := range state.Units {
		if unit.OwnerID == ownerID && unitHasSlaveryEffect(unit) {
			return true
		}
	}
	return false
}

func effectsContainSlavery(effects []Effect) bool {
	for _, effect := range effects {
		if effect.Kind == EffectSpecialSlaveRaid || effect.Kind == EffectSpecialSettlerSlaveRaid {
			return true
		}
	}
	return false
}

func effectsContainFreeSlavesBlocked(effects []Effect) bool {
	for _, effect := range effects {
		if effect.Kind == EffectSpecialSlaveRaid || effect.Kind == EffectSpecialSettlerSlaveRaid || effect.Kind == EffectSpecialSlaveUprising {
			return true
		}
	}
	return false
}

func productionRemovesPopulation(item ProductionItem, runtime *rules.RuntimeRules) bool {
	if item.Kind != ProductionUnit || runtime == nil {
		return hasEffect(item.Effects, EffectBuildingRemovesPopulation)
	}
	unit, ok := runtime.Unit(item.ID)
	if !ok {
		return hasEffect(item.Effects, EffectBuildingRemovesPopulation)
	}
	for _, effect := range unit.Effects {
		if effect.Kind == EffectBuildingRemovesPopulation {
			return true
		}
	}
	return false
}

func applyRuntimeProductionDefaults(item ProductionItem, runtime *rules.RuntimeRules) ProductionItem {
	if runtime == nil {
		return item
	}
	if production, ok := runtime.ProductionDefinition(item.ID); ok {
		if production.Cost > 0 {
			item.Cost = production.Cost
		}
		if production.Upkeep > 0 {
			item.Upkeep = production.Upkeep
		}
		if item.Prerequisite == "" && len(production.Prerequisites) > 0 {
			item.Prerequisite = production.Prerequisites[0]
		}
		if item.ObsoletedBy == "" && len(production.ObsoleteBy) > 0 {
			item.ObsoletedBy = production.ObsoleteBy[0]
		}
		if len(production.Effects) > 0 {
			item.Effects = runtimeProductionEffects(production)
		}
	}
	if item.Kind != ProductionUnit {
		return item
	}
	unit, ok := runtime.Unit(item.ID)
	if !ok {
		return item
	}
	if unit.ProductionCost > 0 {
		item.Cost = unit.ProductionCost
	}
	if unit.Upkeep > 0 {
		item.Upkeep = unit.Upkeep
	}
	if item.Prerequisite == "" && len(unit.Prerequisites) > 0 {
		item.Prerequisite = unit.Prerequisites[0]
	}
	if item.ObsoletedBy == "" && len(unit.ObsoleteBy) > 0 {
		item.ObsoletedBy = unit.ObsoleteBy[0]
	}
	return item
}

func cancelProduction(state *State, actor string, payload CancelProductionPayload, runtime *rules.RuntimeRules) error {
	city, ok := cityByID(*state, payload.CityID)
	if !ok || city.OwnerID != actor || (payload.ItemID == "") == (payload.EntryID == "") {
		return errors.New("production cancellation is invalid")
	}
	identified, err := identifiedQueue(*city)
	if err != nil {
		return err
	}
	selected := -1
	for index, item := range identified.Queue {
		if payload.EntryID != "" && item.EntryID == payload.EntryID || payload.ItemID != "" && item.ID == payload.ItemID {
			if selected >= 0 {
				return errors.New("production content identity is ambiguous; use entry_id")
			}
			selected = index
		}
	}
	if selected < 0 {
		return errors.New("production item is not queued")
	}
	if selected == 0 && identified.PaidRush != nil {
		return productionFailure("paid_front", "paid production front cannot be removed")
	}
	identified.Queue = append(identified.Queue[:selected], identified.Queue[selected+1:]...)
	// The unselected policy resets stock on actual head removal only.
	if selected == 0 && !sourceProductionQueuePolicy(runtime) {
		identified.StoredProduction = 0
	}
	*city = identified
	return nil
}

func rushBuyProduction(state *State, actor string, payload RushBuyPayload, runtime *rules.RuntimeRules) error {
	city, ok := cityByID(*state, payload.CityID)
	if !ok || city.OwnerID != actor || len(city.Queue) == 0 {
		return errors.New("production item is not owned by actor")
	}
	if runtime != nil && runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion {
		return payNativeSourceBuyFront(state, actor, city, runtime)
	}
	nation := nationForID(state, nationForPlayer(*state, actor))
	if nation == nil {
		return errors.New("production item is not owned by actor")
	}
	if city.PaidRush != nil {
		return errors.New("production front is already paid")
	}
	identified := *city
	var err error
	if ownerProductionCadence(runtime) {
		identified, err = identifiedQueue(*city)
	}
	if err != nil {
		return err
	}
	item := identified.Queue[0]
	item.Cost, err = checkedDifficultyProductionCost(*state, actor, item, runtime)
	if err != nil {
		return err
	}
	if item.Kind != ProductionUnit && item.Kind != ProductionBuilding && item.Kind != ProductionWonder {
		return errors.New("production item cannot be rushed")
	}
	cost := rushBuyCost(*city, item, rushBuyTypeCoefficient(*state, actor, item, runtime))
	if cost < 1 || nation.Gold < cost {
		return errors.New("insufficient gold for rush buy")
	}
	if ownerProductionCadence(runtime) {
		if city.PaidRush != nil || item.EntryID == "" {
			return errors.New("production purchase is already paid or unavailable")
		}
		nation.Gold -= cost
		city.PaidRush = &PaidRushPurchase{Version: rules.OwnerProductionCadenceVersion, OwnerID: actor, EntryID: item.EntryID, ProductionID: item.ID, Kind: item.Kind, Gold: cost, ProductionCost: item.Cost, PaidTurn: state.Phase.Turn}
		return nil
	}
	nation.Gold -= cost
	if ownerProductionCadence(runtime) {
		*city = identified
		city.PaidRush = &PaidRushPurchase{Version: rules.OwnerProductionCadenceVersion, OwnerID: actor, EntryID: item.EntryID, ProductionID: item.ID, Kind: item.Kind, Gold: cost, ProductionCost: item.Cost, PaidTurn: state.Phase.Turn}
		return nil
	}
	city.StoredProduction = item.Cost
	return nil
}

func rushBuyCost(city City, item ProductionItem, typeCoefficient float64) int {
	remaining := item.Cost - city.StoredProduction
	if remaining <= 0 {
		return 0
	}
	if item.Cost < 1 {
		return remaining
	}
	if typeCoefficient <= 0 {
		typeCoefficient = 1
	}
	percentRemaining := float64(remaining) / float64(item.Cost)
	return int(typeCoefficient * (1 + percentRemaining) * float64(remaining))
}

func rushBuyTypeCoefficient(state State, actor string, item ProductionItem, runtime *rules.RuntimeRules) float64 {
	if runtime == nil {
		return 1
	}
	nationID := nationForPlayer(state, actor)
	if nationID == "" {
		return 1
	}
	governmentID := ""
	for _, nation := range state.Nations {
		if nation.ID == nationID {
			governmentID = nation.GovernmentID
			break
		}
	}
	if governmentID == "" {
		return 1
	}
	government, ok := runtime.Government(governmentID)
	if !ok {
		return 1
	}
	switch item.Kind {
	case ProductionUnit:
		return positiveRushBuyCoefficient(government.UnitRushModifier)
	case ProductionBuilding:
		return positiveRushBuyCoefficient(government.BuildingRushModifier)
	case ProductionWonder:
		return positiveRushBuyCoefficient(government.WonderRushModifier)
	default:
		return positiveRushBuyCoefficient(government.EndGameRushModifier)
	}
}

func positiveRushBuyCoefficient(value float64) float64 {
	if value <= 0 {
		return 1
	}
	return value
}

// RecalculateRound applies the city pipeline once for the current resolved turn.
// It has no external authority: callers persist the returned canonical state through the aggregate.
func RecalculateRound(state State) (State, error) {
	return recalculateRoundForCompletedTurn(state, state.Phase.Turn)
}

func recalculateRoundForCompletedTurn(state State, completedTurn int) (State, error) {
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
	var legacyGoods *legacyCityGoods
	sourceCollection := sourceCityCollectionSelected(runtime)
	if annual == nil && !sourceCollection {
		legacyGoods = prepareLegacyCityGoods(next)
	}
	for _, cityID := range cityOrder {
		city, ok := cityByID(next, cityID)
		if !ok {
			continue
		}
		if annual != nil {
			city.Goods = annual.cityGoods(city.TileID)
		} else if !sourceCollection {
			if legacyGoods != nil {
				city.Goods = legacyGoods.goods(next, city.TileID)
			} else {
				city.Goods = cityGoodsInRadius(next, city.TileID)
			}
		}
		if !ownerProductionCadence(runtime) {
			if err := beginCityProduction(&next, cityID, runtime, annual); err != nil {
				return State{}, err
			}
		}
		city, ok = cityByID(next, cityID)
		if !ok {
			continue
		}
		if runtime != nil && runtime.NativeEconomy != nil {
			if err := advanceNativeCityEconomy(&next, city, runtime, annual); err != nil {
				return State{}, err
			}
			continue
		}
		economy, err := cityEconomicYieldWithRuntime(next, *city, runtime)
		if err != nil {
			return State{}, err
		}
		city.Yields = economy.yield
		if sourceCollection {
			city.Goods = economy.collectedGoods
		}
		if economy.franchiseLoss > 0 {
			addFranchiseProduction(&next, economy.franchiseOwnerID, economy.franchiseLoss)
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

func updateNationMaxCityCounts(state *State) {
	if state == nil {
		return
	}
	counts := make(map[string]int, len(state.Nations))
	for _, city := range state.Cities {
		counts[nationForPlayer(*state, city.OwnerID)]++
	}
	for index := range state.Nations {
		if count := counts[state.Nations[index].ID]; count > state.Nations[index].MaxCityCount {
			state.Nations[index].MaxCityCount = count
		}
	}
}

func applyReadinessSupportTax(state *State, runtime *rules.RuntimeRules, sourceOrders ...[]string) {
	if state == nil {
		return
	}
	cityOrder := cityIDs(state.Cities)
	if len(sourceOrders) > 0 {
		cityOrder = sourceOrders[0]
	} else {
		sort.Strings(cityOrder)
	}
	applyReadinessSupportTaxOrdered(state, runtime, cityOrder, "")
}
func applyReadinessSupportTaxOrdered(state *State, runtime *rules.RuntimeRules, cityOrder []string, actor string) {
	for nationIndex := range state.Nations {
		nation := &state.Nations[nationIndex]
		if actor != "" && nation.ID != nationForPlayer(*state, actor) {
			continue
		}
		ownerIDs := playerIDsForNation(*state, nation.ID)
		if len(ownerIDs) == 0 {
			continue
		}
		totalProduction := 0
		hasCity := false
		ownedCityIDs := make([]string, 0, len(cityOrder))
		for _, cityID := range cityOrder {
			city, ok := cityByID(*state, cityID)
			if !ok || !ownerIDs[city.OwnerID] {
				continue
			}
			hasCity = true
			if city.Yields.Production <= 0 {
				continue
			}
			ownedCityIDs = append(ownedCityIDs, cityID)
			totalProduction += city.Yields.Production
		}
		if totalProduction <= 0 || len(ownedCityIDs) == 0 {
			// Player::BeginTurnProduction exempts civilizations only until their
			// first city. Losing every city does not restore that exemption.
			if hasCity || nation.MaxCityCount > 0 {
				killReadinessOverBudgetUnits(state, *nation, ownerIDs, runtime, nation.FranchiseProduction)
			}
			continue
		}
		cost := readinessSupportCost(*state, *nation, ownerIDs, runtime)
		if cost <= 0 {
			continue
		}
		if budget := totalProduction + nation.FranchiseProduction; cost > budget {
			killReadinessOverBudgetUnits(state, *nation, ownerIDs, runtime, budget)
			cost = readinessSupportCost(*state, *nation, ownerIDs, runtime)
		}
		cost -= nation.FranchiseProduction
		if cost <= 0 {
			continue
		}
		if cost > totalProduction {
			cost = totalProduction
		}
		percent := float64(cost) / float64(totalProduction)
		paidTotal := 0
		for index, cityID := range ownedCityIDs {
			city, ok := cityByID(*state, cityID)
			if !ok {
				continue
			}
			paid := readinessProductionShare(city.Yields.Production, cost-paidTotal, percent, index == len(ownedCityIDs)-1)
			city.Yields.Production -= paid
			paidTotal += paid
		}
	}
}

func playerIDsForNation(state State, nationID string) map[string]bool {
	ids := make(map[string]bool)
	for _, player := range state.Players {
		if player.NationID == nationID {
			ids[player.ID] = true
		}
	}
	return ids
}

func readinessSupportCost(state State, nation Nation, ownerIDs map[string]bool, runtime *rules.RuntimeRules) int {
	total := 0.0
	for _, candidate := range readinessSupportCandidates(state, nation, ownerIDs, runtime) {
		total += candidate.cost
	}
	return readinessRoundedCost(total)
}

func readinessRoundedCost(cost float64) int {
	if cost <= 0 {
		return 0
	}
	return int(cost + 0.0000001)
}

type readinessSupportCandidate struct {
	unitID string
	cost   float64
}

func readinessSupportCandidates(state State, nation Nation, ownerIDs map[string]bool, runtime *rules.RuntimeRules) []readinessSupportCandidate {
	government, hasGovernment := readinessGovernment(nation, runtime)
	reduction := readinessCostReduction(state, ownerIDs)
	candidates := make([]readinessSupportCandidate, 0)
	for _, unit := range state.Units {
		if !ownerIDs[unit.OwnerID] || unit.ShieldHunger <= 0 || unit.NeedsNoSupport || unit.IsProfessional {
			continue
		}
		cost := readinessSupportCostForUnit(unit, nation, government, hasGovernment, reduction)
		if cost > 0 {
			candidates = append(candidates, readinessSupportCandidate{unitID: unit.ID, cost: cost})
		}
	}
	return candidates
}

func readinessSupportCostForUnit(unit Unit, nation Nation, government rules.RuntimeGovernmentDefinition, hasGovernment bool, reduction int) float64 {
	unitCost := float64(unit.ShieldHunger)
	if unit.IsSpecialForces {
		unitCost *= government.ReadyWarCoef
	} else {
		unitCost *= readinessSupportModifier(nation.Readiness, government, hasGovernment)
	}
	if hasGovernment {
		unitCost *= government.SupportCoef
	}
	if reduction > 0 {
		if reduction >= 100 {
			unitCost = 0
		} else {
			unitCost -= unitCost * float64(reduction) / 100.0
		}
	}
	if unitCost <= 0 {
		return 0
	}
	return unitCost
}

func killReadinessOverBudgetUnits(state *State, nation Nation, ownerIDs map[string]bool, runtime *rules.RuntimeRules, budget int) {
	candidates := readinessSupportCandidates(*state, nation, ownerIDs, runtime)
	if len(candidates) == 0 {
		return
	}
	total := 0.0
	for _, candidate := range candidates {
		total += candidate.cost
	}
	if readinessRoundedCost(total) <= budget {
		return
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].cost == candidates[j].cost {
			return candidates[i].unitID < candidates[j].unitID
		}
		return candidates[i].cost > candidates[j].cost
	})
	for _, candidate := range candidates {
		if readinessRoundedCost(total) <= budget {
			break
		}
		removeUnitAndCargo(state, candidate.unitID)
		total -= candidate.cost
	}
}

func readinessGovernment(nation Nation, runtime *rules.RuntimeRules) (rules.RuntimeGovernmentDefinition, bool) {
	if runtime == nil || nation.GovernmentID == "" {
		return rules.RuntimeGovernmentDefinition{SupportCoef: 1, ReadyPeaceCoef: 1, ReadyAlertCoef: 1, ReadyWarCoef: 1}, false
	}
	government, ok := runtime.Government(nation.GovernmentID)
	if !ok {
		return rules.RuntimeGovernmentDefinition{SupportCoef: 1, ReadyPeaceCoef: 1, ReadyAlertCoef: 1, ReadyWarCoef: 1}, false
	}
	return government, true
}

func readinessSupportModifier(readiness string, government rules.RuntimeGovernmentDefinition, hasGovernment bool) float64 {
	if !hasGovernment {
		return 1
	}
	switch strings.ToLower(readiness) {
	case "peace":
		return government.ReadyPeaceCoef
	case "alert":
		return government.ReadyAlertCoef
	case "war", "":
		return government.ReadyWarCoef
	default:
		return government.ReadyWarCoef
	}
}

func readinessCostReduction(state State, ownerIDs map[string]bool) int {
	reduction := 0
	for playerID := range ownerIDs {
		reduction += ownerWonderEffectSum(state, playerID, EffectReduceReadinessCost)
	}
	if reduction > 100 {
		return 100
	}
	return reduction
}

func resetFranchiseProduction(state *State) {
	for index := range state.Nations {
		state.Nations[index].FranchiseProduction = 0
	}
}

func addFranchiseProduction(state *State, playerID string, amount int) {
	if amount <= 0 {
		return
	}
	nationID := nationForPlayer(*state, playerID)
	if nationID == "" {
		return
	}
	for index := range state.Nations {
		if state.Nations[index].ID == nationID {
			state.Nations[index].FranchiseProduction += amount
			return
		}
	}
}

func cityPollutionEnabled(runtime *rules.RuntimeRules) bool {
	return runtime != nil && len(runtime.PollutionTriggers) > 0
}

func runtimePollutionModel(runtime *rules.RuntimeRules) rules.RuntimePollutionModel {
	if runtime == nil || runtime.PollutionModel == nil {
		return rules.RuntimePollutionModel{}
	}
	return *runtime.PollutionModel
}

func applyCityPollution(state *State, city City, model rules.RuntimePollutionModel, runtime *rules.RuntimeRules) {
	pollution := cityPollution(*state, city, model, runtime)
	for index := range state.Tiles {
		if state.Tiles[index].ID == city.TileID {
			state.Tiles[index].Pollution = pollution
			return
		}
	}
}

func cityPollution(state State, city City, model rules.RuntimePollutionModel, runtime *rules.RuntimeRules) int {
	if runtime != nil && runtime.PollutionDisabled {
		return 0
	}
	basePopulationPollution := cityPollutionBucket(positivePopulation(city.Population), model.PopulationStart, model.PopulationRatio)
	baseProductionPollution := cityPollutionBucket(city.Yields.Production, model.ProductionStart, model.ProductionRatio)
	pollutionPercent := 0
	populationPercent := 0
	productionPercent := 0
	flatPollution := 0
	for _, effect := range cityEffects(state, city) {
		switch effect.Kind {
		case EffectPollutionPercent:
			pollutionPercent += effect.Value
		case EffectPollutionPopulationPercent:
			populationPercent += effect.Value
		case EffectPollutionProductionPercent:
			productionPercent += effect.Value
		case EffectPollution:
			flatPollution += effect.Value
		}
	}
	advancePopulationPercent, advanceProductionPercent := advancePollutionModifiers(state, city, runtime)
	populationPercent += advancePopulationPercent
	productionPercent += advanceProductionPercent
	basePopulationPollution += signedPercentDelta(basePopulationPollution, pollutionPercent)
	baseProductionPollution += signedPercentDelta(baseProductionPollution, pollutionPercent)
	if basePopulationPollution < 0 {
		basePopulationPollution = 0
	}
	if baseProductionPollution < 0 {
		baseProductionPollution = 0
	}
	populationPollution := basePopulationPollution + signedPercentDelta(basePopulationPollution, populationPercent)
	productionPollution := baseProductionPollution + signedPercentDelta(baseProductionPollution, productionPercent)
	if populationPollution < 0 {
		populationPollution = 0
	}
	if productionPollution < 0 {
		productionPollution = 0
	}
	total := populationPollution + productionPollution + flatPollution
	if total < 0 {
		return 0
	}
	return total
}

func advancePollutionModifiers(state State, city City, runtime *rules.RuntimeRules) (int, int) {
	if runtime == nil {
		return 0, 0
	}
	nationID := nationForPlayer(state, city.OwnerID)
	if nationID == "" {
		return 0, 0
	}
	populationPercent, productionPercent := 0, 0
	for _, nation := range state.Nations {
		if nation.ID != nationID {
			continue
		}
		for _, advanceID := range nation.Advances {
			advance, ok := runtime.Advance(advanceID)
			if !ok {
				continue
			}
			populationPercent += advance.PollutionSizeModifier
			productionPercent += advance.PollutionProductionModifier
		}
		break
	}
	return populationPercent, productionPercent
}

func cityPollutionBucket(value, start, ratio int) int {
	if start <= 0 && ratio <= 0 {
		return value
	}
	bucket := value - start
	if bucket < 0 {
		return 0
	}
	if ratio <= 0 {
		ratio = 1
	}
	return bucket * ratio
}

func signedPercentDelta(value, percent int) int {
	if value == 0 || percent == 0 {
		return 0
	}
	return value * percent / 100
}

func advanceCityFood(city *City, maxPopulation int, starvationProtection int, foodVatPercent int) {
	advanceCityFoodWithConsumption(city, maxPopulation, starvationProtection, foodVatPercent, cityFoodConsumption(city.Population))
}

func advanceCityFoodWithConsumption(city *City, maxPopulation int, starvationProtection int, foodVatPercent int, consumption int) {
	advanceCityFoodWithGrowthCoefficient(city, maxPopulation, starvationProtection, foodVatPercent, consumption, 100, 100)
}

func advanceCityFoodWithRuntime(city *City, runtime *rules.RuntimeRules, maxPopulation int, starvationProtection int, foodVatPercent int, consumption int) {
	advanceCityFoodWithGrowthCoefficient(city, maxPopulation, starvationProtection, foodVatPercent, consumption, cityGrowthCoefficientBase(runtime), cityGrowthCoefficientPercent(*city, runtime))
}

func advanceCityFoodWithGrowthCoefficient(city *City, maxPopulation int, starvationProtection int, foodVatPercent int, consumption int, growthCoefficientBase int, growthCoefficientPercent int) {
	advanceCityFoodWithPopulationEvents(city, maxPopulation, starvationProtection, foodVatPercent, consumption, growthCoefficientBase, growthCoefficientPercent, nil)
}
func advanceObservedCityFood(state *State, city *City, runtime *rules.RuntimeRules, maxPopulation, starvationProtection, foodVatPercent, consumption int) {
	if !observesAIOwner(state, city.OwnerID) {
		advanceCityFoodWithRuntime(city, runtime, maxPopulation, starvationProtection, foodVatPercent, consumption)
		return
	}
	advanceCityFoodWithPopulationEvents(city, maxPopulation, starvationProtection, foodVatPercent, consumption, cityGrowthCoefficientBase(runtime), cityGrowthCoefficientPercent(*city, runtime), func(previous int) { recordAICityPopulation(state, *city, previous) })
}
func advanceCityFoodWithPopulationEvents(city *City, maxPopulation int, starvationProtection int, foodVatPercent int, consumption int, growthCoefficientBase int, growthCoefficientPercent int, onChange func(int)) {
	if city.Population < 1 {
		previous := city.Population
		city.Population = 1
		if onChange != nil {
			onChange(previous)
		}
	}
	if consumption < 0 {
		consumption = 0
	}
	if foodVatPercent > 0 {
		consumption -= consumption * foodVatPercent / 100
		if consumption < 0 {
			consumption = 0
		}
	}
	surplus := city.Yields.Food - consumption
	city.StoredFood += surplus
	if city.StoredFood < 0 {
		if starvationProtection > 0 {
			city.StarvationTurns++
			if city.StarvationTurns <= starvationProtection {
				city.StoredFood = 0
				return
			}
		}
		if city.Population > 1 {
			previous := city.Population
			city.Population--
			if onChange != nil {
				onChange(previous)
			}
		}
		city.StoredFood = 0
		return
	}
	city.StarvationTurns = 0
	for city.StoredFood >= cityFoodGrowthThresholdWithCoefficient(city.Population, growthCoefficientBase, growthCoefficientPercent) {
		if maxPopulation > 0 && city.Population >= maxPopulation {
			return
		}
		city.StoredFood -= cityFoodGrowthThresholdWithCoefficient(city.Population, growthCoefficientBase, growthCoefficientPercent)
		previous := city.Population
		city.Population++
		if onChange != nil {
			onChange(previous)
		}
	}
}

func foodVatPercent(state State, city City) int {
	percent := 0
	for _, effect := range city.Effects {
		if effect.Kind == EffectFoodVatPercent && effect.Value > percent {
			percent = effect.Value
		}
	}
	for _, building := range city.Buildings {
		if isObsoleteForPlayer(state, city.OwnerID, city.Obsolete, building.ObsoletedBy) {
			continue
		}
		for _, effect := range building.Effects {
			if effect.Kind == EffectFoodVatPercent && effect.Value > percent {
				percent = effect.Value
			}
		}
	}
	if percent > 100 {
		return 100
	}
	return percent
}

func cityHappiness(state State, city City) int {
	happiness := retailBaseContentment
	if difficulty := stateDifficulty(state); difficulty != nil {
		happiness = difficulty.BaseContentment
	}
	for _, effect := range cityEffects(state, city) {
		if effect.Kind != EffectHappiness {
			continue
		}
		if effect.ID == "base" {
			happiness = effect.Value
			continue
		}
		happiness += effect.Value
	}
	happiness += city.Specialists["POP_ENTERTAINER"] * 2
	if martial := martialLawHappiness(state, city, happiness); martial > happiness {
		happiness = martial
	}
	happiness += socialSliderHappinessDelta(state, city)
	happiness += peaceMovementHappinessAdjustment(state, city)
	happiness -= pollutionUnhappinessPenalty(state, city)
	happiness -= tooManyCitiesHappinessPenalty(state, city)
	happiness -= empireDistanceHappinessPenalty(state, city)
	happiness += city.ConquestDistress
	if cityHasTemporaryFullHappiness(city) && happiness < 100 {
		return 100
	}
	return happiness
}

func applyCityRiotState(state *State, city *City) {
	if state == nil || city == nil {
		return
	}
	city.Rioting = false
	if city.Happiness <= 0 || city.Happiness >= retailRiotLevel {
		return
	}
	chancePerPoint := float64(retailRiotChancePerPoint)
	if difficulty := stateDifficulty(*state); difficulty != nil {
		chancePerPoint = difficulty.RiotChance
	}
	chance := int(math.Ceil(float64(retailRiotLevel-city.Happiness) * chancePerPoint))
	if chance > 100 {
		chance = 100
	}
	if nextRiotRoll(state) >= chance {
		return
	}
	city.Rioting = true
	city.Yields.Production = 0
	city.Yields.Gold = 0
	city.Yields.Science = 0
}

func nextRiotRoll(state *State) int {
	if state.RetailRNG != nil {
		return state.RetailRNG.Next(100)
	}
	current := rngValue(*state, RNGDomainRiot)
	next := current*6364136223846793005 + 1
	setRNG(state, RNGDomainRiot, next)
	return int(next % 100)
}

func advanceConquestDistress(city *City, nation Nation) {
	if city == nil || city.ConquestDistress == 0 {
		return
	}
	decayCentis := 0
	for _, effect := range nation.Effects {
		if effect.Kind == EffectConquestDistressDecay && effect.Value > decayCentis {
			decayCentis = effect.Value
		}
	}
	if decayCentis <= 0 {
		return
	}
	if decayCentis >= 100 {
		city.ConquestDistress = 0
		return
	}
	city.ConquestDistress -= city.ConquestDistress * decayCentis / 100
}

func advancePeaceMovement(state *State, runtime *rules.RuntimeRules) error {
	if state == nil {
		return nil
	}
	if runtime != nil && runtime.NativeEconomy != nil && runtime.NativeEconomy.Version == rules.NativeEconomyVersionV2 {
		return advanceNativePlayerPeaceMovement(state, runtime)
	}
	for index := range state.Nations {
		nation := &state.Nations[index]
		if nation.PeaceMovement == nil {
			continue
		}
		government, _ := peaceMovementGovernment(*nation, runtime)
		pm := nation.PeaceMovement
		pm.RawOverseasDefeat = decayedPeaceMovementValue(pm.RawOverseasDefeat, government.OverseasDefeatDecay, pm.UnitsLostOverseas, government.OverseasDefeatCoef)
		pm.RawHomeDefeat = decayedPeaceMovementValue(pm.RawHomeDefeat, government.HomeDefeatDecay, pm.UnitsLostHome, government.HomeDefeatCoef)
		pm.UnitsLostOverseas = 0
		pm.UnitsLostHome = 0
		if *pm == (PeaceMovementState{}) {
			nation.PeaceMovement = nil
		}
	}
	return nil
}

func peaceMovementGovernment(nation Nation, runtime *rules.RuntimeRules) (rules.RuntimeGovernmentDefinition, bool) {
	if runtime == nil || nation.GovernmentID == "" {
		return rules.RuntimeGovernmentDefinition{OverseasDefeatCoef: 1, HomeDefeatCoef: 1}, false
	}
	government, ok := runtime.Government(nation.GovernmentID)
	if !ok {
		return rules.RuntimeGovernmentDefinition{OverseasDefeatCoef: 1, HomeDefeatCoef: 1}, false
	}
	return government, true
}

func decayedPeaceMovementValue(rawCentis int, decay float64, lostUnits int, coefficient float64) int {
	if decay < 0 {
		decay = 0
	}
	if decay > 1 {
		decay = 1
	}
	value := float64(rawCentis)*(1-decay) + float64(lostUnits)*coefficient*100
	if value <= 0 {
		return 0
	}
	return int(math.Round(value))
}

func peaceMovementHappinessAdjustment(state State, city City) int {
	adjustmentCentis := peaceMovementDefeatCentis(state, city) - warDiscontentHappinessPenaltyCentis(state, city) - overseasHappinessPenaltyCentis(state, city)
	if adjustmentCentis == 0 {
		return 0
	}
	factorPercent := 100 + lowerPeaceMovementPercent(state, city)
	if factorPercent <= 0 {
		return 0
	}
	adjustmentCentis = signedScaleCentis(adjustmentCentis, factorPercent)
	return signedCentisToHappiness(adjustmentCentis)
}

func peaceMovementDefeatCentis(state State, city City) int {
	nation := nationForID(&state, nationForPlayer(state, city.OwnerID))
	if nation == nil {
		return 0
	}
	cityCount := ownedCityCount(state, city.OwnerID)
	if cityCount <= 0 {
		cityCount = 1
	}
	if nation.PeaceMovement == nil {
		return 0
	}
	return (nation.PeaceMovement.RawHomeDefeat - nation.PeaceMovement.RawOverseasDefeat) / cityCount
}

func ownedCityCount(state State, ownerID string) int {
	count := 0
	for _, city := range state.Cities {
		if city.OwnerID == ownerID {
			count++
		}
	}
	return count
}

func signedScaleCentis(value, factorPercent int) int {
	if value >= 0 {
		return value * factorPercent / 100
	}
	return -(((-value) * factorPercent) / 100)
}

func signedCentisToHappiness(value int) int {
	if value >= 0 {
		return value / 100
	}
	return -((-value + 99) / 100)
}

func lowerPeaceMovementPercent(state State, city City) int {
	percent := 0
	for _, effect := range cityEffects(state, city) {
		if effect.Kind == EffectLowerPeaceMovementPercent {
			percent += effect.Value
		}
	}
	return percent
}

func warDiscontentHappinessPenaltyCentis(state State, city City) int {
	nation := nationForID(&state, nationForPlayer(state, city.OwnerID))
	if nation == nil {
		return 0
	}
	maxUnits := -1
	perUnitCentis := 0
	for _, effect := range nation.Effects {
		switch effect.Kind {
		case EffectWarDiscontentMaxUnits:
			if effect.Value > maxUnits {
				maxUnits = effect.Value
			}
		case EffectWarDiscontentPerUnit:
			if effect.Value > perUnitCentis {
				perUnitCentis = effect.Value
			}
		}
	}
	if maxUnits < 0 || perUnitCentis <= 0 {
		return 0
	}
	cityCount := 0
	for _, candidate := range state.Cities {
		if candidate.OwnerID == city.OwnerID {
			cityCount++
		}
	}
	if cityCount <= 0 {
		return 0
	}
	outOfCity := 0
	cityTiles := make(map[string]bool, len(state.Cities))
	for _, candidate := range state.Cities {
		if candidate.OwnerID == city.OwnerID {
			cityTiles[candidate.TileID] = true
		}
	}
	for _, unit := range state.Units {
		if unit.OwnerID == city.OwnerID && unit.Attack > 0 && !cityTiles[unit.TileID] && !tileHasOwnedFortification(state, unit.TileID, city.OwnerID) {
			outOfCity++
		}
	}
	if outOfCity <= maxUnits {
		return 0
	}
	totalCentis := (outOfCity - maxUnits) * perUnitCentis
	return (totalCentis + cityCount - 1) / cityCount
}

func overseasHappinessPenaltyCentis(state State, city City) int {
	nation := nationForID(&state, nationForPlayer(state, city.OwnerID))
	if nation == nil {
		return 0
	}
	radius, coefCentis := -1, 0
	for _, effect := range nation.Effects {
		switch effect.Kind {
		case EffectAtHomeRadius:
			if effect.Value > radius {
				radius = effect.Value
			}
		case EffectOverseasCoef:
			if effect.Value > coefCentis {
				coefCentis = effect.Value
			}
		}
	}
	if radius < 0 || coefCentis <= 0 {
		return 0
	}
	ownedCityTiles := make([]Tile, 0)
	for _, candidate := range state.Cities {
		if candidate.OwnerID != city.OwnerID {
			continue
		}
		if tile, ok := tileByID(state, candidate.TileID); ok {
			ownedCityTiles = append(ownedCityTiles, tile)
		}
	}
	if len(ownedCityTiles) == 0 {
		return 0
	}
	totalCentis := 0
	for _, unit := range state.Units {
		if unit.OwnerID != city.OwnerID || unit.TileID == "" || unit.TransportID != "" {
			continue
		}
		unitTile, ok := tileByID(state, unit.TileID)
		if !ok {
			continue
		}
		nearest := -1
		for _, cityTile := range ownedCityTiles {
			distance := state.TileDistance(unitTile, cityTile)
			if nearest < 0 || distance < nearest {
				nearest = distance
			}
		}
		if nearest > radius {
			totalCentis += (nearest - radius) * coefCentis
		}
	}
	return (totalCentis + len(ownedCityTiles) - 1) / len(ownedCityTiles)
}

func tileHasOwnedFortification(state State, tileID, ownerID string) bool {
	tile, ok := tileByID(state, tileID)
	if !ok || tile.OwnerID != ownerID {
		return false
	}
	for _, overlay := range state.Overlays {
		if overlay.TileID == tileID && overlay.Kind == "improvement" && overlay.Remaining == 0 && overlay.OwnerID == ownerID && overlay.ImprovementID == "TILEIMP_FORTIFICATIONS" {
			return true
		}
	}
	return false
}

func pollutionUnhappinessPenalty(state State, city City) int {
	if runtime, err := runtimeRulesForState(state); err == nil && runtime != nil && runtime.PollutionDisabled {
		return 0
	}
	if HasActiveWonderEffect(state, city.OwnerID, EffectNoPollutionUnhappiness) {
		return 0
	}
	coefCentis := 0
	for _, nation := range state.Nations {
		if nation.ID != nationForPlayer(state, city.OwnerID) {
			continue
		}
		for _, effect := range nation.Effects {
			if effect.Kind == EffectPollutionUnhappyCoef {
				coefCentis = max(coefCentis, effect.Value)
			}
		}
		break
	}
	if coefCentis <= 0 {
		return 0
	}
	tile, ok := tileByID(state, city.TileID)
	if !ok || tile.Pollution <= 0 {
		return 0
	}
	return (tile.Pollution*coefCentis + 99) / 100
}

func socialSliderHappinessDelta(state State, city City) int {
	nation := nationForID(&state, nationForPlayer(state, city.OwnerID))
	if nation == nil {
		return 0
	}
	settings := socialSliderSettingsFromEffects(nation.Effects)
	return socialSliderDelta(nation.Workday, settings.workdayExpectation, settings.positiveWorkdayCoef, settings.negativeWorkdayCoef) +
		socialSliderDelta(nation.Wages, settings.wagesExpectation, settings.positiveWagesCoef, settings.negativeWagesCoef) +
		socialSliderDelta(nation.Rations, settings.rationsExpectation, settings.positiveRationsCoef, settings.negativeRationsCoef)
}

type socialSliderSettings struct {
	workdayExpectation  int
	positiveWorkdayCoef int
	negativeWorkdayCoef int
	wagesExpectation    int
	positiveWagesCoef   int
	negativeWagesCoef   int
	rationsExpectation  int
	positiveRationsCoef int
	negativeRationsCoef int
}

func socialSliderSettingsFromEffects(effects []Effect) socialSliderSettings {
	settings := socialSliderSettings{}
	for _, effect := range effects {
		switch effect.Kind {
		case EffectWorkdayExpectation:
			settings.workdayExpectation = effect.Value
		case EffectPositiveWorkdayCoef:
			settings.positiveWorkdayCoef = effect.Value
		case EffectNegativeWorkdayCoef:
			settings.negativeWorkdayCoef = effect.Value
		case EffectWagesExpectation:
			settings.wagesExpectation = effect.Value
		case EffectPositiveWagesCoef:
			settings.positiveWagesCoef = effect.Value
		case EffectNegativeWagesCoef:
			settings.negativeWagesCoef = effect.Value
		case EffectRationsExpectation:
			settings.rationsExpectation = effect.Value
		case EffectPositiveRationsCoef:
			settings.positiveRationsCoef = effect.Value
		case EffectNegativeRationsCoef:
			settings.negativeRationsCoef = effect.Value
		}
	}
	return settings
}

func socialSliderDelta(value *int, expectation, positiveCoef, negativeCoef int) int {
	current := 0
	if value != nil {
		current = *value
	}
	delta := current - expectation
	if delta == 0 {
		return 0
	}
	negative := delta < 0
	coef := positiveCoef
	if negative {
		coef = negativeCoef
		delta = -delta
	}
	if coef <= 0 {
		return 0
	}
	magnitude := (delta*coef + 99) / 100
	if negative {
		return -magnitude
	}
	return magnitude
}

func empireDistanceHappinessPenalty(state State, city City) int {
	scalePPM, minDistance, maxDistance := 0, 0, 0
	for _, nation := range state.Nations {
		if nation.ID != nationForPlayer(state, city.OwnerID) {
			continue
		}
		for _, nationEffect := range nation.Effects {
			switch nationEffect.Kind {
			case EffectEmpireDistanceScale:
				scalePPM = max(scalePPM, nationEffect.Value)
			case EffectMinEmpireDistance:
				minDistance = max(minDistance, nationEffect.Value)
			case EffectMaxEmpireDistance:
				maxDistance = max(maxDistance, nationEffect.Value)
			}
		}
		break
	}
	if scalePPM <= 0 {
		return 0
	}
	capital, ok := capitalCity(state, city.OwnerID)
	if !ok || capital.ID == city.ID {
		return 0
	}
	distance := empireDistanceCost(state, capital.TileID, city.TileID)
	if maxDistance > 0 && distance > maxDistance {
		distance = maxDistance
	}
	if distance <= minDistance {
		return 0
	}
	penalty := ((distance-minDistance)*scalePPM + 999999) / 1000000
	if modifier := ownerWonderEffectSum(state, city.OwnerID, EffectDecreaseEmpireSize); modifier > 0 {
		if modifier >= 100 {
			return 0
		}
		penalty -= penalty * modifier / 100
	}
	return penalty
}

func capitalCity(state State, ownerID string) (City, bool) {
	var fallback City
	for _, city := range state.Cities {
		if city.OwnerID != ownerID {
			continue
		}
		if fallback.ID == "" {
			fallback = city
		}
		if hasEffect(cityEffects(state, city), EffectCapitol) {
			return city, true
		}
	}
	if fallback.ID != "" {
		return fallback, true
	}
	return City{}, false
}

func empireDistanceCost(state State, leftID, rightID string) int {
	fallback := manhattanTileDistance(state, leftID, rightID) * 100
	runtime, err := runtimeRulesForState(state)
	if err != nil || runtime == nil || !runtime.Movement.Configured {
		return fallback
	}
	if cost, ok := terrainPathCost(state, runtime, leftID, rightID); ok {
		return cost
	}
	return fallback
}

func terrainPathCost(state State, runtime *rules.RuntimeRules, leftID, rightID string) (int, bool) {
	if leftID == "" || rightID == "" {
		return 0, false
	}
	tilesByID := make(map[string]Tile, len(state.Tiles))
	for _, tile := range state.Tiles {
		tilesByID[tile.ID] = tile
	}
	if _, ok := tilesByID[leftID]; !ok {
		return 0, false
	}
	if _, ok := tilesByID[rightID]; !ok {
		return 0, false
	}
	startCost, ok := terrainCost(state, runtime, leftID)
	if !ok {
		return 0, false
	}
	const maxInt = int(^uint(0) >> 1)
	distances := map[string]int{leftID: startCost}
	visited := make(map[string]bool, len(state.Tiles))
	for len(visited) < len(state.Tiles) {
		currentID, currentDistance := "", maxInt
		for id, distance := range distances {
			if !visited[id] && distance < currentDistance {
				currentID, currentDistance = id, distance
			}
		}
		if currentID == "" {
			break
		}
		if currentID == rightID {
			return currentDistance, true
		}
		visited[currentID] = true
		currentTile := tilesByID[currentID]
		for _, candidate := range state.Tiles {
			if visited[candidate.ID] || state.TileDistance(currentTile, candidate) != 1 {
				continue
			}
			cost, ok := terrainCost(state, runtime, candidate.ID)
			if !ok {
				continue
			}
			nextDistance := currentDistance + cost
			if previous, ok := distances[candidate.ID]; !ok || nextDistance < previous {
				distances[candidate.ID] = nextDistance
			}
		}
	}
	return 0, false
}

func manhattanTileDistance(state State, leftID, rightID string) int {
	left, leftOK := tileByID(state, leftID)
	right, rightOK := tileByID(state, rightID)
	if !leftOK || !rightOK {
		return 0
	}
	return state.TileDistance(left, right)
}

func abs(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

func tooManyCitiesHappinessPenalty(state State, city City) int {
	threshold, coefficientCentis := 0, 0
	for _, nation := range state.Nations {
		if nation.ID != nationForPlayer(state, city.OwnerID) {
			continue
		}
		for _, nationEffect := range nation.Effects {
			switch nationEffect.Kind {
			case EffectTooManyCitiesThreshold:
				threshold = max(threshold, nationEffect.Value)
			case EffectTooManyCitiesCoefficient:
				coefficientCentis = max(coefficientCentis, nationEffect.Value)
			}
		}
		break
	}
	if threshold <= 0 || coefficientCentis <= 0 {
		return 0
	}
	cityCount := 0
	for _, ownedCity := range state.Cities {
		if ownedCity.OwnerID == city.OwnerID && positivePopulation(ownedCity.Population) > 0 {
			cityCount++
		}
	}
	if cityCount <= threshold {
		return 0
	}
	return ((cityCount-threshold)*coefficientCentis + 99) / 100
}

func martialLawHappiness(state State, city City, base int) int {
	maxUnits, effect, threshold := 0, 0, 0
	for _, nation := range state.Nations {
		if nation.ID != nationForPlayer(state, city.OwnerID) {
			continue
		}
		for _, nationEffect := range nation.Effects {
			switch nationEffect.Kind {
			case EffectMartialLawMaxUnits:
				maxUnits = max(maxUnits, nationEffect.Value)
			case EffectMartialLawEffect:
				effect = max(effect, nationEffect.Value)
			case EffectMartialLawThreshold:
				threshold = max(threshold, nationEffect.Value)
			}
		}
		break
	}
	if maxUnits <= 0 || effect <= 0 || threshold <= 0 || base >= threshold {
		return base
	}
	count := 0
	for _, unit := range state.Units {
		if unit.OwnerID == city.OwnerID && unit.TileID == city.TileID && unit.TransportID == "" && hasEffect(unit.Effects, EffectExertsMartialLaw) {
			count++
		}
	}
	if count > maxUnits {
		count = maxUnits
	}
	withMartialLaw := base + count*effect
	if withMartialLaw > threshold {
		return threshold
	}
	return withMartialLaw
}

func cityHasTemporaryFullHappiness(city City) bool {
	for _, effect := range city.Effects {
		if effect.Kind == EffectTemporaryFullHappiness && effect.Value > 0 {
			return true
		}
	}
	return false
}

func advanceTemporaryCityEffects(city *City) {
	if len(city.Effects) == 0 {
		return
	}
	effects := city.Effects[:0]
	for _, effect := range city.Effects {
		if effect.NativeTimer != nil {
			effects = append(effects, effect)
			continue
		}
		if effect.Turns > 0 {
			effect.Turns--
			if effect.Turns <= 0 {
				continue
			}
		}
		if effect.Kind == EffectTemporaryFullHappiness || effect.Kind == EffectWatchful {
			effect.Value--
			if effect.Value <= 0 {
				continue
			}
		}
		effects = append(effects, effect)
	}
	city.Effects = effects
}

func cityCrimePercent(state State, city City) int {
	crimePercent := 0
	for _, effect := range cityEffects(state, city) {
		if effect.Kind == EffectCrimePercent {
			crimePercent += effect.Value
		}
	}
	crimePercent += governmentCrimePercent(state, city)
	if crimePercent > 100 {
		return 100
	}
	return crimePercent
}

func governmentCrimePercent(state State, city City) int {
	offset, coefCentis := 0, 0
	for _, nation := range state.Nations {
		if nation.ID != nationForPlayer(state, city.OwnerID) {
			continue
		}
		for _, effect := range nation.Effects {
			switch effect.Kind {
			case EffectCrimeOffset:
				offset = max(offset, effect.Value)
			case EffectCrimeCoef:
				coefCentis = max(coefCentis, effect.Value)
			}
		}
		break
	}
	if offset <= 0 || coefCentis <= 0 || city.Happiness >= offset {
		return 0
	}
	return ((offset-city.Happiness)*coefCentis + 99) / 100
}

func cityOvercrowdingLevel(state State, city City) int {
	level := 0
	for _, effect := range cityEffects(state, city) {
		if effect.Kind == EffectOvercrowdingLevel && effect.Value > 0 {
			level += effect.Value
		}
	}
	return level
}

func cityStarvationProtection(state State, city City) int {
	protection := 0
	for _, effect := range cityEffects(state, city) {
		if effect.Kind == EffectStarvationProtection && effect.Value > 0 {
			protection += effect.Value
		}
	}
	return protection
}

func cityMaxPopulation(state State, city City) int {
	maxPopulation := 0
	for _, effect := range cityEffects(state, city) {
		if effect.Kind == EffectMaxPopulation && effect.Value > maxPopulation {
			maxPopulation = effect.Value
		}
	}
	return maxPopulation
}

func specialistYield(city City) Yield {
	return Yield{
		Food:       city.Specialists["POP_FARMER"] * 3,
		Production: city.Specialists["POP_LABORER"] * 3,
		Gold:       city.Specialists["POP_MERCHANT"] * 2,
		Science:    city.Specialists["POP_SCIENTIST"] * 3,
	}
}

func cityBuildingMaintenanceDeficit(state State, city City) int {
	upkeep := 0
	withoutUpkeep := city
	withoutUpkeep.Buildings = append([]Building(nil), city.Buildings...)
	for index, building := range withoutUpkeep.Buildings {
		if isObsolete(city.Obsolete, building.ObsoletedBy) || building.Upkeep <= 0 {
			withoutUpkeep.Buildings[index].Upkeep = 0
			continue
		}
		upkeep += building.Upkeep
		withoutUpkeep.Buildings[index].Upkeep = 0
	}
	if upkeep <= 0 {
		return 0
	}
	yield, err := cityYield(state, withoutUpkeep)
	if err != nil {
		return 0
	}
	deficit := upkeep - yield.Gold
	if deficit < 0 {
		return 0
	}
	return deficit
}

func applySocialPolicyEconomy(state State, city City, yield *Yield) {
	if yield == nil {
		return
	}
	nation := nationForID(&state, nationForPlayer(state, city.OwnerID))
	if nation == nil {
		return
	}
	if nation.Workday != nil && yield.Production > 0 {
		percent := 100 - (*nation.Workday * 15)
		if percent < 0 {
			percent = 0
		}
		yield.Production = (yield.Production*percent + 99) / 100
	}
	if nation.Wages != nil && yield.Gold > 0 {
		wagePerCitizen := 4 + *nation.Wages
		if wagePerCitizen < 0 {
			wagePerCitizen = 0
		}
		yield.Gold -= positivePopulation(city.Population) * wagePerCitizen
	}
}

func cityFoodConsumption(population int) int {
	if population < 1 {
		population = 1
	}
	return population * 2
}

func cityFoodConsumptionForNation(state State, city City) int {
	population := positivePopulation(city.Population)
	nation := nationForID(&state, nationForPlayer(state, city.OwnerID))
	if nation == nil || nation.Rations == nil {
		return cityFoodConsumption(population)
	}
	centsPerCitizen := 200 + (*nation.Rations * 50)
	if centsPerCitizen < 0 {
		centsPerCitizen = 0
	}
	return (population*centsPerCitizen + 99) / 100
}

func cityFoodGrowthThreshold(population int) int {
	return cityFoodGrowthThresholdWithCoefficient(population, 100, 100)
}

func cityFoodGrowthThresholdWithCoefficient(population int, base int, coefficientPercent int) int {
	if base <= 0 {
		base = 100
	}
	if population < 1 {
		population = 1
	}
	if coefficientPercent <= 0 {
		coefficientPercent = 100
	}
	threshold := population * base * coefficientPercent / 100
	if threshold < 1 {
		threshold = 1
	}
	return threshold
}

func cityGrowthCoefficientBase(runtime *rules.RuntimeRules) int {
	if runtime == nil || runtime.Constants.CityGrowthCoefficient <= 0 {
		return 100
	}
	return runtime.Constants.CityGrowthCoefficient
}

func cityGrowthCoefficientPercent(city City, runtime *rules.RuntimeRules) int {
	if runtime == nil || city.TypeID == "" {
		return 100
	}
	definition, ok := runtime.Unit(city.TypeID)
	if !ok || definition.CityGrowthCoefficientPercent <= 0 {
		return 100
	}
	return definition.CityGrowthCoefficientPercent
}

func runtimeRulesForState(state State) (*rules.RuntimeRules, error) {
	if !hasRuntimeDefinitions(state.Rules.Definitions) {
		return nil, nil
	}
	runtime, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	if err != nil {
		return nil, err
	}
	return &runtime, nil
}

func completeProduction(state *State, city *City, runtime *rules.RuntimeRules, annualContexts ...*nativeAnnualContext) error {
	sourceQueue := sourceProductionQueuePolicy(runtime)
	if (len(city.Queue) == 0 && !sourceQueue) || hasEffect(city.Effects, EffectInjunction) {
		return nil
	}
	var yield Yield
	var err error
	if len(annualContexts) > 0 && annualContexts[0] != nil {
		yield, err = annualContexts[0].cityYield(*city)
	} else {
		yield, err = cityYieldForProduction(*state, *city, runtime)
	}
	if err != nil {
		return err
	}
	production := yield.Production
	if sourceQueue {
		// AddShieldsToBuilding clamps the input but adds into signed32 stock.
		production = max(0, production)
		if production > math.MaxInt32 || city.StoredProduction < 0 || city.StoredProduction > math.MaxInt32 {
			return productionFailure("production_range", "source production stock/yield is out of range")
		}
	}
	nation := nationForID(state, nationForPlayer(*state, city.OwnerID))
	publicWorks := 0
	if nation != nil && production > 0 {
		percent := publicWorksPercentForNation(*nation)
		if sourceQueue && percent > 0 && production > math.MaxInt/percent {
			return productionFailure("production_range", "production allocation would overflow")
		}
		production, publicWorks = allocateProduction(production, percent)
	}
	if sourceQueue && (production > math.MaxInt32-city.StoredProduction || (nation != nil && (nation.PublicWorks < 0 || nation.PublicWorks > math.MaxInt-publicWorks))) {
		return productionFailure("production_range", "production allocation would overflow")
	}
	if nation != nil {
		nation.PublicWorks += publicWorks
	}
	city.StoredProduction += production
	// AddShieldsToBuilding is independent of queue occupancy. New selected
	// source-list games still collect ordinary shields/PW while choosing a head.
	if len(city.Queue) == 0 {
		return nil
	}
	item := city.Queue[0]
	if sourceQueue && city.PaidRush != nil && city.PaidRush.FundedProduction > 0 {
		item.Cost = city.PaidRush.ProductionCost
	} else {
		item.Cost, err = checkedDifficultyProductionCost(*state, city.OwnerID, item, runtime)
		if err != nil {
			return err
		}
	}
	if item.Kind == ProductionCapitalization || item.Kind == ProductionInfrastructure {
		completeAdvanceProduction(state, city, item, runtime)
		return nil
	}
	if city.StoredProduction < item.Cost {
		return nil
	}
	city.StoredProduction -= item.Cost
	if city.PaidRush != nil && city.PaidRush.FundedProduction > 0 {
		city.PaidRush = nil
	}
	if productionCompletionConsumesQueue(city.Queue, item, runtime) {
		city.Queue = city.Queue[1:]
	}
	switch item.Kind {
	case ProductionUnit:
		if runtime == nil {
			return nil
		}
		if _, known := runtime.Unit(item.ID); !known {
			return nil
		}
		count := len(state.Units)
		if err := completeUnitProduction(state, city, item, runtime); err != nil {
			return err
		}
		unitID := ""
		if len(state.Units) > count {
			unitID = state.Units[len(state.Units)-1].ID
		}
		return recordProductionNotification(state, *city, item, unitID)
	case ProductionBuilding:
		city.Buildings = append(city.Buildings, Building{ID: item.ID, Upkeep: item.Upkeep, ObsoletedBy: item.ObsoletedBy, Effects: item.Effects})
		if err := registerNativeCapitalBuilding(state, city.OwnerID, city.ID, item.ID, runtime); err != nil {
			return err
		}
		if err := recordNativeGaiaBuildingChange(state, city, item.ID, 1, runtime); err != nil {
			return err
		}
		applyBuildingTriggerFeats(state, city.OwnerID, item.ID, runtime)
		return recordProductionNotification(state, *city, item, "")
	case ProductionWonder:
		return completeCityWonder(state, city, item, runtime)
	default:
		return errors.New("unsupported production kind")
	}
}

func completeCityWonder(state *State, city *City, item ProductionItem, runtime *rules.RuntimeRules) error {
	if wonderExists(*state, item.ID) {
		city.StoredProduction = 0
		return nil
	}
	state.Wonders = append(state.Wonders, Wonder{ID: item.ID, OwnerID: city.OwnerID, CityID: city.ID, Scope: item.Scope, ObsoletedBy: item.ObsoletedBy, Effects: item.Effects})
	if err := recordNativeGaiaWonderChange(state, city.OwnerID, item.ID, 1, runtime); err != nil {
		return err
	}
	id := city.ID
	if err := applyWonderCompletionEffects(state, state.Wonders[len(state.Wonders)-1], runtime); err != nil {
		return err
	}
	if state.NativePhysicalOrderError != nil {
		return state.NativePhysicalOrderError
	}
	city, ok := cityByID(*state, id)
	if !ok {
		return ErrNativeSourceFrameUnavailable
	}
	return recordProductionNotification(state, *city, item, "")
}

func applyBuildingTriggerFeats(state *State, ownerID, buildingID string, runtime *rules.RuntimeRules) {
	if state == nil || runtime == nil || buildingID == "" {
		return
	}
	nation := nationForID(state, nationForPlayer(*state, ownerID))
	if nation == nil {
		return
	}
	ownedCities, matchingBuildings := 0, 0
	for _, city := range state.Cities {
		if city.OwnerID != ownerID {
			continue
		}
		ownedCities++
		if cityHasBuilding(city, buildingID) {
			matchingBuildings++
		}
	}
	if matchingBuildings == 0 {
		return
	}
	for _, feat := range runtime.Feats {
		if feat.BuildingID != buildingID {
			continue
		}
		if feat.BuildingCount > 0 && matchingBuildings >= feat.BuildingCount {
			applyRuntimeFeat(state, nation, buildingFeatPostRoundDuration(feat))
			continue
		}
		if feat.BuildingPercent > 0 && ownedCities > 0 && matchingBuildings*100/ownedCities >= feat.BuildingPercent {
			applyRuntimeFeat(state, nation, buildingFeatPostRoundDuration(feat))
		}
	}
}

func buildingFeatPostRoundDuration(feat rules.RuntimeFeatDefinition) rules.RuntimeFeatDefinition {
	if feat.Duration > 0 {
		feat.Duration++
	}
	return feat
}

func completeAdvanceProduction(state *State, city *City, item ProductionItem, runtime *rules.RuntimeRules) {
	if state == nil || city == nil || city.StoredProduction < 1 {
		return
	}
	nation := nationForID(state, nationForPlayer(*state, city.OwnerID))
	if nation == nil {
		city.StoredProduction = 0
		return
	}
	coefficient := advanceProductionCoefficient(*nation, item.Kind, runtime)
	if coefficient > 0 {
		converted := int(math.Ceil(float64(city.StoredProduction) * coefficient))
		switch item.Kind {
		case ProductionCapitalization:
			nation.Gold += converted
		case ProductionInfrastructure:
			nation.PublicWorks += converted
		}
	}
	city.StoredProduction = 0
}

func advanceProductionCoefficient(nation Nation, kind string, runtime *rules.RuntimeRules) float64 {
	if runtime == nil || nation.GovernmentID == "" {
		return 0
	}
	government, ok := runtime.Government(nation.GovernmentID)
	if !ok {
		return 0
	}
	switch kind {
	case ProductionCapitalization:
		return government.CapitalizationCoefficient
	case ProductionInfrastructure:
		return government.InfrastructureCoefficient
	default:
		return 0
	}
}

func publicWorksPercentForNation(nation Nation) int {
	if nation.PublicWorksPercent == nil {
		return 0
	}
	if *nation.PublicWorksPercent < 0 {
		return 0
	}
	if *nation.PublicWorksPercent > 100 {
		return 100
	}
	return *nation.PublicWorksPercent
}

func productionCompletionConsumesQueue(queue []ProductionItem, item ProductionItem, runtime *rules.RuntimeRules) bool {
	if item.Kind != ProductionUnit || len(queue) != 1 || runtime == nil {
		return true
	}
	definition, ok := runtime.Unit(item.ID)
	if !ok {
		return true
	}
	return runtimeUnitHasEffect(definition, EffectOnlyBuildOne)
}

func ownerEffectSum(state State, ownerID, kind string) int {
	nationID := nationForPlayer(state, ownerID)
	if nationID == "" {
		return 0
	}
	for _, nation := range state.Nations {
		if nation.ID != nationID {
			continue
		}
		total := 0
		for _, effect := range nation.Effects {
			if effect.Kind == kind {
				total += effect.Value
			}
		}
		return total
	}
	return 0
}

func ownerWonderEffectSum(state State, ownerID, kind string) int {
	total := 0
	for _, wonder := range state.Wonders {
		if !wonderAppliesToPlayer(state, wonder, ownerID) {
			continue
		}
		for _, effect := range wonder.Effects {
			if effect.Kind == kind {
				total += effect.Value
			}
		}
	}
	return total
}

func anyActiveWonderEffect(state State, kind string) bool {
	for _, wonder := range state.Wonders {
		if wonder.Destroyed || isObsoleteForPlayer(state, wonder.OwnerID, nil, wonder.ObsoletedBy) {
			continue
		}
		for _, effect := range wonder.Effects {
			if effect.Kind == kind {
				return true
			}
		}
	}
	return false
}

func anyWonderEffectRecord(state State, kind string) bool {
	for _, wonder := range state.Wonders {
		for _, effect := range wonder.Effects {
			if effect.Kind == kind {
				return true
			}
		}
	}
	return false
}

// NuclearAttacksEliminated reports whether a player's nuclear units are currently disabled.
// Active EliminateNukes wonders are reversible in retail because production checks the live
// built-wonder set. Legacy nation markers are honored only when no wonder record exists.
func NuclearAttacksEliminated(state State, playerID string) bool {
	if anyActiveWonderEffect(state, EffectEliminateNukes) {
		return true
	}
	if anyWonderEffectRecord(state, EffectEliminateNukes) {
		return false
	}
	return playerHasNationEffect(state, playerID, EffectEliminateNukes)
}

// HasActiveWonderEffect reports whether a player is affected by an active wonder marker.
func HasActiveWonderEffect(state State, playerID, kind string) bool {
	for _, wonder := range state.Wonders {
		if !wonderAppliesToPlayer(state, wonder, playerID) {
			continue
		}
		for _, effect := range wonder.Effects {
			if effect.Kind == kind {
				return true
			}
		}
	}
	return false
}

func wonderAppliesToPlayer(state State, wonder Wonder, playerID string) bool {
	return !wonder.Destroyed && (wonder.OwnerID == playerID || wonder.Scope == "global") && !isObsoleteForPlayer(state, wonder.OwnerID, nil, wonder.ObsoletedBy)
}

// HasEffectiveEmbassyWith applies retail embassy wonder modifiers in addition to explicit embassies.
func HasEffectiveEmbassyWith(state State, actorPlayerID, targetPlayerID string) bool {
	if actorPlayerID == "" || targetPlayerID == "" || actorPlayerID == targetPlayerID || HasActiveWonderEffect(state, targetPlayerID, EffectCloseEmbassies) {
		return false
	}
	if HasActiveWonderEffect(state, actorPlayerID, EffectEmbassiesEverywhere) {
		return true
	}
	actorNationID := nationForPlayer(state, actorPlayerID)
	targetNationID := nationForPlayer(state, targetPlayerID)
	actorNation := nationForID(&state, actorNationID)
	return actorNation != nil && targetNationID != "" && containsString(actorNation.Embassies, targetNationID)
}

func applyWonderCompletionEffects(state *State, wonder Wonder, runtime *rules.RuntimeRules) error {
	if wonder.Destroyed {
		return nil
	}
	for _, effect := range wonder.Effects {
		switch effect.Kind {
		case EffectIncreaseHP:
			if effect.Value <= 0 {
				continue
			}
			for index := range state.Units {
				if !wonderAppliesToPlayer(*state, wonder, state.Units[index].OwnerID) {
					continue
				}
				unit := &state.Units[index]
				if unit.NativeHealth != nil {
					current, err := CurrentUnitHealth(*unit)
					if err != nil {
						return err
					}
					maximum, err := nativeUnitMaximumHealth(*state, *unit, runtime)
					if err != nil {
						return err
					}
					if err := SetNativeUnitHealth(unit, current+float64(effect.Value)); err != nil {
						return err
					}
					unit.MaxHealth = int(maximum)
				} else if unit.ExactHealth != nil {
					unit.MaxHealth += effect.Value
					if err := setLegacyExactHealth(unit, unitCurrentHealth(*unit)+float64(effect.Value)); err != nil {
						return err
					}
				} else {
					unit.Health += effect.Value
					unit.MaxHealth += effect.Value
				}
			}
		case EffectCloseEmbassies:
			closeForeignEmbassiesWithOwner(state, wonder.OwnerID)
			removeWarsWithPlayer(state, wonder.OwnerID)
		case EffectEliminateNukes:
			if err := eliminateNukes(state); err != nil {
				return err
			}
		case EffectFreeSlaves:
			if err := emancipateSlaves(state, wonder.OwnerID, runtime); err != nil {
				return err
			}
		case EffectPollutersToParks:
			if runtime != nil && runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion {
				// Develop domestic parkland, rather than ranking and destroying undisclosed rival cities.
				for n := 0; n < effect.Value; n++ {
					i, ok := highestPollutedTileMatching(*state, runtime, func(t Tile) bool {
						return t.OwnerID == wonder.OwnerID && t.Pollution > 0 && parkForTile(*state, t.ID) == nil
					})
					if !ok {
						break
					}
					placeCityPark(state, wonder.OwnerID, &state.Tiles[i])
				}
			} else {
				convertPollutedCitiesToParks(state, wonder.OwnerID, wonder.CityID, effect.Value)
			}
		case EffectTemporaryFullHappiness:
			applyTemporaryFullHappiness(state, wonder.OwnerID, wonder.ID, effect.Value)
		case EffectReformCities:
			reformOwnerCities(state, wonder.OwnerID)
		case EffectEmbassiesEverywhere:
			removeWarsWithPlayer(state, wonder.OwnerID)
		}
	}
	return refreshWonderReadiness(state, wonder, runtime)
}

func eliminateNukes(state *State) error {
	runtime, err := runtimeRulesForState(*state)
	if err != nil {
		return err
	}
	for index := range state.Nations {
		upsertNationEffect(&state.Nations[index], EffectEliminateNukes, 1)
	}
	for index := range state.Cities {
		for _, b := range append([]Building(nil), state.Cities[index].Buildings...) {
			if hasEffect(b.Effects, EffectNuclearPlant) {
				if err := recordNativeGaiaBuildingChange(state, &state.Cities[index], b.ID, -1, runtime); err != nil {
					return err
				}
				removeBuildingByID(&state.Cities[index], b.ID)
			}
		}
		state.Cities[index].Queue = removeNukeEliminatedQueueItems(state.Cities[index].Queue)
		discardRushIfFrontRemoved(&state.Cities[index])
	}
	removed := make([]string, 0)
	for _, unit := range state.Units {
		if hasEffect(unit.Effects, EffectSpecialPlantNuke) || hasEffect(unit.Effects, EffectNuclearAttack) {
			removed = append(removed, unit.ID)
		}
	}
	return retireWonderUnits(state, removed, runtime)
}

// A selected carrier can itself contain a selected unit. Retire it through
// ordinary death and do not debit a recursively removed passenger twice.
func retireWonderUnits(state *State, ids []string, r *rules.RuntimeRules) error {
	for _, id := range ids {
		if _, ok := unitByID(*state, id); !ok {
			continue
		}
		if err := removeUnitAndCargoContext(context.Background(), state, id, NativeUnitDeathDisbanded, "", r); err != nil {
			return err
		}
	}
	return nil
}

func removeNukeEliminatedQueueItems(queue []ProductionItem) []ProductionItem {
	filtered := queue[:0]
	for _, item := range queue {
		if productionHasNuclearPlantEffect(item) || productionHasNuclearAttackEffect(item, nil) {
			continue
		}
		filtered = append(filtered, item)
	}
	return filtered
}

func reformOwnerCities(state *State, ownerID string) {
	for index := range state.Cities {
		if state.Cities[index].OwnerID != ownerID {
			continue
		}
		state.Cities[index].CrimePercent = 0
		state.Cities[index].Effects = removeEffectsByKind(state.Cities[index].Effects, EffectInjunction)
	}
}

func removeEffectsByKind(effects []Effect, kind string) []Effect {
	filtered := effects[:0]
	for _, effect := range effects {
		if effect.Kind != kind {
			filtered = append(filtered, effect)
		}
	}
	return filtered
}

func applyTemporaryFullHappiness(state *State, ownerID, sourceID string, turns int) {
	if turns <= 0 {
		return
	}
	for index := range state.Cities {
		if state.Cities[index].OwnerID != ownerID {
			continue
		}
		upsertCityEffect(&state.Cities[index], Effect{ID: "temporary-full-happiness:" + sourceID, Kind: EffectTemporaryFullHappiness, Value: turns})
	}
}

func upsertCityEffect(city *City, effect Effect) {
	for index := range city.Effects {
		if city.Effects[index].Kind == effect.Kind && city.Effects[index].ID == effect.ID {
			if effect.Value > city.Effects[index].Value {
				city.Effects[index].Value = effect.Value
			}
			return
		}
	}
	city.Effects = append(city.Effects, effect)
}

func convertPollutedCitiesToParks(state *State, ownerID, excludedCityID string, limit int) {
	if limit <= 0 {
		return
	}
	tilePollution := make(map[string]int, len(state.Tiles))
	for _, tile := range state.Tiles {
		tilePollution[tile.ID] = tile.Pollution
	}
	type candidate struct {
		cityID    string
		tileID    string
		pollution int
		cityIndex int // Stable until the city filtering below; avoid copying whole cities.
	}
	candidates := make([]candidate, 0, len(state.Cities))
	for cityIndex, city := range state.Cities {
		if city.ID == excludedCityID || tilePollution[city.TileID] <= 0 {
			continue
		}
		candidates = append(candidates, candidate{cityID: city.ID, tileID: city.TileID, pollution: tilePollution[city.TileID], cityIndex: cityIndex})
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].pollution != candidates[j].pollution {
			return candidates[i].pollution > candidates[j].pollution
		}
		return candidates[i].cityID < candidates[j].cityID
	})
	if limit > len(candidates) {
		limit = len(candidates)
	}
	runtime, err := runtimeRulesForState(*state)
	if err != nil {
		noteNativePhysicalMutation(state, err)
		return
	}
	removedCities := make(map[string]bool, limit)
	parkedTiles := make(map[string]bool, limit)
	for _, candidate := range candidates[:limit] {
		city := state.Cities[candidate.cityIndex]
		if err := recordNativeGaiaCityBuildingsChange(state, &city, -1, runtime); err != nil {
			noteNativePhysicalMutation(state, err)
			return
		}
		recordAICityObservation(state, AICityLost, city, city.Population)
		removedCities[candidate.cityID] = true
		parkedTiles[candidate.tileID] = true
		for index := range state.Tiles {
			if state.Tiles[index].ID == candidate.tileID {
				state.Tiles[index].Pollution = 0
				break
			}
		}
	}
	if len(removedCities) == 0 {
		return
	}
	for _, unit := range append([]Unit(nil), state.Units...) {
		if parkedTiles[unit.TileID] {
			removeUnitAndCargo(state, unit.ID)
		}
	}
	for index := range state.Wonders {
		if removedCities[state.Wonders[index].CityID] {
			if err := destroyWonderAt(state, index, runtime); err != nil {
				noteNativePhysicalMutation(state, err)
				return
			}
		}
	}
	if err := removePhysicalOverlays(state, func(overlay TileOverlay) bool { return parkedTiles[overlay.TileID] }); err != nil {
		noteNativePhysicalMutation(state, err)
		return
	}
	for _, candidate := range candidates[:limit] {
		state.Overlays = append(state.Overlays, TileOverlay{ID: "park:" + ownerID + ":" + candidate.tileID, TileID: candidate.tileID, Kind: "park", OwnerID: ownerID})
	}
	cities := state.Cities[:0]
	for _, city := range state.Cities {
		if !removedCities[city.ID] {
			cities = append(cities, city)
		} else {
			removeNativeOwnedCity(state, city.OwnerID, city.ID, "")
		}
	}
	state.Cities = cities
}

func filterOverlaysNotOnTiles(overlays []TileOverlay, removed map[string]bool) []TileOverlay {
	filtered := overlays[:0]
	for _, overlay := range overlays {
		if !removed[overlay.TileID] {
			filtered = append(filtered, overlay)
		}
	}
	return filtered
}

func emancipationUnhappiness(runtime *rules.RuntimeRules) (int, int) {
	turns, amount := 5, -3
	if runtime != nil {
		if runtime.Constants.EmancipationUnhappinessTurns > 0 {
			turns = runtime.Constants.EmancipationUnhappinessTurns
		}
		if runtime.Constants.EmancipationUnhappinessAmount != 0 {
			amount = runtime.Constants.EmancipationUnhappinessAmount
		}
	}
	return turns, amount
}

func emancipateSlaves(state *State, wonderOwnerID string, runtime *rules.RuntimeRules) error {
	turns, amount := emancipationUnhappiness(runtime)
	for index := range state.Cities {
		state.Cities[index].Queue = removeFreeSlavesBlockedQueueItems(state.Cities[index].Queue)
		discardRushIfFrontRemoved(&state.Cities[index])
		freed := state.Cities[index].Specialists["POP_SLAVE"]
		if freed <= 0 {
			continue
		}
		delete(state.Cities[index].Specialists, "POP_SLAVE")
		clearNativeSlaveOriginsIfEmpty(&state.Cities[index])
		if state.Cities[index].OwnerID != wonderOwnerID {
			state.Cities[index].Effects = append(state.Cities[index].Effects, Effect{ID: "emancipation", Kind: EffectHappiness, Value: amount, Turns: turns})
		}
	}
	return removeSlaverUnits(state, runtime)
}

func removeFreeSlavesBlockedQueueItems(queue []ProductionItem) []ProductionItem {
	filtered := queue[:0]
	for _, item := range queue {
		if productionHasFreeSlavesBlockedEffect(item, nil) {
			continue
		}
		filtered = append(filtered, item)
	}
	return filtered
}

func removeSlaverUnits(state *State, r *rules.RuntimeRules) error {
	removed := make([]string, 0)
	for _, unit := range state.Units {
		if unitHasSlaveryEffect(unit) {
			removed = append(removed, unit.ID)
		}
	}
	return retireWonderUnits(state, removed, r)
}

func unitHasSlaveryEffect(unit Unit) bool {
	for _, effect := range unit.Effects {
		if effect.Kind == EffectSpecialSlaveRaid || effect.Kind == EffectSpecialSettlerSlaveRaid || effect.Kind == EffectSpecialSlaveUprising {
			return true
		}
	}
	return false
}

func closeForeignEmbassiesWithOwner(state *State, ownerID string) {
	ownerNationID := nationForPlayer(*state, ownerID)
	if ownerNationID == "" {
		return
	}
	for index := range state.Nations {
		if state.Nations[index].ID == ownerNationID {
			continue
		}
		state.Nations[index].Embassies = removeString(state.Nations[index].Embassies, ownerNationID)
	}
}

func removeWarsWithPlayer(state *State, playerID string) {
	wars := state.Policy.Wars[:0]
	for _, war := range state.Policy.Wars {
		if war.A == playerID || war.B == playerID {
			continue
		}
		wars = append(wars, war)
	}
	state.Policy.Wars = wars
}

func completeUnitProduction(state *State, city *City, item ProductionItem, runtime *rules.RuntimeRules, sourceSeed ...string) error {
	return completeUnitProductionContext(state, city, item, runtime, nil, sourceSeed...)
}

func completeUnitProductionContext(state *State, city *City, item ProductionItem, runtime *rules.RuntimeRules, execution *nativeSourceResolutionSession, sourceSeed ...string) error {
	seed := "production:" + item.EntryID
	if runtime != nil && runtime.NativeArmyRosterVersion != "" {
		if len(sourceSeed) > 1 || len(sourceSeed) == 0 && !physicalBodyToken(item.EntryID) {
			return fmt.Errorf("source unit production requires actual entry identity")
		}
		if len(sourceSeed) == 1 {
			seed = sourceSeed[0]
			if !physicalBodyToken(seed) {
				return fmt.Errorf("source unit birth seed unavailable")
			}
		}
	}
	if runtime == nil {
		return nil
	}
	definition, ok := runtime.Unit(item.ID)
	if !ok {
		return nil
	}
	isTrader := runtimeUnitDefinitionHasEffect(definition, EffectIsTrader)
	if isTrader && !nativeTradeEnabled(runtime) {
		if nation := nationForID(state, nationForPlayer(*state, city.OwnerID)); nation != nil {
			nation.TradeTransportPoints += definition.Movement
		}
		return nil
	}
	health := definition.Health + ownerWonderEffectSum(*state, city.OwnerID, EffectIncreaseHP) + ownerEffectSum(*state, city.OwnerID, EffectIncreaseHP)
	if health < 1 {
		health = 1
	}
	unit := Unit{
		ID:                 producedUnitID(*state, city.ID, item.ID),
		TypeID:             definition.ID,
		OwnerID:            city.OwnerID,
		TileID:             city.TileID,
		Domain:             definition.Domain,
		Movement:           definition.Movement,
		MaxMovement:        definition.Movement,
		FirstMove:          NewFirstMove(runtime),
		ActionState:        NewUnitActionState(runtime),
		Fuel:               definition.MaxFuel,
		MaxFuel:            definition.MaxFuel,
		CargoCapacity:      definition.TransportCapacity,
		CargoDomains:       append([]string(nil), definition.CargoDomains...),
		CargoClasses:       append([]string(nil), definition.CargoClasses...),
		Size:               definition.Size,
		Upkeep:             definition.Upkeep,
		ShieldHunger:       definition.ShieldHunger,
		FoodHunger:         definition.FoodHunger,
		NeedsNoSupport:     definition.NeedsNoSupport,
		IsSpecialForces:    definition.IsSpecialForces,
		ZOC:                definition.ZOC,
		Effects:            runtimeUnitEffects(definition),
		Attack:             definition.Attack,
		Defense:            definition.Defense,
		Ranged:             definition.Ranged,
		BombardRange:       definition.BombardRange,
		BombRounds:         definition.BombRounds,
		ActiveDefenseRange: definition.ActiveDefenseRange,
		Strength:           definition.Strength,
		Armor:              definition.Armor,
		Firepower:          definition.Firepower,
		Health:             health,
		MaxHealth:          health,
		VisibilityRange:    definition.VisibilityRange,
		SettleCityTypeID:   definition.SettleCityTypeID,
	}
	if !isTrader && (unit.Domain == DomainSea || unit.Domain == DomainAmphibious) {
		if tile, ok := tileByID(*state, city.TileID); ok {
			unit.CircumnavigatedColumns = []int{tile.X}
		}
	}
	if isTrader {
		unit.TileID = ""
	}
	state.Units = append(state.Units, unit)
	if isTrader {
		if err := NativeTraderUnitAppended(state, unit.ID, city.TileID); err != nil {
			return err
		}
	} else if err := nativePhysicalUnitAppendedWithExecution(state, unit.ID, execution, seed); err != nil {
		return err
	}
	// Native CreateUnit pays at the subsequent CityCreateUnit callback.
	if execution == nil && hasEffect(unit.Effects, EffectBuildingRemovesPopulation) && city.Population > 1 {
		previous := city.Population
		city.Population--
		recordAICityPopulation(state, *city, previous)
	}
	return nil
}

func producedUnitID(state State, cityID, itemID string) string {
	base := fmt.Sprintf("unit:%s:%s:%d", cityID, itemID, state.Phase.Turn)
	if !unitIDExists(state, base) {
		return base
	}
	for suffix := 2; ; suffix++ {
		candidate := fmt.Sprintf("%s:%d", base, suffix)
		if !unitIDExists(state, candidate) {
			return candidate
		}
	}
}

func unitIDExists(state State, id string) bool {
	for _, unit := range state.Units {
		if unit.ID == id {
			return true
		}
	}
	return false
}

func runtimeProductionEffects(definition rules.RuntimeProduction) []Effect {
	effects := make([]Effect, 0, len(definition.Effects))
	for _, effect := range definition.Effects {
		effects = append(effects, Effect{ID: effect.ID, Kind: effect.Kind, Value: effect.Value})
	}
	return effects
}

func runtimeUnitDefinitionHasEffect(definition rules.RuntimeUnitDefinition, kind string) bool {
	for _, effect := range definition.Effects {
		if effect.Kind == kind {
			return true
		}
	}
	return false
}

func runtimeUnitEffects(definition rules.RuntimeUnitDefinition) []Effect {
	effects := make([]Effect, 0, len(definition.Effects))
	for _, effect := range definition.Effects {
		effects = append(effects, Effect{ID: effect.ID, Kind: effect.Kind, Value: effect.Value})
	}
	return effects
}

func cityYield(state State, city City) (Yield, error) {
	return cityYieldWithRuntime(state, city, nil)
}

func cityYieldWithRuntime(state State, city City, runtime *rules.RuntimeRules) (Yield, error) {
	yield, _, _, err := cityYieldAndFranchiseLossWithRuntime(state, city, runtime)
	return yield, err
}

func cityEconomicYieldWithRuntime(state State, city City, runtime *rules.RuntimeRules) (economicYield, error) {
	if runtime != nil && runtime.NativeEconomy != nil {
		return nativeEconomicYield(state, city, runtime)
	}
	var metrics economicYield
	var yield Yield
	var err error
	if sourceCityCollectionSelected(runtime) {
		yield, metrics.collectedGoods, err = collectSourceCityResources(state, city, runtime)
		city.Goods = metrics.collectedGoods
	} else {
		yield, err = collectWorkedTileYields(state, city, runtime)
	}
	if err != nil {
		return economicYield{}, err
	}
	yield = addYield(yield, specialistYield(city))
	effects := cityEffects(state, city)
	for _, effect := range effects {
		switch effect.Kind {
		case EffectYieldFood:
			yield.Food += effect.Value
		case EffectYieldProduction, EffectProduction:
			yield.Production += effect.Value
		case EffectYieldGold:
			yield.Gold += effect.Value
		case EffectYieldGoldPerPopulation:
			yield.Gold += effect.Value * positivePopulation(city.Population)
		case EffectBonusGold, EffectGoldPerWaterTradeRoute, EffectGoldPerInternationalTradeRoute, EffectGoldPerTelevision:
			// Retail wonder-gold fields are owner treasury payments applied at begin turn,
			// not per-city yield modifiers.
		case EffectYieldFoodPercent:
			yield.Food += signedYieldPercentDelta(yield.Food, effect.Value)
		case EffectYieldProductionPercent:
			yield.Production += signedYieldPercentDelta(yield.Production, effect.Value)
		case EffectYieldGoldPercent:
			yield.Gold += signedYieldPercentDelta(yield.Gold, effect.Value)
		case EffectTelevision:
		case EffectCombat:
			yield.Combat += effect.Value
		case EffectVision:
			yield.Vision += effect.Value
		case EffectVictory:
			yield.Victory += effect.Value
		}
	}
	if brokeragePercent := brokerageGoldPercentBonus(state, city); brokeragePercent != 0 {
		yield.Gold += signedYieldPercentDelta(yield.Gold, brokeragePercent)
	}
	yield.Gold += tradeRouteGoldYield(state, city)
	if runtime != nil && runtime.DifficultyEffects() != nil {
		yield.HasGoldFlow = true
		yield.GrossGoldBeforeCosts = max(0, yield.Gold)
		yield.GoldCrimePercent = cityCrimeLossPercent(city)
	}
	metrics.grossGold = yield.Gold
	applySocialPolicyEconomy(state, city, &yield)
	metrics.wages = metrics.grossGold - yield.Gold
	metrics.grossProduction = yield.Production
	for _, building := range city.Buildings {
		if !isObsolete(city.Obsolete, building.ObsoletedBy) {
			yield.Gold -= building.Upkeep
			metrics.upkeep += building.Upkeep
		}
	}
	crimePercent := cityCrimeLossPercent(city)
	if crimePercent > 0 {
		yield.Production -= yield.Production * crimePercent / 100
		yield.Gold -= yield.Gold * crimePercent / 100
	}
	franchiseOwnerID := cityFranchiseOwnerID(city)
	franchiseLoss := 0
	if franchiseOwnerID != "" && franchiseOwnerID != city.OwnerID && yield.Production > 0 {
		franchiseLoss = (yield.Production*10 + 99) / 100
		yield.Production -= franchiseLoss
	}
	if yield.Production < 0 {
		yield.Production = 0
	}
	// Undo only the actual wage/upkeep debits for the assessment boundary.
	// Preserve signed post-crime income before the legacy live-gold clamp.
	metrics.netGold = yield.Gold + metrics.wages + metrics.upkeep
	if yield.Gold < 0 {
		yield.Gold = 0
	}
	metrics.yield, metrics.franchiseOwnerID, metrics.franchiseLoss = yield, franchiseOwnerID, franchiseLoss
	return metrics, nil
}

func collectWorkedTileYields(state State, city City, runtime *rules.RuntimeRules) (Yield, error) {
	yield, err := cityTileYieldWithRuntime(state, city.TileID, runtime)
	if err != nil {
		return Yield{}, err
	}
	seen := map[string]bool{city.TileID: true}
	workedLimit := len(city.WorkedTileIDs)
	if city.Population > 0 && city.Population < workedLimit {
		workedLimit = city.Population
	}
	if runtime != nil && runtime.PopulationVersion == rules.SharedPopulationVersion {
		workers, err := conservedPopulation(city, city.Specialists)
		if err != nil {
			return Yield{}, err
		}
		workedLimit = min(workedLimit, workers)
	}
	for index, tileID := range city.WorkedTileIDs {
		if seen[tileID] {
			return Yield{}, errors.New("worked tile is duplicated")
		}
		seen[tileID] = true
		if index >= workedLimit {
			continue
		}
		worked, err := terrainYieldWithRuntime(state, tileID, runtime)
		if err != nil {
			return Yield{}, err
		}
		yield = addYield(yield, worked)
	}
	return yield, nil
}

func cityYieldAndFranchiseLossWithRuntime(state State, city City, runtime *rules.RuntimeRules) (Yield, string, int, error) {
	result, err := cityEconomicYieldWithRuntime(state, city, runtime)
	return result.yield, result.franchiseOwnerID, result.franchiseLoss, err
}

func cityFranchiseOwnerID(city City) string {
	const prefix = "franchise:"
	for _, effect := range city.Effects {
		if effect.Kind != EffectFranchise || len(effect.ID) <= len(prefix) || effect.ID[:len(prefix)] != prefix {
			continue
		}
		return effect.ID[len(prefix):]
	}
	return ""
}

func brokerageGoldPercentBonus(state State, city City) int {
	increasePercent := ownerWonderEffectSum(state, city.OwnerID, EffectIncreaseBrokerages)
	if increasePercent == 0 {
		return 0
	}
	bonusPercent := 0
	for _, effects := range brokerageEffectGroups(state, city) {
		brokerage := false
		commercePercent := 0
		for _, effect := range effects {
			switch effect.Kind {
			case EffectBrokerage:
				brokerage = true
			case EffectYieldGoldPercent:
				commercePercent += effect.Value
			}
		}
		if brokerage && commercePercent != 0 {
			bonusPercent += commercePercent * increasePercent / 100
		}
	}
	return bonusPercent
}

func brokerageEffectGroups(state State, city City) [][]Effect {
	groups := [][]Effect(nil)
	for _, building := range city.Buildings {
		if isObsoleteForPlayer(state, city.OwnerID, city.Obsolete, building.ObsoletedBy) {
			continue
		}
		groups = append(groups, building.Effects)
	}
	groups = append(groups, effectiveBuildingEffectGroups(state, city)...)
	return groups
}

func tradeRouteGoldYield(state State, city City) int {
	gold := 0
	for _, route := range state.TradeRoutes {
		if route.SourceCityID != city.ID {
			continue
		}
		if route.Gold > 0 {
			gold += route.Gold
			continue
		}
		goodID := route.GoodID
		if goodID == "" {
			if destination, ok := cityByID(state, route.DestinationCityID); ok {
				goodID = tradeRouteGoodID(city, *destination)
			}
		}
		gold += tradeRouteGold(goodID)
	}
	return gold
}

func tradeRouteWonderGold(state State, city City) int {
	waterGold := ownerWonderEffectSum(state, city.OwnerID, EffectGoldPerWaterTradeRoute)
	internationalGold := ownerWonderEffectSum(state, city.OwnerID, EffectGoldPerInternationalTradeRoute)
	if waterGold == 0 && internationalGold == 0 {
		return 0
	}
	gold := 0
	for _, route := range state.TradeRoutes {
		if route.SourceCityID != city.ID {
			continue
		}
		if route.CrossesWater {
			gold += waterGold
		}
		destination, ok := cityByID(state, route.DestinationCityID)
		if ok && destination.OwnerID != city.OwnerID {
			gold += internationalGold
		}
	}
	return gold
}

func cityCrimeLossPercent(city City) int {
	if city.CrimePercent <= 0 {
		return 0
	}
	if city.CrimePercent > 100 {
		return 100
	}
	return city.CrimePercent
}

func positivePopulation(population int) int {
	if population < 1 {
		return 1
	}
	return population
}

func signedYieldPercentDelta(value, percent int) int {
	if value <= 0 || percent == 0 {
		return 0
	}
	if percent > 0 {
		return (value*percent + 99) / 100
	}
	adjustedPercent := 100 + percent
	if adjustedPercent <= 0 {
		return -value
	}
	adjusted := (value*adjustedPercent + 99) / 100
	return adjusted - value
}

func cityEffects(state State, city City) []Effect {
	effects := cityLocalEffects(state, city)
	if nationID := nationForPlayer(state, city.OwnerID); nationID != "" {
		for _, nation := range state.Nations {
			if nation.ID == nationID {
				effects = append(effects, nation.Effects...)
			}
		}
	}
	normalizeEffects(effects)
	return effects
}

func cityLocalEffects(state State, city City) []Effect {
	effects := cloneEffects(city.Effects)
	for _, building := range city.Buildings {
		if !isObsoleteForPlayer(state, city.OwnerID, city.Obsolete, building.ObsoletedBy) {
			effects = append(effects, building.Effects...)
		}
	}
	effects = append(effects, effectiveBuildingEffects(state, city)...)
	for _, wonder := range state.Wonders {
		if !wonder.Destroyed && !isObsoleteForPlayer(state, wonder.OwnerID, city.Obsolete, wonder.ObsoletedBy) && (wonder.Scope == "global" || wonder.OwnerID == city.OwnerID) {
			effects = append(effects, wonder.Effects...)
		}
	}
	normalizeEffects(effects)
	return effects
}

func effectiveBuildingEffects(state State, city City) []Effect {
	groups := effectiveBuildingEffectGroups(state, city)
	if len(groups) == 0 {
		return nil
	}
	effects := []Effect(nil)
	for _, group := range groups {
		effects = append(effects, group...)
	}
	return effects
}

func effectiveBuildingEffectGroups(state State, city City) [][]Effect {
	if !hasEffectiveBuildingMarker(state, city.OwnerID) {
		return nil
	}
	runtime, err := runtimeRulesForState(state)
	if err != nil || runtime == nil {
		return nil
	}
	actual := make(map[string]bool, len(city.Buildings))
	for _, building := range city.Buildings {
		if !isObsoleteForPlayer(state, city.OwnerID, city.Obsolete, building.ObsoletedBy) {
			actual[building.ID] = true
		}
	}
	seen := map[string]bool{}
	groups := [][]Effect(nil)
	for _, wonder := range state.Wonders {
		if !wonderAppliesToPlayer(state, wonder, city.OwnerID) {
			continue
		}
		for _, effect := range wonder.Effects {
			if effect.Kind != EffectBuildingEverywhere || effect.ID == "" || actual[effect.ID] || seen[effect.ID] {
				continue
			}
			definition, ok := runtime.ProductionDefinition(effect.ID)
			if !ok || definition.Kind != ProductionBuilding {
				continue
			}
			seen[effect.ID] = true
			group := []Effect(nil)
			for _, buildingEffect := range runtimeProductionEffects(definition) {
				if effectAlreadyEmbeddedInWonder(wonder.Effects, buildingEffect) {
					continue
				}
				group = append(group, buildingEffect)
			}
			if len(group) > 0 {
				groups = append(groups, group)
			}
		}
	}
	return groups
}

func hasEffectiveBuildingMarker(state State, playerID string) bool {
	for _, wonder := range state.Wonders {
		if !wonderAppliesToPlayer(state, wonder, playerID) {
			continue
		}
		for _, effect := range wonder.Effects {
			if effect.Kind == EffectBuildingEverywhere && effect.ID != "" {
				return true
			}
		}
	}
	return false
}

func effectAlreadyEmbeddedInWonder(wonderEffects []Effect, candidate Effect) bool {
	for _, existing := range wonderEffects {
		if existing.Kind != candidate.Kind || existing.Value != candidate.Value {
			continue
		}
		if existing.ID == candidate.ID || (candidate.ID != "" && strings.HasSuffix(existing.ID, ":"+candidate.ID)) {
			return true
		}
	}
	return false
}

func terrainYield(state State, tileID string) (Yield, error) {
	return terrainYieldWithRuntime(state, tileID, nil)
}

func cityTileYieldWithRuntime(state State, tileID string, runtime *rules.RuntimeRules) (Yield, error) {
	tile, ok := tileByID(state, tileID)
	if !ok {
		return Yield{}, errors.New("worked tile does not exist")
	}
	return cityTileYieldAtTile(state, tile, runtime)
}
func cityTileYieldAtTile(state State, tile Tile, runtime *rules.RuntimeRules) (Yield, error) {
	if runtime != nil && runtime.Movement.CityCenterYieldVersion != "" {
		return additiveTerrainTileYield(state, tile, runtime, true)
	}
	if runtime == nil {
		return terrainYieldAtTile(state, tile, nil)
	}
	terrainID := effectiveTerrainAtTile(state, tile)
	if terrain, ok := runtime.Movement.Terrain(terrainID); ok && (terrain.CityFood != 0 || terrain.CityProduction != 0 || terrain.CityGold != 0) {
		yield := Yield{Food: terrain.CityFood, Production: terrain.CityProduction, Gold: terrain.CityGold}
		if tile.River {
			yield.Food += terrain.RiverFood
			yield.Production += terrain.RiverProduction
			yield.Gold += terrain.RiverGold
		}
		return tileYieldWithOverlays(state, tile.ID, yield), nil
	}
	return terrainYieldAtTile(state, tile, runtime)
}

func terrainYieldWithRuntime(state State, tileID string, runtime *rules.RuntimeRules) (Yield, error) {
	tile, ok := tileByID(state, tileID)
	if !ok {
		return Yield{}, errors.New("worked tile does not exist")
	}
	return terrainYieldAtTile(state, tile, runtime)
}
func terrainYieldAtTile(state State, tile Tile, runtime *rules.RuntimeRules) (Yield, error) {
	if runtime != nil && runtime.Movement.CityCenterYieldVersion != "" {
		return additiveTerrainTileYield(state, tile, runtime, false)
	}
	terrainID := effectiveTerrainAtTile(state, tile)
	if runtime != nil {
		if terrain, ok := runtime.Movement.Terrain(terrainID); ok && (terrain.Food != 0 || terrain.Production != 0 || terrain.Gold != 0) {
			yield := Yield{Food: terrain.Food, Production: terrain.Production, Gold: terrain.Gold}
			if tile.River {
				yield.Food += terrain.RiverFood
				yield.Production += terrain.RiverProduction
				yield.Gold += terrain.RiverGold
			}
			return tileYieldWithOverlays(state, tile.ID, yield), nil
		}
	}
	var yield Yield
	switch terrainID {
	case TerrainPlains, "TERRAIN_PLAINS", "TERRAIN_GRASSLAND", "TERRAIN_TUNDRA", "TERRAIN_DESERT", "TERRAIN_SWAMP":
		yield = Yield{Food: 2, Production: 3, Gold: 1}
	case TerrainForest, "TERRAIN_FOREST", "TERRAIN_JUNGLE":
		yield = Yield{Food: 1, Production: 2}
	case TerrainOcean, "TERRAIN_WATER_SHALLOW", "TERRAIN_WATER_DEEP", "TERRAIN_WATER_SHELF", "TERRAIN_WATER_BEACH", "TERRAIN_WATER_KELP", "TERRAIN_WATER_REEF":
		yield = Yield{Food: 1, Gold: 2}
	default:
		return Yield{}, errors.New("unsupported terrain yield")
	}
	return tileYieldWithOverlays(state, tile.ID, yield), nil
}

func tileYieldWithOverlays(state State, tileID string, yield Yield) Yield {
	for _, overlay := range state.Overlays {
		if overlay.TileID == tileID && overlay.Kind == "improvement" && overlay.Remaining == 0 {
			yield.Food += overlay.YieldFood
			yield.Production += overlay.YieldProduction
			yield.Gold += overlay.YieldGold
		}
	}
	return yield
}

func addYield(a, b Yield) Yield {
	a.Food += b.Food
	a.Production += b.Production
	a.Gold += b.Gold
	a.Science += b.Science
	a.Combat += b.Combat
	a.Vision += b.Vision
	a.Victory += b.Victory
	return a
}

func supportedSpecialist(kind string) bool {
	switch kind {
	case "POP_ENTERTAINER", "POP_FARMER", "POP_LABORER", "POP_MERCHANT", "POP_SCIENTIST", "POP_SLAVE":
		return true
	default:
		return false
	}
}

func validateProductionItem(item ProductionItem) error {
	if item.ID == "" || item.Cost < 1 || item.Upkeep < 0 || (item.Scope != "" && item.Scope != "city" && item.Scope != "nation" && item.Scope != "global") || (item.Kind != ProductionUnit && item.Kind != ProductionBuilding && item.Kind != ProductionWonder && item.Kind != ProductionCapitalization && item.Kind != ProductionInfrastructure) {
		return errors.New("production item is invalid")
	}
	return validateEffects(item.Effects)
}

func validateCityState(state State) error {
	return validateCityStatePrepared(state, nil)
}

func validateCityStatePrepared(state State, prepared *stateValidationRules) error {
	read := participantValidationRead{state: &state}
	return read.validateCityStatePrepared(prepared)
}

func (read *participantValidationRead) validateCityStatePrepared(prepared *stateValidationRules) error {
	state := *read.state
	for _, city := range state.Cities {
		if city.NativeEconomy != nil {
			nativeRuntime, err := validationRuntime(state, prepared, false)
			if err != nil {
				return err
			}
			read = read.forRuntime(nativeRuntime)
			break
		}
	}
	for _, city := range state.Cities {
		if err := validateGovernorState(city); err != nil {
			return err
		}
	}
	if state.RecalculatedTurn < 0 || state.RecalculatedTurn > state.Phase.Turn {
		return errors.New("recalculated turn is invalid")
	}
	if err := uniqueIDs("wonder", wonderIDs(state.Wonders)); err != nil {
		return err
	}
	for _, city := range state.Cities {
		if city.ID == "" || city.OwnerID == "" || city.TileID == "" {
			return errors.New("city is invalid")
		}
		if err := read.validateNativeCityEconomy(city); err != nil {
			return err
		}
		if len(state.Tiles) > 0 {
			if _, ok := tileByID(state, city.TileID); !ok {
				return errors.New("city tile does not exist")
			}
		}
		if err := validateEffects(city.Effects); err != nil {
			return err
		}
		specialistTotal := 0
		for kind, count := range city.Specialists {
			if !supportedSpecialist(kind) || count < 0 {
				return errors.New("city specialist assignment is invalid")
			}
			specialistTotal += count
		}
		if specialistTotal > positivePopulation(city.Population) {
			return errors.New("city specialist assignment is invalid")
		}
		for _, building := range city.Buildings {
			if building.ID == "" || building.Upkeep < 0 || validateEffects(building.Effects) != nil {
				return errors.New("building is invalid")
			}
		}
		entryIDs := make(map[string]bool, len(city.Queue))
		for _, item := range city.Queue {
			if err := validateProductionItem(item); err != nil {
				return err
			}
			if item.EntryID != "" {
				if entryIDs[item.EntryID] {
					return errors.New("duplicate production entry identity")
				}
				entryIDs[item.EntryID] = true
			}
		}
	}
	for _, wonder := range state.Wonders {
		if wonder.ID == "" || wonder.OwnerID == "" || wonder.CityID == "" || (wonder.Scope != "" && wonder.Scope != "nation" && wonder.Scope != "global") {
			return errors.New("wonder is invalid")
		}
		if err := validateEffects(wonder.Effects); err != nil {
			return err
		}
	}
	for _, nation := range state.Nations {
		if err := validateEffects(nation.Effects); err != nil {
			return err
		}
	}
	return nil
}

func validateEffects(effects []Effect) error {
	for _, effect := range effects {
		if err := validateNativeTimerEffect(effect); err != nil {
			return err
		}
		if effect.ID == "" {
			return errors.New("effect id is required")
		}
		if validSpecialEliteChanceKind(effect.Kind) {
			continue
		}
		switch effect.Kind {
		case EffectSettler, EffectSettleSize, EffectSettleBuilding, EffectYieldFood, EffectYieldProduction, EffectYieldGold, EffectYieldGoldPerPopulation, EffectBonusGold, EffectHappiness, EffectExertsMartialLaw, EffectMartialLawMaxUnits, EffectMartialLawEffect, EffectMartialLawThreshold, EffectTooManyCitiesThreshold, EffectTooManyCitiesCoefficient, EffectEmpireDistanceScale, EffectMinEmpireDistance, EffectMaxEmpireDistance, EffectAtHomeRadius, EffectOverseasCoef, EffectWorkdayExpectation, EffectPositiveWorkdayCoef, EffectNegativeWorkdayCoef, EffectWagesExpectation, EffectPositiveWagesCoef, EffectNegativeWagesCoef, EffectRationsExpectation, EffectPositiveRationsCoef, EffectNegativeRationsCoef, EffectWarDiscontentMaxUnits, EffectWarDiscontentPerUnit, EffectConquestDistress, EffectConquestDistressDecay, EffectReadyPeaceHP, EffectReadyAlertHP, EffectReadyWarHP, EffectCrimePercent, EffectCrimeCoef, EffectCrimeOffset, EffectMaxPopulation, EffectOvercrowdingLevel, EffectStarvationProtection, EffectAirport, EffectMounted, EffectNoFuelThenCrash, EffectLossMoveToDmgNone, EffectLossMoveToDmgTwo, EffectCantBuild, EffectCanBeGifted, EffectAdvertise, EffectGLHidden, EffectHasPopAndCanBuild, EffectImmuneToHostileTerrain, EffectNoIndex, EffectOnlyBuildOne, EffectThrowParty, EffectVictoryEnslavement, EffectCantCaptureCity, EffectCanBeSued, EffectCanBeExpelled, EffectCanEntrench, EffectCanPillage, EffectBuildingRemovesPopulation, EffectBuildingEverywhere, EffectIgnoreZOC, EffectCombatDefenseVsMountedPercent, EffectCombatDefenseVsAirPercent, EffectWoodenShip, EffectSubmarine, EffectStealth, EffectCanSeeStealth, EffectInvisibleForGlobeSat, EffectCanAttackLand, EffectCanAttackSea, EffectCanAttackAir, EffectCanAttackSpace, EffectCanAttackUnderwater, EffectDefendLand, EffectDefendSea, EffectDefendAir, EffectDefendSpace, EffectDefendUnderwater, EffectCanBombardLand, EffectCanBombardSea, EffectCanBombardAir, EffectCanBombardSpace, EffectCanBombardUnderwater, EffectCanCounterBombard, EffectIsFlanker, EffectCanBeachAssault, EffectParatrooper, EffectParatrooperTransport, EffectSpaceLaunchTurns, EffectSingleUse, EffectDeathEffectsHappy, EffectExplodes, EffectNuclearAttack, EffectCanPirate, EffectCivilian, EffectIsTrader, EffectNoSlaves, EffectIsTelevangelist, EffectActiveDefenseRequiresEnabler, EffectEnableCarrierDefenses, EffectCombatAttackVsWoodenShipPercent, EffectCityWalls, EffectReduceCityWalls, EffectIgnoreCityWalls, EffectProtectFromNukes, EffectProtectFromBioAgents, EffectProtectFromNanoVirus, EffectPreventConversion, EffectPreventSlavery, EffectForceField, EffectFoodVatPercent, EffectAllowGrunts, EffectBrokerage, EffectCapitol, EffectCathedral, EffectDoubleTelevangelists, EffectIsReligious, EffectLowerPeaceMovementPercent, EffectNuclearPlant, EffectTelevision, EffectEliminateNukes, EffectCloseEmbassies, EffectEmbassiesEverywhere, EffectEnableParkRangers, EffectFreeSlaves, EffectGlobalRadar, EffectIncreaseBoatMovement, EffectIncreaseHP, EffectIncreaseBrokerages, EffectIncreaseRegard, EffectIncreaseScientists, EffectPreventConversionEmpire, EffectProhibitSlavers, EffectProtectFromBarbarians, EffectReduceReadinessCost, EffectReformCities, EffectRevoltingCitiesJoinPlayer, EffectSpiesEverywhere, EffectStartGaiaController, EffectTemporaryFullHappiness, EffectPollutersToParks, EffectNoPollutionUnhappiness, EffectGoldPerWaterTradeRoute, EffectGoldPerInternationalTradeRoute, EffectGoldPerTelevision, EffectDecreaseEmpireSize, EffectPollutionPercent, EffectPollutionUnhappyCoef, EffectPollutionPopulationPercent, EffectPollutionProductionPercent, EffectPollution, EffectYieldFoodPercent, EffectYieldProductionPercent, EffectYieldGoldPercent, EffectCombat, EffectVision, EffectProduction, EffectVictory, EffectResearch, EffectResearchPercent, EffectMaxSciencePercent, EffectBonus, EffectCombatAttack, EffectCombatAttackLand, EffectCombatAttackSea, EffectCombatAttackAir, EffectCombatDefense, EffectSoothsaying, EffectFranchise, EffectRulerAssassinated, EffectFreedPopulation, EffectInjunction, EffectLawsuit, EffectWatchful, EffectSpecialEmbassy, EffectSpecialSoothsaying, EffectSpecialSteal, EffectSpecialStealSpecificChance, EffectSpecialCapture, EffectSpecialTerraform, EffectSpecialTerraformTurns, EffectSpecialConvertCity, EffectSpecialCreateFranchise, EffectSpecialInvestigateCity, EffectSpecialPlantNuke, EffectSpecialCauseUnhappiness, EffectSpecialCauseUnhappinessTimer, EffectSpecialCauseUnhappinessAmount, EffectSpecialIndulgenceSales, EffectSpecialInciteRevolution, EffectSpecialInciteRevolutionEliteChance, EffectSpecialInciteRevolutionDeathChance, EffectSpecialSlaveUprising, EffectSpecialBioTerror, EffectSpecialNanoTerror, EffectSpecialPlague, EffectSpecialAssassinateRuler, EffectSpecialSlaveRaid, EffectSpecialSettlerSlaveRaid, EffectSpecialUndergroundRailway, EffectSpecialInjoin, EffectSpecialReform, EffectSpecialCreatePark, EffectSpecialExpel, EffectSpecialSue, EffectDefendAgainstSpies, EffectSpecialConvertCityDeathChance, EffectSpecialCreateFranchiseDeathChance, EffectSpecialInvestigateCityDeathChance, EffectSpecialPlantNukeDeathChance, EffectSpecialPlantNukeEscapeChance, EffectSpecialBioTerrorDeathChance, EffectSpecialNanoTerrorDeathChance, EffectSpecialPlagueDeathChance, EffectSpecialAssassinateRulerDeathChance, EffectSpecialSlaveRaidDeathChance, EffectSpecialSettlerSlaveRaidDeathChance, EffectSpecialUndergroundRailwayDeathChance:
		default:
			return fmt.Errorf("unsupported effect kind %q", effect.Kind)
		}
	}
	return nil
}

func validSpecialEliteChanceKind(kind string) bool {
	if !strings.HasSuffix(kind, "_elite_chance") {
		return false
	}
	switch strings.TrimSuffix(kind, "_elite_chance") {
	case EffectSpecialConvertCity, EffectSpecialCreateFranchise, EffectSpecialInvestigateCity, EffectSpecialPlantNuke, EffectSpecialCauseUnhappiness, EffectSpecialIndulgenceSales, EffectSpecialInciteRevolution, EffectSpecialSlaveUprising, EffectSpecialBioTerror, EffectSpecialNanoTerror, EffectSpecialPlague, EffectSpecialAssassinateRuler, EffectSpecialSlaveRaid, EffectSpecialSettlerSlaveRaid, EffectSpecialUndergroundRailway:
		return true
	default:
		return false
	}
}

func cityByID(state State, id string) (*City, bool) {
	for i := range state.Cities {
		if state.Cities[i].ID == id {
			return &state.Cities[i], true
		}
	}
	return nil, false
}

func cityHasBuilding(city City, id string) bool {
	for _, building := range city.Buildings {
		if building.ID == id && !isObsolete(city.Obsolete, building.ObsoletedBy) {
			return true
		}
	}
	return false
}

func cityHasEffectiveBuilding(state State, city City, id string) bool {
	if cityHasBuilding(city, id) {
		return true
	}
	for _, wonder := range state.Wonders {
		if !wonderAppliesToPlayer(state, wonder, city.OwnerID) {
			continue
		}
		for _, effect := range wonder.Effects {
			if effect.Kind == EffectBuildingEverywhere && effect.ID == id {
				return true
			}
		}
	}
	return false
}

func wonderExists(state State, id string) bool {
	for _, wonder := range state.Wonders {
		if wonder.ID == id && !wonder.Destroyed {
			return true
		}
	}
	return false
}

func requireProductionUnlock(state State, city City, item ProductionItem, runtime *rules.RuntimeRules) error {
	prerequisites := singleOptionalString(item.Prerequisite)
	obsoleteBy := singleOptionalString(item.ObsoletedBy)
	if runtime != nil {
		if production, ok := runtime.ProductionDefinition(item.ID); ok {
			seaCity := cityIsSea(state, city, runtime)
			if production.CantBuildInSea && seaCity || production.CantBuildOnLand && !seaCity || production.CoastalOnly && !cityIsCoastal(state, city, runtime) {
				return errors.New("production prerequisite: city placement")
			}
			if item.Prerequisite != "" && len(production.Prerequisites) > 0 && !containsString(production.Prerequisites, item.Prerequisite) {
				return errors.New("production prerequisite is not met")
			}
			if len(production.Prerequisites) > 0 {
				prerequisites = production.Prerequisites
			}
			for _, requiredBuilding := range production.RequiredBuildings {
				if !cityHasEffectiveBuilding(state, city, requiredBuilding) {
					return errors.New("production prerequisite: required effective building unavailable")
				}
			}
			if len(production.ObsoleteBy) > 0 {
				obsoleteBy = production.ObsoleteBy
			}
		}
		if item.Kind == ProductionUnit {
			if unit, ok := runtime.Unit(item.ID); ok {
				if runtimeUnitHasEffect(unit, EffectCantBuild) {
					return errors.New("production prerequisite: CantBuild unit")
				}
				if item.Prerequisite != "" && len(unit.Prerequisites) > 0 && !containsString(unit.Prerequisites, item.Prerequisite) {
					return errors.New("production prerequisite is not met")
				}
				if len(unit.Prerequisites) > 0 {
					prerequisites = unit.Prerequisites
				}
				if len(unit.ObsoleteBy) > 0 {
					obsoleteBy = unit.ObsoleteBy
				}
			}
		}
	}
	if !hasAllPrerequisites(state, city, prerequisites) || isProductionObsoleteByAny(state, city, obsoleteBy) {
		return errors.New("production prerequisite: missing prerequisite or obsolete content")
	}
	return nil
}

func singleOptionalString(value string) []string {
	if value == "" {
		return nil
	}
	return []string{value}
}

func runtimeUnitHasEffect(unit rules.RuntimeUnitDefinition, kind string) bool {
	for _, effect := range unit.Effects {
		if effect.Kind == kind {
			return true
		}
	}
	return false
}

func cityIsSea(state State, city City, runtime *rules.RuntimeRules) bool {
	tile, ok := tileByID(state, city.TileID)
	if !ok {
		return false
	}
	return terrainIsSea(runtime, tile.Terrain)
}

func cityIsCoastal(state State, city City, runtime *rules.RuntimeRules) bool {
	cityTile, ok := tileByID(state, city.TileID)
	if !ok {
		return false
	}
	if terrainIsSea(runtime, cityTile.Terrain) {
		return true
	}
	for _, tile := range state.Tiles {
		if state.adjacent(cityTile, tile) && terrainIsSea(runtime, tile.Terrain) {
			return true
		}
	}
	return false
}

func terrainIsSea(runtime *rules.RuntimeRules, terrainID string) bool {
	if terrainID == TerrainOcean {
		return true
	}
	if runtime == nil || !runtime.Movement.Configured {
		return false
	}
	terrain, ok := runtime.Movement.Terrain(terrainID)
	return ok && containsString(terrain.Domains, DomainSea) && !containsString(terrain.Domains, DomainLand)
}

func hasPrerequisite(state State, city City, prerequisite string) bool {
	if prerequisite == "" {
		return true
	}
	for _, building := range city.Buildings {
		if building.ID == prerequisite {
			return true
		}
	}
	if wonderExists(state, prerequisite) {
		return true
	}
	nationID := nationForPlayer(state, city.OwnerID)
	for _, nation := range state.Nations {
		if nation.ID == nationID && containsString(nation.Advances, prerequisite) {
			return true
		}
	}
	return false
}

func hasAllPrerequisites(state State, city City, prerequisites []string) bool {
	for _, prerequisite := range prerequisites {
		if !hasPrerequisite(state, city, prerequisite) {
			return false
		}
	}
	return true
}

func isProductionObsolete(state State, city City, obsoleteID string) bool {
	if obsoleteID == "" {
		return false
	}
	nationID := nationForPlayer(state, city.OwnerID)
	for _, nation := range state.Nations {
		if nation.ID == nationID && containsString(nation.Advances, obsoleteID) {
			return true
		}
	}
	return wonderExists(state, obsoleteID)
}

func isProductionObsoleteByAny(state State, city City, obsoleteIDs []string) bool {
	for _, obsoleteID := range obsoleteIDs {
		if isProductionObsolete(state, city, obsoleteID) {
			return true
		}
	}
	return false
}

func nationForPlayer(state State, playerID string) string {
	for _, player := range state.Players {
		if player.ID == playerID {
			return player.NationID
		}
	}
	return ""
}

func hasEffect(effects []Effect, kind string) bool {
	for _, effect := range effects {
		if effect.Kind == kind {
			return true
		}
	}
	return false
}

func isObsoleteForPlayer(state State, playerID string, obsolete []string, required string) bool {
	if isObsolete(obsolete, required) {
		return true
	}
	if required == "" {
		return false
	}
	nationID := nationForPlayer(state, playerID)
	for _, nation := range state.Nations {
		if nation.ID == nationID && containsString(nation.Advances, required) {
			return true
		}
	}
	return false
}

func isObsolete(obsolete []string, required string) bool {
	if required == "" {
		return false
	}
	for _, id := range obsolete {
		if id == required {
			return true
		}
	}
	return false
}

func wonderIDs(wonders []Wonder) []string {
	ids := make([]string, len(wonders))
	for i := range wonders {
		ids[i] = wonders[i].ID
	}
	return ids
}

func decodeCityPayload(raw json.RawMessage, target any) error { return json.Unmarshal(raw, target) }
