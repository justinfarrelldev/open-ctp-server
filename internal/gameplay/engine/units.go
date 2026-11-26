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

const maxArmySize = 12

var ErrObstructed = errors.New("movement obstructed")

type moveUnitPayload struct {
	UnitID  string   `json:"unit_id"`
	Path    []string `json:"path,omitempty"`
	TargetX *int     `json:"target_x,omitempty"`
	TargetY *int     `json:"target_y,omitempty"`
}

type unitPayload struct {
	UnitID string `json:"unit_id"`
}

type upgradeUnitPayload struct {
	UnitID    string `json:"unit_id"`
	UpgradeTo string `json:"upgrade_to"`
}

type embarkPayload struct {
	UnitID      string `json:"unit_id"`
	TransportID string `json:"transport_id"`
}

type disembarkPayload struct {
	UnitID string `json:"unit_id"`
	TileID string `json:"tile_id"`
}

type giftUnitPayload struct {
	UnitID         string `json:"unit_id"`
	TargetPlayerID string `json:"target_player_id"`
}

type pirateTradePayload struct {
	UnitID  string `json:"unit_id"`
	RouteID string `json:"route_id"`
}

type spaceLaunchPayload struct {
	UnitID       string `json:"unit_id"`
	TargetTileID string `json:"target_tile_id"`
}

type nuclearAttackPayload struct {
	UnitID       string `json:"unit_id"`
	TargetTileID string `json:"target_tile_id"`
}

type armyCreatePayload struct {
	ArmyID  string   `json:"army_id"`
	UnitIDs []string `json:"unit_ids"`
}

type armyUnitPayload struct {
	ArmyID string `json:"army_id"`
	UnitID string `json:"unit_id"`
}

func applyUnitCommand(state *State, command Command, runtime *rules.RuntimeRules) (string, error) {
	return applyUnitCommandContext(context.Background(), state, command, runtime)
}

func applyUnitCommandContext(ctx context.Context, state *State, command Command, runtime *rules.RuntimeRules) (string, error) {
	if ctx == nil {
		return "", errors.New("unit command requires context")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := activeActor(*state, command.ActorPlayerID); err != nil {
		return "", err
	}
	switch command.Type {
	case CommandMoveUnit:
		payload, err := decodeMovePayload(command.Payload)
		if err != nil {
			return "", err
		}
		return EventUnitMoved, moveUnitContext(ctx, state, command.ActorPlayerID, payload, runtime)
	case CommandFortify:
		var payload unitPayload
		if err := decodePayload(command.Payload, &payload); err != nil {
			return "", err
		}
		unit, err := ownedUnit(state, command.ActorPlayerID, payload.UnitID)
		if err != nil || unit.TransportID != "" || !unitCanFortify(*unit) {
			return "", invalidUnitAction(err)
		}
		if runtime.NativeUnitResetVersion == rules.NativeUnitResetVersion {
			if unit.NativeMovement == nil || unit.NativeMovement.ResetFlags == nil || unit.NativeMovement.ResetFlags.Version != rules.NativeUnitResetVersion {
				return "", ErrNativeUnitMovementUnavailable
			}
			if !unit.Fortified {
				unit.NativeMovement = cloneNativeUnitMovement(unit.NativeMovement)
				unit.NativeMovement.ResetFlags.Entrenching = true
			}
			unit.Asleep = false
		} else {
			unit.Fortified, unit.Asleep = true, false
		}
		return "unit.fortified", nil
	case CommandSleep, CommandWake:
		var payload unitPayload
		if err := decodePayload(command.Payload, &payload); err != nil {
			return "", err
		}
		unit, err := ownedUnit(state, command.ActorPlayerID, payload.UnitID)
		if err != nil || unit.InSpace || unit.TransportID != "" {
			return "", invalidUnitAction(err)
		}
		unit.Asleep = command.Type == CommandSleep
		if unit.Asleep {
			return "unit.slept", nil
		}
		return "unit.woke", nil
	case CommandUpgradeUnit:
		var payload upgradeUnitPayload
		if err := decodePayload(command.Payload, &payload); err != nil {
			return "", err
		}
		return EventUnitUpgraded, upgradeUnit(state, command.ActorPlayerID, payload, runtime)
	case CommandDisband:
		var payload unitPayload
		if err := decodePayload(command.Payload, &payload); err != nil {
			return "", err
		}
		if _, err := ownedUnit(state, command.ActorPlayerID, payload.UnitID); err != nil {
			return "", err
		}
		return EventUnitDisbanded, removeUnitAndCargoContext(ctx, state, payload.UnitID, NativeUnitDeathDisbanded, "", runtime)
	case CommandEmbark:
		if hasExactBoardingFields(command.Payload) {
			request, err := decodeBoardingRequest(command.Payload)
			if err != nil {
				return "", err
			}
			return "unit.embarked", applyBoarding(ctx, state, command.ActorPlayerID, request, runtime)
		}
		var payload embarkPayload
		if err := decodePayload(command.Payload, &payload); err != nil {
			return "", err
		}
		return "unit.embarked", embark(state, command.ActorPlayerID, payload)
	case CommandDisembark:
		var payload disembarkPayload
		if err := decodePayload(command.Payload, &payload); err != nil {
			return "", err
		}
		return "unit.disembarked", disembarkContext(ctx, state, command.ActorPlayerID, payload, runtime)
	case CommandGiftUnit:
		var payload giftUnitPayload
		if err := decodePayload(command.Payload, &payload); err != nil {
			return "", err
		}
		return EventUnitGifted, giftUnit(state, command.ActorPlayerID, payload)
	case CommandPirateTrade:
		var payload pirateTradePayload
		if err := decodePayload(command.Payload, &payload); err != nil {
			return "", err
		}
		return EventTradeRoutePirated, pirateTrade(state, command.ActorPlayerID, payload, runtime)
	case CommandSpaceLaunch:
		var payload spaceLaunchPayload
		if err := decodePayload(command.Payload, &payload); err != nil {
			return "", err
		}
		return EventUnitLaunched, spaceLaunch(state, command.ActorPlayerID, payload)
	case CommandNuclearAttack:
		if runtime != nil && runtime.NativeNuclearAttack != nil {
			var request NativeNuclearAttackRequest
			if err := decodePayload(command.Payload, &request); err != nil {
				return "", err
			}
			return executeNativeNuclearAttackContext(ctx, state, command.ActorPlayerID, request, runtime)
		}
		var payload nuclearAttackPayload
		if err := decodePayload(command.Payload, &payload); err != nil {
			return "", err
		}
		return nuclearAttackContext(ctx, state, command.ActorPlayerID, payload, runtime)
	case CommandArmyCreate:
		var payload armyCreatePayload
		if err := decodePayload(command.Payload, &payload); err != nil {
			return "", err
		}
		return "army.created", createArmy(state, command.ActorPlayerID, payload, runtime)
	case CommandArmyJoin:
		var payload armyUnitPayload
		if err := decodePayload(command.Payload, &payload); err != nil {
			return "", err
		}
		return "army.joined", joinArmy(state, command.ActorPlayerID, payload)
	case CommandArmyLeave:
		var payload armyUnitPayload
		if err := decodePayload(command.Payload, &payload); err != nil {
			return "", err
		}
		return "army.left", leaveArmy(state, command.ActorPlayerID, payload)
	default:
		return "", fmt.Errorf("unsupported command type %q", command.Type)
	}
}

func decodePayload(raw json.RawMessage, target any) error {
	if len(raw) == 0 || json.Unmarshal(raw, target) != nil {
		return errors.New("invalid unit command payload")
	}
	return nil
}

// ErrPhaseRestricted is safe to classify without disclosing mechanical causes.
var ErrPhaseRestricted = errors.New("action is not eligible in this phase")

func activeActor(state State, actorID string) error {
	if (state.Phase.Mode == "simultaneous" || state.Phase.Mode == "hybrid") && state.Phase.ResolutionLocked {
		return nil
	}
	if state.Phase.ResolutionLocked || state.Phase.ActivePlayerOrder[state.Phase.ActivePlayerIndex] != actorID {
		return ErrPhaseRestricted
	}
	return nil
}

func ownedUnit(state *State, actorID, unitID string) (*Unit, error) {
	for i := range state.Units {
		if state.Units[i].ID == unitID && state.Units[i].OwnerID == actorID {
			return &state.Units[i], nil
		}
	}
	return nil, ErrObstructed
}

func upgradeUnit(state *State, actorID string, payload upgradeUnitPayload, runtime *rules.RuntimeRules) error {
	unit, err := ownedUnit(state, actorID, payload.UnitID)
	if err != nil || payload.UpgradeTo == "" || runtime == nil || unit.TransportID != "" {
		return invalidUnitAction(err)
	}
	currentID := unit.TypeID
	if currentID == "" {
		currentID = producedUnitTypeID(unit.ID)
	}
	current, ok := runtime.Unit(currentID)
	if currentID == "" || !ok || !containsString(current.UpgradeTo, payload.UpgradeTo) {
		return errors.New("unit upgrade is invalid")
	}
	target, ok := runtime.Unit(payload.UpgradeTo)
	if !ok || !playerHasAllPrerequisites(*state, actorID, target.Prerequisites) || !playerMatchesUnitGovernment(*state, actorID, target) {
		return errors.New("unit upgrade is invalid")
	}
	before := *unit
	var nativeMaximum []float64
	if unit.NativeHealth != nil {
		targetUnit := *unit
		targetUnit.TypeID = target.ID
		maximum, err := nativeUnitMaximumHealth(*state, targetUnit, runtime)
		if err != nil {
			return err
		}
		nativeMaximum = []float64{maximum}
	}
	if err := applyUnitDefinition(unit, target, nativeMaximum...); err != nil {
		return err
	}
	return NativePhysicalUnitMutated(state, before)
}

func producedUnitTypeID(unitID string) string {
	parts := strings.Split(unitID, ":")
	if len(parts) >= 4 && parts[0] == "unit" {
		return parts[2]
	}
	return ""
}

func playerMatchesUnitGovernment(state State, playerID string, unit rules.RuntimeUnitDefinition) bool {
	requiredGovernmentIDs := unitRequiredGovernmentIDs(unit)
	if len(requiredGovernmentIDs) == 0 {
		return true
	}
	nation := nationForID(&state, nationForPlayer(state, playerID))
	return nation != nil && containsString(requiredGovernmentIDs, nation.GovernmentID)
}

func playerMatchesRequiredGovernment(state State, playerID, requiredGovernmentID string) bool {
	return playerMatchesUnitGovernment(state, playerID, rules.RuntimeUnitDefinition{RequiredGovernmentID: requiredGovernmentID})
}

func unitRequiredGovernmentIDs(unit rules.RuntimeUnitDefinition) []string {
	if len(unit.RequiredGovernmentIDs) > 0 {
		return unit.RequiredGovernmentIDs
	}
	if unit.RequiredGovernmentID != "" {
		return []string{unit.RequiredGovernmentID}
	}
	return nil
}

func playerHasAllPrerequisites(state State, playerID string, prerequisites []string) bool {
	if len(prerequisites) == 0 {
		return true
	}
	nationID := nationForPlayer(state, playerID)
	for _, nation := range state.Nations {
		if nation.ID != nationID {
			continue
		}
		for _, prerequisite := range prerequisites {
			if !containsString(nation.Advances, prerequisite) && !wonderExists(state, prerequisite) {
				return false
			}
		}
		return true
	}
	return false
}

func applyUnitDefinition(unit *Unit, definition rules.RuntimeUnitDefinition, nativeMaximum ...float64) error {
	legacyCurrent := unitCurrentHealth(*unit)
	if unit.ExactHealth != nil && !validLegacyUnitHealth(*unit) {
		return errors.New("invalid legacy exact HP during upgrade")
	}
	var exact float64
	if unit.NativeHealth != nil {
		current, err := CurrentUnitHealth(*unit)
		if err != nil {
			return err
		}
		if len(nativeMaximum) != 1 || nativeMaximum[0] <= 0 || nativeMaximum[0] > math.MaxInt32 || math.IsNaN(nativeMaximum[0]) || unit.MaxHealth <= 0 {
			return ErrNativeUnitHealthUnavailable
		}
		exact = current * nativeMaximum[0] / float64(unit.MaxHealth)
		if math.IsNaN(exact) || math.IsInf(exact, 0) || exact < 0 || exact > math.MaxInt32 {
			return ErrNativeUnitHealthUnavailable
		}
	}
	oldHealth, oldMaxHealth := unit.Health, unit.MaxHealth
	unit.TypeID = definition.ID
	unit.Domain = definition.Domain
	if err := clearUnitMovement(unit); err != nil {
		return err
	}
	consumeFirstMove(unit)
	unit.MaxMovement = definition.Movement
	unit.Fuel = definition.MaxFuel
	unit.MaxFuel = definition.MaxFuel
	unit.CargoCapacity = definition.TransportCapacity
	unit.CargoDomains = append([]string(nil), definition.CargoDomains...)
	unit.CargoClasses = append([]string(nil), definition.CargoClasses...)
	unit.Size = definition.Size
	unit.Upkeep = definition.Upkeep
	unit.ShieldHunger = definition.ShieldHunger
	unit.FoodHunger = definition.FoodHunger
	unit.NeedsNoSupport = definition.NeedsNoSupport
	unit.IsSpecialForces = definition.IsSpecialForces
	unit.ZOC = definition.ZOC
	unit.Effects = runtimeUnitEffects(definition)
	unit.Attack = definition.Attack
	unit.Defense = definition.Defense
	unit.Ranged = definition.Ranged
	unit.BombardRange = definition.BombardRange
	unit.BombRounds = definition.BombRounds
	unit.ActiveDefenseRange = definition.ActiveDefenseRange
	unit.Strength = definition.Strength
	unit.Armor = definition.Armor
	unit.Firepower = definition.Firepower
	unit.MaxHealth = definition.Health
	if unit.MaxHealth < 1 {
		unit.MaxHealth = 1
	}
	if oldMaxHealth > 0 && oldHealth > 0 {
		unit.Health = oldHealth * unit.MaxHealth / oldMaxHealth
		if unit.Health < 1 {
			unit.Health = 1
		}
	} else {
		unit.Health = unit.MaxHealth
	}
	unit.VisibilityRange = definition.VisibilityRange
	unit.SettleCityTypeID = definition.SettleCityTypeID
	unit.Fortified = false
	if unit.NativeHealth != nil {
		unit.MaxHealth = int(math.Ceil(nativeMaximum[0]))
		if err := SetNativeUnitHealth(unit, exact); err != nil {
			return err
		}
	} else if unit.ExactHealth != nil {
		if err := setLegacyExactHealth(unit, legacyCurrent*float64(unit.MaxHealth)/float64(oldMaxHealth)); err != nil {
			return err
		}
	}
	return nil
}

func invalidUnitAction(err error) error {
	if err != nil {
		return err
	}
	return errors.New("unit action is invalid")
}

func unitCanFortify(unit Unit) bool {
	if hasEffect(unit.Effects, EffectCanEntrench) {
		return true
	}
	return !unitHasRetailCapabilityMetadata(unit)
}

func spaceLaunch(state *State, actorID string, payload spaceLaunchPayload) error {
	unit, err := ownedUnit(state, actorID, payload.UnitID)
	turns := unitSpaceLaunchTurns(unit)
	if err != nil || payload.TargetTileID == "" || unit.TransportID != "" || unit.InSpace || turns < 1 {
		return invalidUnitAction(err)
	}
	native, nativeErr := nativeArmyRosterEnabled(state)
	if nativeErr != nil {
		return nativeErr
	}
	if unit.ArmyID != "" && (!native || !nativeSingletonSource(state, *unit)) {
		leaveUnitArmy(state, unit.ID)
		if state.NativePhysicalOrderError != nil {
			return state.NativePhysicalOrderError
		}
		if native {
			if err := createNativeSingletonArmy(state, unit.ID, "space-split"); err != nil {
				return err
			}
		}
	}
	city, ok := cityByTile(*state, payload.TargetTileID)
	if !ok || city.OwnerID != actorID {
		return errors.New("space launch destination must be an owned city")
	}
	beforePhysical := *unit
	if a, ok := armyByID(state, unit.ArmyID); native && ok && a.NativeBegin != nil {
		a.NativeBegin.LaunchTileID, a.NativeBegin.InSpace = unit.TileID, true
	}
	unit.TileID = ""
	if err := clearUnitMovement(unit); err != nil {
		return err
	}
	consumeFirstMove(unit)
	unit.Fortified = false
	unit.InSpace = true
	unit.ReentryTileID = payload.TargetTileID
	unit.ReentryTurns = turns
	return nativePhysicalUnitMutated(context.Background(), state, beforePhysical, nil, true)
}

func nuclearAttack(state *State, actorID string, payload nuclearAttackPayload, runtime *rules.RuntimeRules) (string, error) {
	return nuclearAttackContext(context.Background(), state, actorID, payload, runtime)
}
func nuclearAttackContext(ctx context.Context, state *State, actorID string, payload nuclearAttackPayload, runtime *rules.RuntimeRules) (string, error) {
	unit, err := ownedUnit(state, actorID, payload.UnitID)
	if err != nil || payload.TargetTileID == "" || unit.TransportID != "" || unit.InSpace || !hasEffect(unit.Effects, EffectNuclearAttack) {
		return "", invalidUnitAction(err)
	}
	city, ok := cityByTile(*state, payload.TargetTileID)
	if !ok || city.OwnerID == actorID {
		return "", errors.New("nuclear attack target must be a foreign city")
	}
	if cityProtectedFromNuclearAttack(*state, city) {
		removeUnitAndCargo(state, unit.ID)
		return EventNuclearAttackFailed, nil
	}
	unitID := unit.ID
	if err := detonateNukeAtCityContext(ctx, state, city.ID, unitID, runtime); err != nil {
		return "", err
	}
	removeUnitAndCargo(state, unitID)
	return EventNuclearAttack, nil
}

func cityProtectedFromNuclearAttack(state State, city City) bool {
	effects := cityEffects(state, city)
	return hasEffect(effects, EffectProtectFromNukes) || hasEffect(effects, EffectForceField)
}

func detonateNukeAtCity(state *State, cityID, sourceUnitID string, runtime *rules.RuntimeRules) {
	if err := detonateNukeAtCityContext(context.Background(), state, cityID, sourceUnitID, runtime); err != nil {
		state.NativePhysicalOrderError = err
	}
}
func detonateNukeAtCityContext(ctx context.Context, state *State, cityID, sourceUnitID string, runtime *rules.RuntimeRules) error {
	if ctx == nil || state == nil {
		return ErrNativeEconomyUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	city, ok := cityByID(*state, cityID)
	if !ok {
		return nil
	}
	cityTileID := city.TileID
	if city.Population >= 3 {
		killed := city.Population * nukePopulationPercent(runtime) / 100
		if killed < 1 {
			killed = 1
		}
		previousPopulation := city.Population
		city.Population -= killed
		if city.Population < 1 {
			city.Population = 1
		}
		recordAICityPopulation(state, *city, previousPopulation)
	} else {
		if nativeWorldEcologyEnabled(runtime) {
			if err := destroyNativeCityInTrial(ctx, state, cityID, runtime); err != nil {
				return err
			}
		} else {
			removeCityByID(state, cityID)
		}
	}
	if tile := tilePointer(state, cityTileID); tile != nil {
		tile.Pollution += nukePollution(runtime)
	}
	addNukeGlobalPollution(state, runtime)
	resolveNukeBlastUnits(state, sourceUnitID, cityTileID)
	resolveNukeBlastImprovements(state, cityTileID)
	if state.NativePhysicalOrderError != nil {
		return state.NativePhysicalOrderError
	}
	return ctx.Err()
}

func unitSpaceLaunchTurns(unit *Unit) int {
	if unit == nil {
		return 0
	}
	turns := 0
	for _, effect := range unit.Effects {
		if effect.Kind == EffectSpaceLaunchTurns && effect.Value > turns {
			turns = effect.Value
		}
	}
	return turns
}

func cityByTile(state State, tileID string) (City, bool) {
	for _, city := range state.Cities {
		if city.TileID == tileID {
			return city, true
		}
	}
	return City{}, false
}

func unitHasRetailCapabilityMetadata(unit Unit) bool {
	for _, effect := range unit.Effects {
		switch effect.Kind {
		case EffectCantCaptureCity, EffectNoFuelThenCrash, EffectCanPillage, EffectBuildingRemovesPopulation, EffectIgnoreZOC, EffectCanAttackLand, EffectCanAttackSea, EffectCanAttackAir, EffectCanAttackSpace, EffectCanAttackUnderwater, EffectSubmarine, EffectWoodenShip,
			EffectSpecialEmbassy, EffectSpecialSoothsaying, EffectSpecialSteal, EffectSpecialStealSpecificChance, EffectSpecialCapture, EffectSpecialTerraform, EffectSpecialTerraformTurns,
			EffectSpecialConvertCity, EffectSpecialCreateFranchise, EffectSpecialInvestigateCity, EffectSpecialPlantNuke, EffectSpecialCauseUnhappiness, EffectSpecialIndulgenceSales, EffectSpecialInciteRevolution, EffectSpecialSlaveUprising, EffectSpecialBioTerror, EffectSpecialNanoTerror, EffectSpecialPlague,
			EffectSpecialAssassinateRuler, EffectSpecialSlaveRaid, EffectSpecialSettlerSlaveRaid, EffectSpecialUndergroundRailway, EffectSpecialInjoin, EffectSpecialReform,
			EffectSpecialCreatePark, EffectSpecialExpel, EffectSpecialSue:
			return true
		}
	}
	return false
}

func moveUnit(state *State, actorID string, payload moveUnitPayload, runtime *rules.RuntimeRules) error {
	return moveUnitContext(context.Background(), state, actorID, payload, runtime)
}
func moveUnitContext(ctx context.Context, state *State, actorID string, payload moveUnitPayload, runtime *rules.RuntimeRules) error {
	var fuel *rules.RuntimeNativeNuclearAttack
	if runtime != nil {
		fuel = runtime.NativeNuclearAttack
	}
	return moveUnitWithNativeFuelContext(ctx, state, actorID, payload, runtime, fuel)
}
func moveUnitWithNativeFuel(state *State, actorID string, payload moveUnitPayload, runtime *rules.RuntimeRules, nuclear *rules.RuntimeNativeNuclearAttack) error {
	return moveUnitWithNativeFuelContext(context.Background(), state, actorID, payload, runtime, nuclear)
}
func moveUnitWithNativeFuelContext(ctx context.Context, state *State, actorID string, payload moveUnitPayload, runtime *rules.RuntimeRules, nuclear *rules.RuntimeNativeNuclearAttack) error {
	return moveUnitWithNativeFuelExecution(ctx, state, actorID, payload, runtime, nuclear, nil)
}

func moveUnitWithNativeFuelExecution(ctx context.Context, state *State, actorID string, payload moveUnitPayload, runtime *rules.RuntimeRules, nuclear *rules.RuntimeNativeNuclearAttack, execution *nativeSourceResolutionSession) error {
	if ctx == nil || state == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// Check the original endpoint BEFORE native-fuel processing splits a path
	// into one-step bodies. A recursive step is not fresh approval to attack.
	if len(payload.Path) > 1 {
		for _, id := range payload.Path[:len(payload.Path)-1] {
			if err := ctx.Err(); err != nil {
				return err
			}
			if city, known := cityByTile(*state, id); known && city.OwnerID != actorID {
				return ErrObstructed
			}
		}
	}
	if execution != nil && len(payload.Path) != 1 {
		return ErrNativeSourceFrameUnavailable
	}
	if nuclear != nil && len(payload.Path) > 1 {
		for _, tile := range payload.Path {
			if err := moveUnitWithNativeFuelContext(ctx, state, actorID, moveUnitPayload{UnitID: payload.UnitID, Path: []string{tile}}, runtime, nuclear); err != nil {
				return err
			}
			if _, alive := unitByID(*state, payload.UnitID); !alive {
				return nil
			}
		}
		return nil
	}
	unit, err := ownedUnit(state, actorID, payload.UnitID)
	if err != nil || unit.TransportID != "" {
		return invalidUnitAction(err)
	}
	if payload.TargetX != nil || payload.TargetY != nil {
		if payload.TargetX == nil || payload.TargetY == nil || len(payload.Path) != 0 {
			return ErrObstructed
		}
		for _, tile := range state.Tiles {
			if tile.X == *payload.TargetX && tile.Y == *payload.TargetY {
				payload.Path = []string{tile.ID}
				break
			}
		}
	}
	if len(payload.Path) == 0 {
		return ErrObstructed
	}
	from, ok := tileByID(*state, unit.TileID)
	if !ok {
		return errors.New("unit location is invalid")
	}
	domains := movementDomains(*state, *unit)
	if len(domains) == 0 {
		return ErrObstructed
	}
	movers := []*Unit{unit}
	if unit.ArmyID != "" {
		army, ok := armyByID(state, unit.ArmyID)
		if !ok {
			return ErrObstructed
		}
		movers = movers[:0]
		for _, id := range army.UnitIDs {
			member, ok := unitByID(*state, id)
			if !ok || member.TileID != unit.TileID {
				return ErrObstructed
			}
			movers = append(movers, member)
		}
	}
	// Simulate each member separately, then commit only after the entire path
	// validates. A slow member's allowance must not be borrowed from the leader.
	budgets := make([]Unit, len(movers))
	for i, mover := range movers {
		budgets[i] = *mover
	}
	visitedColumns := []int{from.X}
	for index, tileID := range payload.Path {
		to, ok := tileByID(*state, tileID)
		if !ok || !state.adjacent(from, to) || !canEnterMovementTile(*state, runtime, actorID, movers, domains, to) {
			return ErrObstructed
		}
		if city, foreign := cityByTile(*state, to.ID); foreign && city.OwnerID != actorID &&
			barbarianAttackBlocked(*state, actorID, city.OwnerID) {
			return ErrObstructed
		}
		cost, ok := terrainCost(*state, runtime, to.ID)
		if !ok {
			return ErrObstructed
		}
		for i := range budgets {
			member := &budgets[i]
			first := member.FirstMove
			if runtime.Movement.RetailMovementVersion != 1 {
				first = nil
			}
			memberCost := UnitStepCost(runtime.Movement.RetailMovementVersion, member.Domain, cost)
			after, admitted, err := unitMovementRemaining(*member, memberCost, first)
			if err != nil {
				return err
			}
			fuel, fueled := member.Fuel, true
			if nuclear == nil {
				fuel, fueled = nativeNuclearFuelRemaining(*member, nil, memberCost)
			}
			if !admitted || !fueled {
				return ErrObstructed
			}
			member.Movement = after.Movement
			member.NativeMovement = after.NativeMovement
			consumeFirstMove(member)
			if member.MaxFuel > 0 {
				member.Fuel = fuel
			}
		}
		visitedColumns = append(visitedColumns, to.X)
		if !moversIgnoreZOC(movers) && inEnemyZOC(*state, runtime, actorID, to.ID, domains) && index != len(payload.Path)-1 {
			return ErrObstructed
		}
		from = to
	}
	movingIDs := make([]string, len(movers))
	for i, mover := range movers {
		movingIDs[i] = mover.ID
		beforePhysical := *mover
		movementContact := prepareNativeSourceMovementContact(ctx, state, beforePhysical, payload.Path, runtime)
		mover.TileID, mover.Fortified = from.ID, false
		if nuclear == nil {
			mover.Movement = budgets[i].Movement
			mover.NativeMovement = cloneNativeUnitMovement(budgets[i].NativeMovement)
			mover.FirstMove, mover.Fuel = budgets[i].FirstMove, budgets[i].Fuel
		}
		if runtime.NativeUnitResetVersion == rules.NativeUnitResetVersion {
			if mover.NativeMovement == nil || mover.NativeMovement.ResetFlags == nil {
				return ErrNativeUnitMovementUnavailable
			}
			mover.NativeMovement = cloneNativeUnitMovement(mover.NativeMovement)
			mover.NativeMovement.ResetFlags.Entrenching = false
		}
		mover.Asleep = false
		recordCircumnavigationColumns(state, mover, visitedColumns, runtime)
		if err := nativePhysicalUnitMutated(ctx, state, beforePhysical, movementContact, false); err != nil {
			return err
		}
	}
	recordDiplomaticTerritorialEntry(state, *unit, payload.Path)
	if _, err := captureMovementDestinationContext(ctx, state, actorID, from.ID, runtime); err != nil {
		return err
	}
	if nuclear != nil {
		cost, known := terrainCost(*state, runtime, from.ID)
		if !known {
			return ErrObstructed
		}
		survivors := false
		for i := len(movingIDs) - 1; i >= 0; i-- {
			unit, alive := unitByID(*state, movingIDs[i])
			if !alive {
				continue
			}
			if _, err := deductNativeUnitMoveCostWithRuntime(state, unit.ID, UnitStepCost(1, unit.Domain, cost), int(nuclear.NonSpaceFuelCost), runtime); err != nil {
				return err
			}
		}
		for _, id := range movingIDs {
			if _, alive := unitByID(*state, id); alive {
				survivors = true
				break
			}
		}
		if !survivors {
			return nil
		}
	}
	state.Fog = append(state.Fog, FogObservation{PlayerID: actorID, TileID: from.ID, Turn: state.Phase.Turn})
	for _, tileID := range payload.Path {
		if err := exploreRuinWithExecution(state, actorID, tileID, runtime, execution); err != nil {
			return err
		}
	}
	return nil
}

// decodeMovePayload accepts either a path or a complete coordinate pair. Wire
// shape validation is shared by immediate execution, planning and replay.
func decodeMovePayload(raw json.RawMessage) (moveUnitPayload, error) {
	var payload moveUnitPayload
	if err := decodePayload(raw, &payload); err != nil {
		return payload, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return payload, ErrObstructed
	}
	_, x := fields["target_x"]
	_, y := fields["target_y"]
	_, path := fields["path"]
	// Presence, not length, selects the wire shape. Even []/null cannot
	// silently combine a path field with coordinate input.
	if (x || y) && (payload.TargetX == nil || payload.TargetY == nil || path) {
		return payload, ErrObstructed
	}
	return payload, nil
}

func recordCircumnavigationColumns(state *State, unit *Unit, columns []int, runtime *rules.RuntimeRules) {
	if state == nil || unit == nil || (unit.Domain != DomainSea && unit.Domain != DomainAmphibious) || len(columns) == 0 {
		return
	}
	for _, column := range columns {
		if !containsInt(unit.CircumnavigatedColumns, column) {
			unit.CircumnavigatedColumns = append(unit.CircumnavigatedColumns, column)
		}
	}
	sort.Ints(unit.CircumnavigatedColumns)
	if runtime == nil || !hasEveryMapColumn(*state, unit.CircumnavigatedColumns) {
		return
	}
	nation := nationForID(state, nationForPlayer(*state, unit.OwnerID))
	if nation == nil {
		return
	}
	feat, ok := runtime.Feat("FEAT_SAILED_AROUND_WORLD")
	if !ok {
		return
	}
	applyRuntimeFeat(state, nation, feat)
}

func hasEveryMapColumn(state State, columns []int) bool {
	if len(state.Tiles) == 0 || len(columns) == 0 {
		return false
	}
	required := map[int]bool{}
	for _, tile := range state.Tiles {
		required[tile.X] = true
	}
	for _, column := range columns {
		delete(required, column)
	}
	return len(required) == 0
}

func containsInt(values []int, target int) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

// Shared accepted hostile movement (walking/landing) boundary. Mechanical
// owner-reset/revolt primitives do NOT imply an attack; keep this separate from
// captureCityAtContext, which is also used after combat already declared war.
func captureMovementDestinationContext(ctx context.Context, state *State, actorID, tileID string, runtime *rules.RuntimeRules) (string, error) {
	if ctx == nil || state == nil {
		return "", ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	// The source lifecycle owns its attack regard and war bookkeeping.
	// Earlier pins retain their published capture-only movement behavior.
	if city, known := cityByTile(*state, tileID); nativeSourceTurnSelected(runtime) && known && city.OwnerID != actorID {
		recordDiplomaticHotAttack(state, actorID, city.OwnerID)
		if err := setWarStateContext(ctx, state, actorID, city.OwnerID, true); err != nil {
			return "", err
		}
		if state.NativePhysicalOrderError != nil {
			return "", state.NativePhysicalOrderError
		}
	}
	return captureCityAtContext(ctx, state, actorID, tileID, runtime)
}

func captureCityAt(state *State, actorID, tileID string, runtimes ...*rules.RuntimeRules) (string, error) {
	return captureCityAtContext(context.Background(), state, actorID, tileID, runtimes...)
}

func captureCityAtContext(ctx context.Context, state *State, actorID, tileID string, runtimes ...*rules.RuntimeRules) (string, error) {
	return changeCityOwnerAt(ctx, state, actorID, tileID, true, runtimes...)
}

func changeCityOwnerAt(ctx context.Context, state *State, actorID, tileID string, conquest bool, runtimes ...*rules.RuntimeRules) (string, error) {
	if ctx == nil || state == nil {
		return "", ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	var runtime *rules.RuntimeRules
	if len(runtimes) > 0 {
		runtime = runtimes[0]
	}
	if runtime == nil {
		var err error
		runtime, err = runtimeRulesForState(*state)
		if err != nil {
			return "", err
		}
	}
	if nativeRouteLifecycleSelected(runtime) {
		if state.NativeSourcePreflight || runtime.ContentHash != state.Rules.ContentHash {
			return "", ErrNativeSourceFrameUnavailable
		}
		if err := nativeTradeHeader(*state, runtime); err != nil {
			return "", err
		}
	}
	// Selected source ownership/capital writers require an actual recipient.
	// Preserve the existing unselected sparse legacy mechanic API; the command
	// gateway independently validates its actor in BOTH profiles.
	if runtime != nil && runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion {
		if _, known := playerByIDValue(*state, actorID); !known {
			return "", errors.New("capture owner is not an actual player")
		}
	}
	for i := range state.Cities {
		if state.Cities[i].TileID == tileID && state.Cities[i].OwnerID != actorID {
			cityID := state.Cities[i].ID
			defeatedOwnerID := state.Cities[i].OwnerID
			defeatedCityCount := ownerCityCount(*state, defeatedOwnerID)
			recapturedByFounder := state.Cities[i].FounderID != "" && state.Cities[i].FounderID == actorID
			if nativeGaiaProfileEnabled(runtime) {
				incoming := state.Cities[i]
				incoming.Buildings = append([]Building(nil), incoming.Buildings...)
				removeCapturedCapitolBuildings(&incoming)
				incoming.OwnerID = actorID
				if err := recordNativeGaiaCityTransfer(state, state.Cities[i], &incoming, runtime); err != nil {
					return "", err
				}
				state.Cities[i].Buildings = incoming.Buildings
			}
			recordAICityObservation(state, AICityLost, state.Cities[i], state.Cities[i].Population)
			removeCapturedCapitolBuildings(&state.Cities[i])
			resetCapturedCityEffects(&state.Cities[i])
			state.Cities[i].OwnerID = actorID
			discardPaidRush(&state.Cities[i])
			state.Cities[i].ProductionBaseline = nil
			transferNativeCityEconomy(state, &state.Cities[i], runtime, conquest, defeatedOwnerID)
			if state.NativePhysicalOrderError != nil {
				return "", state.NativePhysicalOrderError
			}
			recordAICityObservation(state, AICityCaptured, state.Cities[i], 0)
			state.Cities[i].Governor = nil
			normalizeCityConversionOwner(&state.Cities[i])
			if conquest {
				state.Cities[i].ConquestDistress = conquestDistressForOwner(*state, actorID)
			}
			if !nativeRouteLifecycleSelected(runtime) {
				state.TradeRoutes = removeTradeRoutesTouchingCity(state.TradeRoutes, cityID)
			}
			if err := transferCityWondersToOwner(state, cityID, actorID, runtime); err != nil {
				return "", err
			}
			// UnitData::ResetCityOwner2009–2021 transfers wonder ownership BEFORE
			// CityData's incoming/outgoing route kills. Payer stays the OLD payer.
			if err := removeNativeCityTradeRoutesInTrial(ctx, state, cityID, NativeRouteRemovedOwnerChanged, runtime); err != nil {
				return "", err
			}
			if conquest && (runtime == nil || runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion) {
				applyConqueredByForceFeat(state, actorID, defeatedOwnerID, defeatedCityCount, runtime)
			}
			if recapturedByFounder {
				applyCityRecapturedFeat(state, actorID, runtime)
			}
			transferCityTerritory(state, cityID, actorID, runtime)
			return cityID, nil
		}
	}
	return "", nil
}

func resetCapturedCityEffects(city *City) {
	kept := city.Effects[:0]
	for _, effect := range city.Effects {
		if effect.Turns > 0 {
			continue
		}
		switch effect.Kind {
		case EffectFranchise, EffectInjunction, EffectWatchful:
			continue
		default:
			kept = append(kept, effect)
		}
	}
	city.Effects = kept
}

func removeCapturedCapitolBuildings(city *City) {
	kept := city.Buildings[:0]
	for _, building := range city.Buildings {
		if hasEffect(building.Effects, EffectCapitol) {
			continue
		}
		kept = append(kept, building)
	}
	city.Buildings = kept
}

func transferCityWondersToOwner(state *State, cityID, newOwnerID string, runtime *rules.RuntimeRules) error {
	for index := range state.Wonders {
		wonder := &state.Wonders[index]
		if wonder.CityID != cityID || wonder.Destroyed || wonder.OwnerID == newOwnerID {
			continue
		}
		if err := transferNativeGaiaWonder(state, *wonder, newOwnerID, runtime); err != nil {
			return err
		}
		oldWonder := *wonder
		wonder.OwnerID = newOwnerID
		if oldWonder.Scope != "global" {
			if err := refreshLostWonderEffects(state, oldWonder, runtime); err != nil {
				return err
			}
		}
		if err := applyWonderCompletionEffects(state, *wonder, runtime); err != nil {
			return err
		}
	}
	return nil
}

func ownerCityCount(state State, ownerID string) int {
	count := 0
	for _, city := range state.Cities {
		if city.OwnerID == ownerID {
			count++
		}
	}
	return count
}

func applyConqueredByForceFeat(state *State, conquerorPlayerID, defeatedPlayerID string, defeatedCityCount int, runtime *rules.RuntimeRules) {
	if state == nil || runtime == nil || defeatedCityCount != 1 {
		return
	}
	conquerorNation := nationForID(state, nationForPlayer(*state, conquerorPlayerID))
	defeatedNation := nationForID(state, nationForPlayer(*state, defeatedPlayerID))
	if conquerorNation == nil || defeatedNation == nil {
		return
	}
	maxCityCount := defeatedNation.MaxCityCount
	if defeatedCityCount > maxCityCount {
		maxCityCount = defeatedCityCount
	}
	for _, feat := range runtime.Feats {
		if feat.ID != "FEAT_CONQUERED_BY_FORCE" || feat.MinimumCivSize < 1 || maxCityCount < feat.MinimumCivSize {
			continue
		}
		applyRuntimeFeat(state, conquerorNation, feat)
		return
	}
}

func applyCityRecapturedFeat(state *State, founderPlayerID string, runtime *rules.RuntimeRules) {
	if state == nil || runtime == nil {
		return
	}
	founderNation := nationForID(state, nationForPlayer(*state, founderPlayerID))
	if founderNation == nil {
		return
	}
	for _, feat := range runtime.Feats {
		if feat.ID != "FEAT_CITY_RECAPTURED" {
			continue
		}
		applyRuntimeFeat(state, founderNation, feat)
		return
	}
}

func removeTradeRoutesTouchingCity(routes []TradeRoute, cityID string) []TradeRoute {
	kept := routes[:0]
	for _, route := range routes {
		if route.SourceCityID == cityID || route.DestinationCityID == cityID {
			continue
		}
		kept = append(kept, route)
	}
	return kept
}

func conquestDistressForOwner(state State, ownerID string) int {
	nation := nationForID(&state, nationForPlayer(state, ownerID))
	if nation == nil {
		return 0
	}
	distress := 0
	for _, effect := range nation.Effects {
		if effect.Kind == EffectConquestDistress {
			distress += effect.Value
		}
	}
	return distress
}

func embark(state *State, actorID string, payload embarkPayload) error {
	native, nativeErr := nativeArmyRosterEnabled(state)
	if nativeErr != nil {
		return nativeErr
	}
	unit, err := ownedUnit(state, actorID, payload.UnitID)
	if err != nil || unit.TransportID != "" || unit.ArmyID != "" && (!native || !nativeSingletonSource(state, *unit)) {
		return invalidUnitAction(err)
	}
	transport, err := ownedUnit(state, actorID, payload.TransportID)
	if err != nil || transport.ID == unit.ID || transport.TransportID != "" || unit.TileID != transport.TileID || transport.CargoCapacity <= cargoCount(*state, transport.ID) || !transportCanCarryUnit(*transport, *unit) {
		return ErrObstructed
	}
	if unit.ArmyID != "" {
		leaveUnitArmy(state, unit.ID)
		if state.NativePhysicalOrderError != nil {
			return state.NativePhysicalOrderError
		}
	}
	beforePhysical := *unit
	unit.TransportID, unit.TileID, unit.Fortified = transport.ID, "", false
	return NativePhysicalUnitMutated(state, beforePhysical)
}

func transportCanCarryUnit(transport Unit, unit Unit) bool {
	if len(transport.CargoClasses) > 0 {
		for _, cargoClass := range unitCargoClasses(unit) {
			if containsString(transport.CargoClasses, cargoClass) {
				return true
			}
		}
		return false
	}
	if containsString(transport.CargoDomains, unit.Domain) {
		return true
	}
	if unit.Domain == DomainAmphibious {
		return containsString(transport.CargoDomains, DomainLand) || containsString(transport.CargoDomains, DomainSea)
	}
	return false
}

func unitCargoClasses(unit Unit) []string {
	size := unit.Size
	if size == "" {
		size = "Small"
	}
	size = strings.TrimSpace(size)
	if strings.EqualFold(size, "Medium") {
		size = "Med"
	}
	switch strings.ToLower(unit.Domain) {
	case DomainLand:
		return []string{size + "Land"}
	case DomainAir:
		return []string{size + "Air"}
	case DomainSea:
		return []string{size + "Water"}
	case DomainAmphibious:
		return []string{size + "Land", size + "Water"}
	case DomainSpace:
		return []string{size + "Space"}
	default:
		return []string{size + unit.Domain}
	}
}

func disembark(state *State, actorID string, payload disembarkPayload, runtime *rules.RuntimeRules) error {
	return disembarkContext(context.Background(), state, actorID, payload, runtime)
}
func disembarkContext(ctx context.Context, state *State, actorID string, payload disembarkPayload, runtime *rules.RuntimeRules) error {
	if ctx == nil || state == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	unit, err := ownedUnit(state, actorID, payload.UnitID)
	if err != nil || unit.TransportID == "" {
		return invalidUnitAction(err)
	}
	transport, ok := unitByID(*state, unit.TransportID)
	to, found := tileByID(*state, payload.TileID)
	from, originFound := tileByID(*state, transport.TileID)
	if !ok || !found || !originFound || !state.adjacent(from, to) || !canEnterMovementTile(*state, runtime, actorID, []*Unit{unit}, []string{unit.Domain}, to) || stackCount(*state, to.ID) >= maxArmySize {
		return ErrObstructed
	}
	if city, foreign := cityByTile(*state, to.ID); foreign && city.OwnerID != actorID && barbarianAttackBlocked(*state, actorID, city.OwnerID) {
		return ErrObstructed
	}
	cost, ok := terrainCost(*state, runtime, to.ID)
	if !ok {
		return ErrObstructed
	}
	first := unit.FirstMove
	if runtime.Movement.RetailMovementVersion != 1 {
		first = nil
	}
	after, admitted, err := unitMovementRemaining(*unit, UnitStepCost(runtime.Movement.RetailMovementVersion, unit.Domain, cost), first)
	if err != nil {
		return err
	}
	if !admitted {
		return ErrObstructed
	}
	if !cargoKeepsMovementAfterDisembark(*unit, *transport) {
		if err := clearUnitMovement(&after); err != nil {
			return err
		}
	}
	beforePhysical := *unit
	unit.TransportID, unit.TileID, unit.Movement = "", to.ID, after.Movement
	unit.NativeMovement = after.NativeMovement
	consumeFirstMove(unit)
	if err := nativePhysicalUnitMutated(ctx, state, beforePhysical, nil, true); err != nil {
		return err
	}
	_, err = captureMovementDestinationContext(ctx, state, actorID, to.ID, runtime)
	return err
}

func cargoKeepsMovementAfterDisembark(unit Unit, transport Unit) bool {
	if unit.Domain == DomainAir {
		return true
	}
	if hasEffect(unit.Effects, EffectParatrooper) && hasEffect(transport.Effects, EffectParatrooperTransport) {
		return true
	}
	return hasEffect(unit.Effects, EffectCanBeachAssault) && transport.Domain == DomainSea
}

func giftUnit(state *State, actorID string, payload giftUnitPayload) error {
	unit, err := ownedUnit(state, actorID, payload.UnitID)
	target, ok := playerByID(state, payload.TargetPlayerID)
	capital, hasCapital := capitalCity(*state, actorID)
	if err != nil || !ok || target.Lifecycle != PlayerActive || payload.TargetPlayerID == actorID || unit.TileID == "" || unit.TransportID != "" || unit.InSpace || !hasEffect(unit.Effects, EffectCanBeGifted) || !hasCapital {
		return invalidUnitAction(err)
	}
	if cargoCount(*state, unit.ID) > 0 {
		return ErrObstructed
	}
	leaveUnitArmy(state, unit.ID)
	if state.NativePhysicalOrderError != nil {
		return state.NativePhysicalOrderError
	}
	beforePhysical := *unit
	unit.OwnerID = payload.TargetPlayerID
	unit.TileID = capital.TileID
	unit.TransportID = ""
	unit.Fortified = false
	return NativePhysicalUnitMutated(state, beforePhysical)
}

func pirateTrade(state *State, actorID string, payload pirateTradePayload, runtime *rules.RuntimeRules) error {
	unit, err := ownedUnit(state, actorID, payload.UnitID)
	if err != nil || payload.RouteID == "" || unit.TileID == "" || unit.TransportID != "" || unit.InSpace || unit.ArmyID == "" || !hasEffect(unit.Effects, EffectCanPirate) {
		return errors.New("piracy action is invalid")
	}
	army, ok := armyByID(state, unit.ArmyID)
	if !ok || army.OwnerID != actorID {
		return errors.New("piracy action is invalid")
	}
	route, ok := tradeRouteByID(state, payload.RouteID)
	if !ok || !tradeRouteTouchesTile(*state, *route, unit.TileID) || tradeRouteSourceOwner(*state, *route) == actorID {
		return errors.New("piracy action is invalid")
	}
	if err := spendSpecialMove(unit, runtime); err != nil {
		return err
	}
	assignmentChanged := route.PiratingArmyID != unit.ArmyID
	route.PiratingArmyID = unit.ArmyID
	if assignmentChanged && !state.NativeSourcePreflight && runtime != nil && runtime.NativeColdwarHistoryVersion == rules.NativeColdwarHistoryVersion {
		// SetPiratingArmy's StopPiracy violation belongs to the source-route
		// owner, not both endpoints. Attribution needs that owner's actual sight.
		victim := tradeRouteSourceOwner(*state, *route)
		if victim != "" && !isBarbarianPlayer(*state, victim) && !isBarbarianPlayer(*state, actorID) {
			attacker, err := observedNativePirateOwner(context.Background(), *state, victim, unit.ArmyID, MovementSight(*state, victim, false))
			if err != nil {
				attacker = ""
			}
			observeNativeColdwarOutcome(state, runtime, victim, attacker)
		}
	}
	if army, known := armyByID(state, unit.ArmyID); known && army.NativeBegin != nil {
		flags := *army.NativeBegin
		flags.Pirating = true
		army.NativeBegin = &flags
	}
	return nil
}

func tradeRouteByID(state *State, routeID string) (*TradeRoute, bool) {
	for index := range state.TradeRoutes {
		if state.TradeRoutes[index].ID == routeID {
			return &state.TradeRoutes[index], true
		}
	}
	return nil, false
}

func tradeRouteTouchesTile(state State, route TradeRoute, tileID string) bool {
	source, sourceOK := cityByID(state, route.SourceCityID)
	destination, destinationOK := cityByID(state, route.DestinationCityID)
	return (sourceOK && source.TileID == tileID) || (destinationOK && destination.TileID == tileID)
}

func tradeRouteSourceOwner(state State, route TradeRoute) string {
	city, ok := cityByID(state, route.SourceCityID)
	if !ok {
		return ""
	}
	return city.OwnerID
}

func createArmy(state *State, actorID string, payload armyCreatePayload, runtime ...*rules.RuntimeRules) error {
	if err := nativeArmyRequestAllowed(state, payload.ArmyID); err != nil {
		return err
	}
	if payload.ArmyID == "" || len(payload.UnitIDs) == 0 || len(payload.UnitIDs) > maxArmySize || armyExists(*state, payload.ArmyID) {
		return errors.New("army composition is invalid")
	}
	members, err := armyMembers(state, actorID, payload.UnitIDs)
	if err != nil {
		return err
	}
	army := Army{ID: payload.ArmyID, OwnerID: actorID, UnitIDs: append([]string(nil), payload.UnitIDs...)}
	if len(runtime) == 1 && runtime[0] != nil && runtime[0].NativePhysicalOrderVersion == rules.NativePhysicalOrderVersion {
		army.MemberOrderVersion = rules.OriginalArmyMemberOrderVersion
	}
	// ArmyData::Insert appends each actual member before its next callback.
	// Preserve those intermediate prefixes, not a repeated final cohort frame.
	army.UnitIDs = []string{}
	state.Armies = append(state.Armies, army)
	if err := nativeArmyAppended(state, army.ID); err != nil {
		return err
	}
	for _, member := range members {
		invalidateNativeNuclearUnit(state, member.ID)
		if member.ArmyID != "" {
			leaveUnitArmy(state, member.ID)
			if state.NativePhysicalOrderError != nil {
				return state.NativePhysicalOrderError
			}
		}
		before := *member
		actual, ok := armyByID(state, army.ID)
		if !ok {
			return ErrNativeArmyRosterUnknown
		}
		actual.UnitIDs = append(actual.UnitIDs, member.ID)
		member.ArmyID = army.ID
		if err := recordNativeLifecycleGroup(state, before, nil); err != nil {
			return err
		}
	}
	return nil
}

func joinArmy(state *State, actorID string, payload armyUnitPayload) error {
	native, nativeErr := nativeArmyRosterEnabled(state)
	if nativeErr != nil {
		return nativeErr
	}
	army, ok := armyByID(state, payload.ArmyID)
	unit, err := ownedUnit(state, actorID, payload.UnitID)
	if !ok || err != nil || army.OwnerID != actorID || len(army.UnitIDs) >= maxArmySize || unit.ArmyID != "" && (!native || unit.ArmyID == payload.ArmyID || !nativeSingletonSource(state, *unit)) || unit.TransportID != "" {
		return ErrObstructed
	}
	first, ok := unitByID(*state, army.UnitIDs[0])
	if !ok || first.TileID != unit.TileID {
		return ErrObstructed
	}
	invalidateNativeNuclearArmy(state, army.ID)
	invalidateNativeNuclearUnit(state, unit.ID)
	if unit.ArmyID != "" {
		leaveUnitArmy(state, unit.ID)
		if state.NativePhysicalOrderError != nil {
			return state.NativePhysicalOrderError
		}
		army, ok = armyByID(state, payload.ArmyID)
		if !ok {
			return ErrNativeArmyRosterUnknown
		}
	}
	before := *unit
	beforeArmies := nativeLifecycleGroupBefore(state, before)
	army.UnitIDs = append(army.UnitIDs, unit.ID)
	unit.ArmyID = army.ID
	return recordNativeLifecycleGroup(state, before, beforeArmies)
}

func leaveUnitArmy(state *State, unitID string) {
	if _, err := nativeArmyRosterEnabled(state); err != nil {
		noteNativePhysicalMutation(state, err)
		return
	}
	unit, ok := unitByID(*state, unitID)
	if !ok || unit.ArmyID == "" {
		return
	}
	invalidateNativeNuclearUnit(state, unit.ID)
	invalidateNativeNuclearArmy(state, unit.ArmyID)
	before := *unit
	beforeArmies := nativeLifecycleGroupBefore(state, before)
	army, ok := armyByID(state, unit.ArmyID)
	if !ok {
		unit.ArmyID = ""
		noteNativePhysicalMutation(state, recordNativeLifecycleGroup(state, before, beforeArmies))
		return
	}
	army.UnitIDs = removeString(army.UnitIDs, unit.ID)
	unit.ArmyID = ""
	if len(army.UnitIDs) == 0 {
		if err := nativeArmyRemoving(state, army.ID); err != nil {
			noteNativePhysicalMutation(state, err)
			return
		}
		state.Armies = removeArmy(state.Armies, army.ID)
	}
	noteNativePhysicalMutation(state, recordNativeLifecycleGroup(state, before, beforeArmies))
}

func leaveArmy(state *State, actorID string, payload armyUnitPayload) error {
	army, ok := armyByID(state, payload.ArmyID)
	unit, err := ownedUnit(state, actorID, payload.UnitID)
	if !ok || err != nil || army.OwnerID != actorID || unit.ArmyID != army.ID {
		return ErrObstructed
	}
	native, err := nativeArmyRosterEnabled(state)
	if err != nil {
		return err
	}
	if native && nativeSingletonSource(state, *unit) {
		return nil
	}
	leaveUnitArmy(state, unit.ID)
	if state.NativePhysicalOrderError != nil {
		return state.NativePhysicalOrderError
	}
	if native {
		return createNativeSingletonArmy(state, unit.ID, "ungroup")

	}
	return nil
}

func armyMembers(state *State, actorID string, ids []string) ([]*Unit, error) {
	native, nativeErr := nativeArmyRosterEnabled(state)
	if nativeErr != nil {
		return nil, nativeErr
	}
	seen := map[string]bool{}
	members := make([]*Unit, 0, len(ids))
	for _, id := range ids {
		unit, err := ownedUnit(state, actorID, id)
		if err != nil || seen[id] || unit.ArmyID != "" && (!native || !nativeSingletonSource(state, *unit)) || unit.TransportID != "" {
			return nil, ErrObstructed
		}
		seen[id] = true
		members = append(members, unit)
	}
	for _, member := range members[1:] {
		if member.TileID != members[0].TileID {
			return nil, ErrObstructed
		}
	}
	return members, nil
}

func removeUnitAndCargo(state *State, unitID string) {
	runtime, lookupErr := runtimeRulesForState(*state)
	if lookupErr != nil {
		noteNativePhysicalMutation(state, lookupErr)
		return
	}
	if nativeMaterialEnabled(runtime) {
		noteNativePhysicalMutation(state, fmt.Errorf("source death requires actual context/cause callback"))
		return
	}
	native, err := nativePhysicalMutationEnabled(state)
	if err != nil {
		noteNativePhysicalMutation(state, err)
		return
	}
	if native {
		noteNativePhysicalMutation(state, removeNativePhysicalUnitAndCargo(state, unitID))
		return
	}
	removed := map[string]bool{unitID: true}
	for changed := true; changed; {
		changed = false
		for _, unit := range state.Units {
			if removed[unit.TransportID] && !removed[unit.ID] {
				removed[unit.ID], changed = true, true
			}
		}
	}
	units := state.Units[:0]
	for _, unit := range state.Units {
		if !removed[unit.ID] {
			units = append(units, unit)
		} else {
			recordAIPhysicalRemoval(state, unit)
		}
	}
	state.Units = units
	armies := state.Armies[:0]
	for _, army := range state.Armies {
		army.UnitIDs = filterStrings(army.UnitIDs, removed)
		if len(army.UnitIDs) > 0 {
			armies = append(armies, army)
		}
	}
	state.Armies = armies
}

func validateUnitState(state State) error {
	if err := uniqueIDs("tile", tileIDs(state.Tiles)); err != nil {
		return err
	}
	for _, tile := range state.Tiles {
		if tile.ID == "" || !supportedTerrain(tile.Terrain) {
			return errors.New("tile terrain is unsupported")
		}
	}
	for _, unit := range state.Units {
		if unit.ID == "" || unit.OwnerID == "" || (unit.Domain != "" && !supportedDomain(unit.Domain)) || unit.Movement < 0 || unit.MaxMovement < 0 || unit.Fuel < 0 || unit.MaxFuel < 0 || (unit.MaxFuel == 0 && unit.Fuel != 0) || (unit.MaxFuel > 0 && unit.Fuel > unit.MaxFuel) || unit.CargoCapacity < 0 || unit.Upkeep < 0 || unit.ShieldHunger < 0 || unit.FoodHunger < 0 || unit.BombardRange < 0 || unit.BombRounds < 0 || unit.ActiveDefenseRange < 0 || unit.VisibilityRange < 0 || unit.Firepower < 0 || unit.ReentryTurns < 0 {
			return errors.New("unit capability is invalid")
		}
		if unit.InSpace && (unit.TileID != "" || unit.TransportID != "" || unit.ReentryTileID == "") {
			return errors.New("space unit reentry state is invalid")
		}
		if unit.TransportID != "" {
			if unit.TileID != "" || unit.ArmyID != "" {
				return errors.New("cargo must not have a tile or army")
			}
			if _, ok := unitByID(state, unit.TransportID); !ok {
				return errors.New("cargo transport does not exist")
			}
		} else if unit.TileID != "" && len(state.Tiles) > 0 {
			if _, ok := tileByID(state, unit.TileID); !ok {
				return errors.New("unit tile does not exist")
			}
		}
		for _, domain := range unit.CargoDomains {
			if !supportedDomain(domain) {
				return errors.New("cargo domain is unsupported")
			}
		}
	}
	for _, army := range state.Armies {
		if army.MemberOrderVersion != "" && army.MemberOrderVersion != rules.OriginalArmyMemberOrderVersion {
			return errors.New("unsupported native army member order")
		}
	}
	// Pre-Task-8 v1 states did not carry canonical terrain or reciprocal army
	// references. They remain readable but cannot satisfy a unit command's tile checks.
	if len(state.Tiles) == 0 {
		return nil
	}
	seenMembers := map[string]string{}
	for _, army := range state.Armies {
		if army.OwnerID == "" || len(army.UnitIDs) == 0 || len(army.UnitIDs) > maxArmySize {
			return errors.New("army composition is invalid")
		}
		armyTileID := ""
		for _, id := range army.UnitIDs {
			unit, ok := unitByID(state, id)
			if !ok || unit.OwnerID != army.OwnerID || unit.ArmyID != army.ID || unit.TransportID != "" || seenMembers[id] != "" || (armyTileID != "" && unit.TileID != armyTileID) {
				return errors.New("army membership is invalid")
			}
			armyTileID = unit.TileID
			seenMembers[id] = army.ID
		}
	}
	for _, unit := range state.Units {
		if unit.ArmyID != "" && seenMembers[unit.ID] != unit.ArmyID {
			return errors.New("unit army reference is invalid")
		}
	}
	return nil
}

func tileIDs(items []Tile) []string {
	ids := make([]string, len(items))
	for i := range items {
		ids[i] = items[i].ID
	}
	return ids
}
func tileByID(state State, id string) (Tile, bool) {
	for i := range state.Tiles {
		if state.Tiles[i].ID == id {
			return state.Tiles[i], true
		}
	}
	return Tile{}, false
}
func unitByID(state State, id string) (*Unit, bool) {
	for i := range state.Units {
		if state.Units[i].ID == id {
			return &state.Units[i], true
		}
	}
	return nil, false
}
func armyByID(state *State, id string) (*Army, bool) {
	for i := range state.Armies {
		if state.Armies[i].ID == id {
			return &state.Armies[i], true
		}
	}
	return nil, false
}
func armyExists(state State, id string) bool { _, ok := armyByID(&state, id); return ok }
func supportedDomain(domain string) bool {
	return domain == DomainLand || domain == DomainSea || domain == DomainAmphibious || domain == DomainAir || domain == DomainSpace
}
func supportedTerrain(terrain string) bool {
	if strings.HasPrefix(terrain, "TERRAIN_") {
		return true
	}
	switch terrain {
	case TerrainPlains, TerrainForest, TerrainOcean, "shelf", "mountain", "tundra", "desert", "swamp", "grassland":
		return true
	}
	return false
}
func domainCanEnter(runtime *rules.RuntimeRules, domains []string, terrainID string) bool {
	if runtime == nil || !runtime.Movement.Configured {
		return false
	}
	terrain, ok := runtime.Movement.Terrain(terrainID)
	if !ok {
		return false
	}
	for _, domain := range domains {
		if terrain.Allows(domain) {
			return true
		}
	}
	return false
}

func terrainCost(state State, runtime *rules.RuntimeRules, tileID string) (int, bool) {
	if runtime == nil || !runtime.Movement.Configured && runtime.NativeCellObjectsVersion != rules.NativeCellObjectsVersion {
		return 0, false
	}
	tile, known := tileByID(state, tileID)
	if !known {
		return 0, false
	}
	return terrainCostAtTile(state, runtime, tile)
}
func terrainCostAtTile(state State, runtime *rules.RuntimeRules, tile Tile) (int, bool) {
	tileID := tile.ID
	if runtime != nil && runtime.NativeCellObjectsVersion == rules.NativeCellObjectsVersion {
		env, err := sourceCellEnvironmentPrepared(state, tile, runtime)
		if err != nil || tile.NativeCellObjects == nil || env.TerrainMoveCost == nil {
			return 0, false
		}
		return *env.TerrainMoveCost, true
	}
	if runtime == nil || !runtime.Movement.Configured {
		return 0, false
	}
	terrain, ok := runtime.Movement.Terrain(effectiveTerrainAtTile(state, tile))
	if !ok {
		return 0, false
	}
	cost := terrain.Cost
	if tile.River && terrain.RiverCost > 0 && (cost == 0 || terrain.RiverCost < cost) {
		cost = terrain.RiverCost
	}
	if _, cityOnTile := cityByTile(state, tileID); cityOnTile && terrain.CityCost > 0 && (cost == 0 || terrain.CityCost < cost) {
		cost = terrain.CityCost
	}
	for _, overlay := range state.Overlays {
		if overlay.TileID == tileID && overlay.Kind == "improvement" && overlay.Remaining == 0 {
			cost += overlay.MovementCostDelta
		}
	}
	if cost < 1 {
		cost = 1
	}
	return cost, true
}
func containsString(items []string, value string) bool {
	for _, item := range items {
		if item == value {
			return true
		}
	}
	return false
}
func cargoCount(state State, transportID string) int {
	total := 0
	for _, unit := range state.Units {
		if unit.TransportID == transportID {
			total++
		}
	}
	return total
}
func stackCount(state State, tileID string) int {
	total := 0
	for _, unit := range state.Units {
		if unit.TileID == tileID && physicalOnMap(unit) {
			total++
		}
	}
	return total
}
func removeString(items []string, value string) []string {
	result := items[:0]
	for _, item := range items {
		if item != value {
			result = append(result, item)
		}
	}
	return result
}
func removeArmy(items []Army, id string) []Army {
	result := items[:0]
	for _, item := range items {
		if item.ID != id {
			result = append(result, item)
		}
	}
	return result
}
func filterStrings(items []string, removed map[string]bool) []string {
	result := items[:0]
	for _, item := range items {
		if !removed[item] {
			result = append(result, item)
		}
	}
	return result
}

func movementDomains(state State, unit Unit) []string {
	domains := []string{unit.Domain}
	if unit.ArmyID != "" {
		if army, ok := armyByID(&state, unit.ArmyID); ok {
			for _, id := range army.UnitIDs {
				if other, ok := unitByID(state, id); ok && !containsString(domains, other.Domain) {
					domains = append(domains, other.Domain)
				}
			}
		}
	}
	return domains
}
func moversIgnoreZOC(movers []*Unit) bool {
	if len(movers) == 0 {
		return false
	}
	for _, mover := range movers {
		if !hasEffect(mover.Effects, EffectIgnoreZOC) {
			return false
		}
	}
	return true
}

func inEnemyZOC(state State, runtime *rules.RuntimeRules, actorID, tileID string, domains []string) bool {
	tile, ok := tileByID(state, tileID)
	if !ok || runtime == nil || !runtime.Movement.Configured || !runtime.Movement.ZOCStopsPath {
		return false
	}
	for _, unit := range state.Units {
		if !unit.ZOC || unit.OwnerID == actorID || unit.TransportID != "" {
			continue
		}
		source, ok := tileByID(state, unit.TileID)
		if ok && state.adjacent(source, tile) && domainCanEnter(runtime, domains, EffectiveTerrain(state, tile.ID)) {
			return true
		}
	}
	return false
}

func occupiedByEnemy(state State, actorID, tileID string) bool {
	for _, unit := range state.Units {
		if unit.TileID == tileID && unit.OwnerID != actorID {
			return true
		}
	}
	return false
}
