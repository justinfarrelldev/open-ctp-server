package engine

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"sort"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const (
	EffectCombatRanged = "combat_ranged"

	CombatOutcomeAttackerWon  = "attacker_won"
	CombatOutcomeDefenderHeld = "defender_held"
	CombatOutcomeRetreated    = "retreated"
)

type combatPayload struct {
	Version          string `json:"combat_version,omitempty"`
	AdmissionVersion string `json:"admission_version,omitempty"`
	AttackerArmyID   string `json:"attacker_army_id,omitempty"`
	AttackerUnitID   string `json:"attacker_unit_id,omitempty"`
	TargetTileID     string `json:"target_tile_id,omitempty"`
	DefenderArmyID   string `json:"defender_army_id,omitempty"`
}

type bombardPayload struct {
	UnitID       string `json:"unit_id"`
	TargetTileID string `json:"target_tile_id"`
}

// CombatResult retains the legacy aggregate outcome. Versioned cell combat also
// records actual presentation events under an explicit participant-only grant;
// aggregate casualties alone must never be used to manufacture strike histories.
type CombatResult struct {
	Version                string              `json:"combat_version,omitempty"`
	NoncombatPolicyVersion string              `json:"noncombat_policy_version,omitempty"`
	Presentation           *BattlePresentation `json:"presentation,omitempty"`
	AdmissionVersion       string              `json:"admission_version,omitempty"`
	TargetTileID           string              `json:"target_tile_id,omitempty"`
	Outcome                string              `json:"outcome"`
	AttackerCasualties     int                 `json:"attacker_casualties"`
	DefenderCasualties     int                 `json:"defender_casualties"`
	AttackerArmyID         string              `json:"attacker_army_id"`
	DefenderArmyID         string              `json:"defender_army_id,omitempty"`
	CapturedCityID         string              `json:"captured_city_id,omitempty"`
	EnslavedPopulation     int                 `json:"enslaved_population,omitempty"`
}

// Read-only target binding shared by policy routing and actual combat. This
// data never grants body authority or mutates war/RNG. Hybrid policy needs the
// ACTUAL visible defender's owner, not an absent/caller-supplied target ID.
type preparedArmyCombatTarget struct {
	attackers, defenders         *Army
	attackerUnits, defenderUnits []*Unit
	tileID                       string
	defenderOwner                string
}

func prepareArmyCombatTarget(state *State, command Command, prepared ...*rules.RuntimeRules) (*preparedArmyCombatTarget, error) {
	var payload combatPayload
	if err := decodePayload(command.Payload, &payload); err != nil {
		return nil, errors.New("combat target is unavailable")
	}
	if payload.Version != "" {
		return prepareCellCombatTarget(state, command, payload, prepared...)
	}
	if payload.TargetTileID != "" || payload.AttackerUnitID != "" || payload.AdmissionVersion != "" || payload.AttackerArmyID == "" || payload.DefenderArmyID == "" || payload.AttackerArmyID == payload.DefenderArmyID {
		return nil, errors.New("combat target is unavailable")
	}
	attackers, ok := armyByID(state, payload.AttackerArmyID)
	if !ok || attackers.OwnerID != command.ActorPlayerID {
		return nil, errors.New("combat target is unavailable")
	}
	defenders, ok := armyByID(state, payload.DefenderArmyID)
	if !ok || defenders.OwnerID == command.ActorPlayerID {
		return nil, errors.New("combat target is unavailable")
	}
	attackerUnits := combatArmyUnits(*state, *attackers)
	defenderUnits := combatArmyUnits(*state, *defenders)
	if len(attackerUnits) == 0 || len(defenderUnits) == 0 || attackerUnits[0].TileID == "" || defenderUnits[0].TileID == "" || !adjacentTiles(*state, attackerUnits[0].TileID, defenderUnits[0].TileID) || !combatVisible(*state, command.ActorPlayerID, defenderUnits[0].TileID) {
		return nil, errors.New("combat target is unavailable")
	}
	if !legacyCombatCoversCell(*state, command.ActorPlayerID, defenderUnits[0].TileID, defenderUnits) {
		return nil, errCellCombatUnavailable
	}
	return &preparedArmyCombatTarget{attackers: attackers, defenders: defenders, attackerUnits: attackerUnits, defenderUnits: defenderUnits, tileID: defenderUnits[0].TileID, defenderOwner: defenders.OwnerID}, nil
}
func applyCombat(state *State, command Command, sources Sources, runtime *rules.RuntimeRules) (*CombatResult, json.RawMessage, error) {
	if err := activeActor(*state, command.ActorPlayerID); err != nil {
		return nil, nil, err
	}
	var request combatPayload
	if err := decodePayload(command.Payload, &request); err != nil {
		return nil, nil, errors.New("combat target is unavailable")
	}
	if request.Version != "" {
		return applyCellCombat(state, command, request, sources, runtime)
	}
	target, err := prepareArmyCombatTarget(state, command)
	if err != nil {
		return nil, nil, err
	}
	attackers, defenders := target.attackers, target.defenders
	attackerUnits, defenderUnits := target.attackerUnits, target.defenderUnits
	targetTileID := target.tileID
	for _, unit := range append(append([]*Unit(nil), attackerUnits...), defenderUnits...) {
		if unit.Attack < 0 || unit.Defense < 0 || unit.Ranged < 0 || unit.Strength <= 0 || unit.Armor <= 0 || unit.Firepower < 0 || unitCurrentHealth(*unit) <= 0 || unit.NativeHealth == nil && unit.MaxHealth < unit.Health {
			return nil, nil, errors.New("combat unit is invalid")
		}
	}
	if !canArmyFight(*state, attackerUnits, defenderUnits) || barbarianAttackBlocked(*state, attackers.OwnerID, defenders.OwnerID) {
		return nil, nil, errors.New("combat target is unavailable")
	}
	recordDiplomaticHotAttack(state, attackers.OwnerID, defenders.OwnerID)
	attackerID, defenderID := attackers.ID, defenders.ID
	ctx := sources.context
	if ctx == nil {
		ctx = context.Background()
	}
	if err := setWarStateContext(ctx, state, attackers.OwnerID, defenders.OwnerID, true); err != nil {
		return nil, nil, err
	}
	// Native route/trader deaths own and may replace the state roots. Do not
	// fight through borrowed pre-war army/unit pointers after that boundary.
	attackers, ok := armyByID(state, attackerID)
	if !ok {
		return nil, nil, errors.New("combat target is unavailable")
	}
	defenders, ok = armyByID(state, defenderID)
	if !ok {
		return nil, nil, errors.New("combat target is unavailable")
	}
	attackerUnits, defenderUnits = combatArmyUnits(*state, *attackers), combatArmyUnits(*state, *defenders)
	if !legacyCombatCoversCell(*state, command.ActorPlayerID, targetTileID, defenderUnits) {
		return nil, nil, errCellCombatUnavailable
	}
	for _, unit := range attackerUnits {
		markUnitFought(unit, runtime)
	}
	for _, unit := range defenderUnits {
		markUnitFought(unit, runtime)
	}

	result := &CombatResult{AttackerArmyID: attackers.ID, DefenderArmyID: defenders.ID}
	attackerOwner, defenderOwner := attackers.OwnerID, defenders.OwnerID
	attackerUnitIDs, defenderUnitIDs := append([]string{}, attackers.UnitIDs...), append([]string{}, defenders.UnitIDs...)
	// The fixed CTP2-derived sequence is attacker ranged, defender ranged,
	// attacker melee, defender melee, with IDs ordering each line. No rejected
	// command reaches this point, so it cannot advance combat RNG.
	for rounds := 0; rounds < 64 && len(attackerUnits) > 0 && len(defenderUnits) > 0; rounds++ {
		if err := combatStrikeWithRuntime(state, sources, attackerUnits, defenderUnits, true, result, runtime); err != nil {
			return nil, nil, err
		}
		defenderUnits = livingCombatUnits(defenderUnits)
		if len(defenderUnits) == 0 {
			break
		}
		if err := combatStrikeWithRuntime(state, sources, defenderUnits, attackerUnits, true, result, runtime); err != nil {
			return nil, nil, err
		}
		attackerUnits = livingCombatUnits(attackerUnits)
		if len(attackerUnits) == 0 {
			break
		}
		if err := combatStrikeWithRuntime(state, sources, attackerUnits, defenderUnits, false, result, runtime); err != nil {
			return nil, nil, err
		}
		defenderUnits = livingCombatUnits(defenderUnits)
		if len(defenderUnits) == 0 {
			break
		}
		if err := combatStrikeWithRuntime(state, sources, defenderUnits, attackerUnits, false, result, runtime); err != nil {
			return nil, nil, err
		}
		attackerUnits = livingCombatUnits(attackerUnits)
	}
	for _, id := range attackerUnitIDs {
		unit, exists := unitByID(*state, id)
		if exists && unitCurrentHealth(*unit) <= 0 {
			if hasEffect(unit.Effects, EffectDeathEffectsHappy) {
				recordUnitLossForPeaceMovement(state, *unit)
			}
			if err := removeUnitAndCargoContext(ctx, state, id, NativeUnitDeathDiedInAttack, defenderOwner, runtime); err != nil {
				return nil, nil, err
			}
			result.AttackerCasualties++
		}
	}
	for _, id := range defenderUnitIDs {
		unit, exists := unitByID(*state, id)
		if exists && unitCurrentHealth(*unit) <= 0 {
			if hasEffect(unit.Effects, EffectDeathEffectsHappy) {
				recordUnitLossForPeaceMovement(state, *unit)
			}
			if err := removeUnitAndCargoContext(ctx, state, id, NativeUnitDeathAttacked, attackerOwner, runtime); err != nil {
				return nil, nil, err
			}
			result.DefenderCasualties++
		}
	}
	for _, id := range attackerUnitIDs {
		unit, exists := unitByID(*state, id)
		if exists && unitCurrentHealth(*unit) > 0 && hasEffect(unit.Effects, EffectSingleUse) {
			if err := removeUnitAndCargoContext(ctx, state, id, NativeUnitDeathSingleUse, "", runtime); err != nil {
				return nil, nil, err
			}
			result.AttackerCasualties++
		}
	}
	if _, ok := armyByID(state, attackerID); !ok {
		result.Outcome = CombatOutcomeDefenderHeld
		result.EnslavedPopulation, err = applyLegacyArmyVictoryEnslavement(state, defenderID, runtime)
		if err != nil {
			return nil, nil, err
		}
		promoteArmyVeterans(state, defenderID)
	} else if _, ok := armyByID(state, defenderID); !ok && !combatCellHasDefenders(*state, command.ActorPlayerID, targetTileID) {
		result.Outcome = CombatOutcomeAttackerWon
		result.EnslavedPopulation, err = applyLegacyArmyVictoryEnslavement(state, attackerID, runtime)
		if err != nil {
			return nil, nil, err
		}
		attackers, exists := armyByID(state, attackerID)
		if exists && armyCanCaptureTargetCity(*state, *attackers, targetTileID) {
			moveArmyToTile(state, attackerID, targetTileID)
			ctx := sources.context
			if ctx == nil {
				ctx = context.Background()
			} // Legacy direct-kernel callers; Apply binds the real context.
			captured, err := captureCityAtContext(ctx, state, command.ActorPlayerID, targetTileID, runtime)
			if err != nil {
				return nil, nil, err
			}
			result.CapturedCityID = captured
		}
		promoteArmyVeterans(state, attackerID)
	} else {
		result.Outcome = CombatOutcomeRetreated
	}
	eventPayload, err := json.Marshal(result)
	if err != nil {
		return nil, nil, err
	}
	return result, eventPayload, nil
}

func applyLegacyArmyVictoryEnslavement(state *State, armyID string, runtime *rules.RuntimeRules) (int, error) {
	army, ok := armyByID(state, armyID)
	if !ok {
		return 0, nil
	}
	return applyLegacyVictoryEnslavement(state, combatArmyUnits(*state, *army), runtime)
}

// Compatibility ONLY. Native source victory requires actual Aftermath,
// GetSlaveCity, TAIL MakePop, origin bits and immediate legacy trigger order;
// it must never borrow the population-only legacy shortcut.
func applyLegacyVictoryEnslavement(state *State, units []*Unit, runtime *rules.RuntimeRules) (int, error) {
	for _, unit := range units {
		if unitCurrentHealth(*unit) <= 0 || !hasEffect(unit.Effects, EffectVictoryEnslavement) {
			continue
		}
		if runtime != nil && runtime.NativeSourceEventsVersion != "" {
			return 0, ErrNativeSourceTurnCallbacksUnavailable
		}
		if city := nearestOwnedCity(state, unit.OwnerID, unit.TileID); city != nil {
			if city.NativeEconomy != nil {
				return 0, ErrNativeEconomyUnavailable
			}
			if city.Population < 0 || city.Population >= math.MaxInt32 {
				return 0, errors.New("legacy victory population exceeds source range")
			}
			previousPopulation := city.Population
			city.Population++
			recordAICityPopulation(state, *city, previousPopulation)
			return 1, nil
		}
	}
	return 0, nil
}

func nearestOwnedCity(state *State, ownerID, fromTileID string) *City {
	fromTile, ok := tileByID(*state, fromTileID)
	if !ok {
		return nil
	}
	bestIndex := -1
	bestDistance := 0
	for index := range state.Cities {
		city := &state.Cities[index]
		if city.OwnerID != ownerID {
			continue
		}
		cityTile, ok := tileByID(*state, city.TileID)
		if !ok {
			continue
		}
		distance := state.TileDistance(fromTile, cityTile)
		if bestIndex < 0 || distance < bestDistance || distance == bestDistance && city.ID < state.Cities[bestIndex].ID {
			bestIndex = index
			bestDistance = distance
		}
	}
	if bestIndex < 0 {
		return nil
	}
	return &state.Cities[bestIndex]
}

func recordUnitLossForPeaceMovement(state *State, unit Unit) {
	if state == nil || unit.OwnerID == "" {
		return
	}
	nation := nationForID(state, nationForPlayer(*state, unit.OwnerID))
	if nation == nil {
		return
	}
	if nation.PeaceMovement == nil {
		nation.PeaceMovement = &PeaceMovementState{}
	}
	if unitLostAtHome(*state, unit, *nation) {
		nation.PeaceMovement.UnitsLostHome++
	} else {
		nation.PeaceMovement.UnitsLostOverseas++
	}
}

func unitLostAtHome(state State, unit Unit, nation Nation) bool {
	unitTile, ok := tileByID(state, unit.TileID)
	if !ok {
		return true
	}
	radius := atHomeRadiusForNation(nation)
	nearest := -1
	for _, city := range state.Cities {
		if city.OwnerID != unit.OwnerID {
			continue
		}
		cityTile, ok := tileByID(state, city.TileID)
		if !ok {
			continue
		}
		distance := state.TileDistance(unitTile, cityTile)
		if nearest < 0 || distance < nearest {
			nearest = distance
		}
	}
	if nearest < 0 {
		return true
	}
	return nearest <= radius
}

func atHomeRadiusForNation(nation Nation) int {
	radius := 0
	for _, effect := range nation.Effects {
		if effect.Kind == EffectAtHomeRadius && effect.Value > radius {
			radius = effect.Value
		}
	}
	return radius
}

func promoteArmyVeterans(state *State, armyID string) {
	army, ok := armyByID(state, armyID)
	if !ok {
		return
	}
	unitIDs := make(map[string]bool, len(army.UnitIDs))
	for _, unitID := range army.UnitIDs {
		unitIDs[unitID] = true
	}
	for index := range state.Units {
		if unitIDs[state.Units[index].ID] && unitCurrentHealth(state.Units[index]) > 0 {
			state.Units[index].Veteran = true
		}
	}
}

func barbarianAttackBlocked(state State, attackerID, defenderID string) bool {
	return isBarbarianPlayer(state, attackerID) && HasActiveWonderEffect(state, defenderID, EffectProtectFromBarbarians)
}

func isBarbarianPlayer(state State, playerID string) bool {
	if playerID == "barbarian" || playerID == "vandals" || playerID == "PLAYER_INDEX_VANDALS" {
		return true
	}
	player, ok := playerByIDValue(state, playerID)
	if !ok {
		return false
	}
	return player.NationID == "CIVILIZATION_BARBARIAN" || player.NationID == "nation-barbarian" || player.NationID == "barbarian" || player.NationID == "vandals"
}

// Named legacy armies are not the defending cell. Even legacy command paths
// must not enter/capture or announce victory while another living force remains.
func combatCellHasDefenders(state State, attackerOwner, targetTileID string) bool {
	for _, unit := range state.Units {
		if unit.OwnerID != attackerOwner && unit.TileID == targetTileID && unit.TransportID == "" && !unit.InSpace && unitCurrentHealth(unit) > 0 {
			return true
		}
	}
	return false
}

func armyCanCaptureTargetCity(state State, attackers Army, targetTileID string) bool {
	if combatCellHasDefenders(state, attackers.OwnerID, targetTileID) {
		return false
	}
	hasCity := false
	for _, city := range state.Cities {
		if city.TileID == targetTileID {
			hasCity = true
			break
		}
	}
	if !hasCity {
		return true
	}
	for _, unit := range combatArmyUnits(state, attackers) {
		if !hasEffect(unit.Effects, EffectCantCaptureCity) {
			return true
		}
	}
	return false
}

func applyBombard(state *State, command Command, sources Sources, runtime *rules.RuntimeRules) (string, json.RawMessage, error) {
	if a := sources.nativeParticipantProgress; (a != nil && a.callbackBody) || isNativeSourceBombardSubmission(&command) {
		return applyNativeSourceBombardment(state, command, sources, runtime)
	}
	return resolveBombard(state, command, sources, runtime, false)
}

func resolveBombard(state *State, command Command, sources Sources, runtime *rules.RuntimeRules, sourceOpportunity bool) (string, json.RawMessage, error) {
	if err := activeActor(*state, command.ActorPlayerID); err != nil {
		return "", nil, err
	}
	var payload bombardPayload
	if err := decodePayload(command.Payload, &payload); err != nil || payload.UnitID == "" || payload.TargetTileID == "" {
		return "", nil, errors.New("bombard target is unavailable")
	}
	unit, err := ownedUnit(state, command.ActorPlayerID, payload.UnitID)
	if err != nil || unit.TileID == "" || unit.TransportID != "" || unit.Ranged <= 0 || unit.BombardRange < 1 || unit.BombRounds < 1 {
		return "", nil, errors.New("bombard target is unavailable")
	}
	origin, ok := tileByID(*state, unit.TileID)
	targetTile, targetOK := tileByID(*state, payload.TargetTileID)
	if !ok || !targetOK {
		return "", nil, errors.New("bombard target is unavailable")
	}
	if sourceOpportunity {
		if !nativeSourceBombardActionReady(*unit, runtime) || !state.adjacent(origin, targetTile) {
			return "", nil, errors.New("bombard target is unavailable")
		}
	} else if (unit.NativeMovement == nil && unit.Movement < 1) || (unit.NativeMovement != nil && unit.NativeMovement.Current < 1) || !combatVisible(*state, command.ActorPlayerID, payload.TargetTileID) || state.TileDistance(origin, targetTile) > unit.BombardRange {
		return "", nil, errors.New("bombard target is unavailable")
	}
	targets := bombardEligibleTargets(*unit, bombardTargets(*state, command.ActorPlayerID, payload.TargetTileID))
	if len(targets) == 0 {
		if sourceOpportunity {
			return "", nil, ErrNativeSourceFrameUnavailable
		}
		return bombardUndefendedCity(state, command.ActorPlayerID, unit, payload, sources, runtime)
	}
	ctx := sources.context
	if ctx == nil {
		ctx = context.Background()
	}
	if err := setWarStateContext(ctx, state, unit.OwnerID, targets[0].OwnerID, true); err != nil {
		return "", nil, err
	}
	unit, err = ownedUnit(state, command.ActorPlayerID, payload.UnitID)
	if err != nil {
		return "", nil, err
	}
	targets = bombardEligibleTargets(*unit, bombardTargets(*state, command.ActorPlayerID, payload.TargetTileID))
	if len(targets) == 0 {
		return "", nil, errors.New("bombard target is unavailable")
	}
	defenderOwner := targets[0].OwnerID
	activeDefenseHits := 0
	interceptors := activeDefenseInterceptors(*state, command.ActorPlayerID, targets[0].OwnerID, *unit, origin)
	for _, interceptor := range interceptors {
		interceptor.UsedActiveDefense = true
		defense := unit.Defense + combatDefenseModifierWithRuntime(*state, runtime, *unit, *interceptor)
		if defense < 0 {
			defense = 0
		}
		roll := combatRoll(state, sources)
		attack := combatAttackValueWithRuntime(runtime, *interceptor, true)
		if int(roll%1000) < attack*1000/(attack+defense) {
			if err := applyOrdinaryCombatDamage(*state, unit, combatDamage(*interceptor, *unit), runtime, false); err != nil {
				return "", nil, err
			}
			activeDefenseHits++
		}
		if unitCurrentHealth(*unit) <= 0 {
			break
		}
	}
	if unitCurrentHealth(*unit) <= 0 {
		if err := finishBombardAction(unit, runtime, sourceOpportunity); err != nil {
			return "", nil, err
		}
		if err := removeUnitAndCargoContext(ctx, state, payload.UnitID, NativeUnitDeathBombard, defenderOwner, runtime); err != nil {
			return "", nil, err
		}
		payloadJSON, _ := json.Marshal(struct {
			UnitID            string `json:"unit_id"`
			TargetTileID      string `json:"target_tile_id"`
			Hits              int    `json:"hits"`
			Destroyed         int    `json:"destroyed"`
			ActiveDefenseHits int    `json:"active_defense_hits,omitempty"`
		}{UnitID: payload.UnitID, TargetTileID: payload.TargetTileID, ActiveDefenseHits: activeDefenseHits})
		return EventBombarded, payloadJSON, nil
	}
	hits := 0
	for round := 0; round < unit.BombRounds && len(targets) > 0; round++ {
		target := targets[0]
		defense := target.Defense + combatDefenseModifierWithRuntime(*state, runtime, *target, *unit)
		if defense < 0 {
			defense = 0
		}
		roll := combatRoll(state, sources)
		attack := combatAttackValueWithRuntime(runtime, *unit, true)
		if int(roll%1000) < attack*1000/(attack+defense) {
			if err := applyOrdinaryCombatDamage(*state, target, combatDamage(*unit, *target), runtime, false); err != nil {
				return "", nil, err
			}
			hits++
		}
		targets = livingCombatUnits(targets)
	}
	counterBombardHits, err := counterBombard(state, sources, unit, livingCombatUnits(bombardTargets(*state, command.ActorPlayerID, payload.TargetTileID)), runtime)
	if err != nil {
		return "", nil, err
	}
	if err := finishBombardAction(unit, runtime, sourceOpportunity); err != nil {
		return "", nil, err
	}
	destroyed := 0
	targetIDs := []string{}
	for _, target := range bombardTargets(*state, command.ActorPlayerID, payload.TargetTileID) {
		targetIDs = append(targetIDs, target.ID)
	}
	for _, id := range targetIDs {
		target, exists := unitByID(*state, id)
		if exists && unitCurrentHealth(*target) <= 0 {
			if err := removeUnitAndCargoContext(ctx, state, id, NativeUnitDeathBombard, command.ActorPlayerID, runtime); err != nil {
				return "", nil, err
			}
			destroyed++
		}
	}
	unit, alive := unitByID(*state, payload.UnitID)
	if alive && (unitCurrentHealth(*unit) <= 0 || hasEffect(unit.Effects, EffectSingleUse)) {
		cause, killer := NativeUnitDeathSingleUse, ""
		if unitCurrentHealth(*unit) <= 0 {
			cause, killer = NativeUnitDeathBombard, defenderOwner
		}
		if err := removeUnitAndCargoContext(ctx, state, payload.UnitID, cause, killer, runtime); err != nil {
			return "", nil, err
		}
	}
	payloadJSON, _ := json.Marshal(struct {
		UnitID             string `json:"unit_id"`
		TargetTileID       string `json:"target_tile_id"`
		Hits               int    `json:"hits"`
		Destroyed          int    `json:"destroyed"`
		ActiveDefenseHits  int    `json:"active_defense_hits,omitempty"`
		CounterBombardHits int    `json:"counter_bombard_hits,omitempty"`
	}{UnitID: payload.UnitID, TargetTileID: payload.TargetTileID, Hits: hits, Destroyed: destroyed, ActiveDefenseHits: activeDefenseHits, CounterBombardHits: counterBombardHits})
	return EventBombarded, payloadJSON, nil
}

func bombardUndefendedCity(state *State, actorID string, unit *Unit, payload bombardPayload, sources Sources, runtime *rules.RuntimeRules) (string, json.RawMessage, error) {
	city := cityAtTile(state, payload.TargetTileID)
	if city == nil || city.OwnerID == actorID || !unitCanBombardCity(*unit, *city, runtime) {
		return "", nil, errors.New("bombard target is unavailable")
	}
	ctx := sources.context
	if ctx == nil {
		ctx = context.Background()
	}
	if err := setWarStateContext(ctx, state, actorID, city.OwnerID, true); err != nil {
		return "", nil, err
	}
	var err error
	unit, err = ownedUnit(state, actorID, payload.UnitID)
	if err != nil {
		return "", nil, err
	}
	city = cityAtTile(state, payload.TargetTileID)
	if city == nil {
		return "", nil, errors.New("bombard target is unavailable")
	}
	probability := unit.Ranged - cityActualWallDefense(*city)
	if probability < 0 {
		probability = 0
	}
	buildingDestroyed := ""
	if bombardPercentThreshold(retailBombardDestroyBuildingPercent(runtime), probability) > int(combatRoll(state, sources)%100) {
		buildingDestroyed = destroyRandomBombardableBuilding(state, city, sources)
		if buildingDestroyed != "" {
			removeIllegalCityQueueItems(state, city, runtime)
		}
	}
	populationKilled := 0
	if city.Population > 1 && bombardPercentThreshold(retailBombardKillPopulationPercent(runtime), probability) > int(combatRoll(state, sources)%100) {
		previousPopulation := city.Population
		city.Population--
		recordAICityPopulation(state, *city, previousPopulation)
		populationKilled = 1
	}
	if err := finishBombardAction(unit, runtime, false); err != nil {
		return "", nil, err
	}
	if unitCurrentHealth(*unit) <= 0 || hasEffect(unit.Effects, EffectSingleUse) {
		if err := removeUnitAndCargoContext(ctx, state, payload.UnitID, NativeUnitDeathSingleUse, "", runtime); err != nil {
			return "", nil, err
		}
	}
	payloadJSON, _ := json.Marshal(struct {
		UnitID            string `json:"unit_id"`
		TargetTileID      string `json:"target_tile_id"`
		CityID            string `json:"city_id,omitempty"`
		BuildingDestroyed string `json:"building_destroyed,omitempty"`
		PopulationKilled  int    `json:"population_killed,omitempty"`
	}{UnitID: payload.UnitID, TargetTileID: payload.TargetTileID, CityID: city.ID, BuildingDestroyed: buildingDestroyed, PopulationKilled: populationKilled})
	return EventBombarded, payloadJSON, nil
}

func finishBombardAction(unit *Unit, runtime *rules.RuntimeRules, sourceOpportunity bool) error {
	var err error
	if sourceOpportunity {
		// ArmyData::Bombard consumes all movement for non-air bombarders.
		err = clearUnitMovement(unit)
	} else {
		err = deductUnitMovement(unit, 1)
	}
	if err != nil {
		return err
	}
	consumeFirstMove(unit)
	markUnitSpecialAction(unit, runtime)
	return nil
}

func unitCanBombardCity(unit Unit, city City, runtime *rules.RuntimeRules) bool {
	target := Unit{OwnerID: city.OwnerID, TileID: city.TileID, Domain: cityBombardDomain(city, runtime)}
	return unitCanBombardTarget(unit, target)
}

func cityActualWallDefense(city City) int {
	defense := 0
	for _, building := range city.Buildings {
		if value := effectValue(building.Effects, EffectCityWalls); value > defense {
			defense = value
		}
	}
	return defense
}

func cityBombardDomain(city City, runtime *rules.RuntimeRules) string {
	if runtime != nil && city.TypeID != "" {
		for _, definition := range runtime.Units {
			if definition.ID == city.TypeID && definition.Domain != "" {
				return definition.Domain
			}
		}
	}
	return DomainLand
}

func cityAtTile(state *State, tileID string) *City {
	for index := range state.Cities {
		if state.Cities[index].TileID == tileID {
			return &state.Cities[index]
		}
	}
	return nil
}

func bombardPercentThreshold(percent int, probability int) int {
	if percent <= 0 || probability <= 0 {
		return 0
	}
	threshold := percent * probability / 100
	if threshold > 100 {
		return 100
	}
	return threshold
}

func retailBombardDestroyBuildingPercent(runtime *rules.RuntimeRules) int {
	if runtime != nil && runtime.Constants.BombardDestroyBuildingPercent != 0 {
		return runtime.Constants.BombardDestroyBuildingPercent
	}
	return 10
}

func retailBombardKillPopulationPercent(runtime *rules.RuntimeRules) int {
	if runtime != nil && runtime.Constants.BombardKillPopulationPercent != 0 {
		return runtime.Constants.BombardKillPopulationPercent
	}
	return 10
}

func removeIllegalCityQueueItems(state *State, city *City, runtime *rules.RuntimeRules) {
	kept := city.Queue[:0]
	for _, item := range city.Queue {
		if requireProductionUnlock(*state, *city, item, runtime) == nil {
			kept = append(kept, item)
		}
	}
	city.Queue = kept
	discardRushIfFrontRemoved(city)
}

func destroyRandomBombardableBuilding(state *State, city *City, sources Sources) string {
	candidates := make([]int, 0, len(city.Buildings))
	for index, building := range city.Buildings {
		if hasEffect(building.Effects, EffectCapitol) {
			continue
		}
		candidates = append(candidates, index)
	}
	if len(candidates) == 0 {
		return ""
	}
	roll := combatRoll(state, sources)
	removeIndex := candidates[int(roll%uint64(len(candidates)))]
	removedID := city.Buildings[removeIndex].ID
	removed, err := removeBuildingByIDInState(state, city, removedID)
	if err != nil {
		state.NativePhysicalOrderError = err
		return ""
	}
	if !removed {
		return ""
	}
	return removedID
}

func counterBombard(state *State, sources Sources, attacker *Unit, defenders []*Unit, runtime *rules.RuntimeRules) (int, error) {
	hits := 0
	for _, defender := range defenders {
		if unitCurrentHealth(*attacker) <= 0 {
			break
		}
		if !hasEffect(defender.Effects, EffectCanCounterBombard) || defender.Ranged <= 0 || defender.BombRounds < 1 || defender.BombardRange < 1 || !unitWithinBombardRange(*defender, *attacker, *state) || len(bombardEligibleTargets(*defender, []*Unit{attacker})) == 0 {
			continue
		}
		for round := 0; round < defender.BombRounds && unitCurrentHealth(*attacker) > 0; round++ {
			defense := attacker.Defense + combatDefenseModifierWithRuntime(*state, runtime, *attacker, *defender)
			if defense < 0 {
				defense = 0
			}
			roll := combatRoll(state, sources)
			attack := combatAttackValueWithRuntime(runtime, *defender, true)
			if int(roll%1000) < attack*1000/(attack+defense) {
				if err := applyOrdinaryCombatDamage(*state, attacker, combatDamage(*defender, *attacker), runtime, false); err != nil {
					return hits, err
				}
				hits++
			}
		}
	}
	return hits, nil
}

func unitWithinBombardRange(attacker Unit, target Unit, state State) bool {
	origin, ok := tileByID(state, attacker.TileID)
	targetTile, targetOK := tileByID(state, target.TileID)
	return ok && targetOK && state.TileDistance(origin, targetTile) <= attacker.BombardRange
}

func activeDefenseInterceptors(state State, actorID, protectedOwnerID string, attacker Unit, attackerTile Tile) []*Unit {
	interceptors := make([]*Unit, 0)
	for i := range state.Units {
		unit := &state.Units[i]
		if unit.OwnerID == actorID || unit.OwnerID != protectedOwnerID || unit.TransportID != "" || unit.ActiveDefenseRange < 1 || unit.Ranged < 1 || unitCurrentHealth(*unit) <= 0 || unit.UsedActiveDefense {
			continue
		}
		tile, ok := tileByID(state, unit.TileID)
		if !ok || state.TileDistance(tile, attackerTile) > unit.ActiveDefenseRange || !activeDefenseCanDefend(*unit, attacker) || !activeDefenseHasRequiredEnabler(state, *unit) {
			continue
		}
		interceptors = append(interceptors, unit)
	}
	sort.Slice(interceptors, func(i, j int) bool {
		if interceptors[i].Attack != interceptors[j].Attack {
			return interceptors[i].Attack > interceptors[j].Attack
		}
		return interceptors[i].ID < interceptors[j].ID
	})
	return interceptors
}

func activeDefenseHasRequiredEnabler(state State, interceptor Unit) bool {
	if !hasEffect(interceptor.Effects, EffectActiveDefenseRequiresEnabler) {
		return true
	}
	for _, cargo := range state.Units {
		if cargo.TransportID == interceptor.ID && cargo.OwnerID == interceptor.OwnerID && hasEffect(cargo.Effects, EffectEnableCarrierDefenses) {
			return true
		}
	}
	return false
}

func activeDefenseCanDefend(interceptor, attacker Unit) bool {
	if !interceptorHasDefendMetadata(interceptor) {
		return true
	}
	switch attacker.Domain {
	case DomainLand:
		return hasEffect(interceptor.Effects, EffectDefendLand)
	case DomainSea:
		return hasEffect(interceptor.Effects, EffectDefendSea)
	case DomainAir:
		return hasEffect(interceptor.Effects, EffectDefendAir)
	case DomainSpace:
		return hasEffect(interceptor.Effects, EffectDefendSpace)
	case DomainAmphibious:
		return hasEffect(interceptor.Effects, EffectDefendLand) || hasEffect(interceptor.Effects, EffectDefendSea)
	default:
		return true
	}
}

func interceptorHasDefendMetadata(interceptor Unit) bool {
	return hasEffect(interceptor.Effects, EffectDefendLand) || hasEffect(interceptor.Effects, EffectDefendSea) || hasEffect(interceptor.Effects, EffectDefendAir) || hasEffect(interceptor.Effects, EffectDefendSpace) || hasEffect(interceptor.Effects, EffectDefendUnderwater)
}

func bombardTargets(state State, actorID, tileID string) []*Unit {
	targets := make([]*Unit, 0)
	for i := range state.Units {
		if state.Units[i].OwnerID != actorID && state.Units[i].TileID == tileID && state.Units[i].TransportID == "" {
			targets = append(targets, &state.Units[i])
		}
	}
	sort.Slice(targets, func(i, j int) bool { return targets[i].ID < targets[j].ID })
	return targets
}

func canArmyFight(state State, attackers, defenders []*Unit) bool {
	defenderCity := false
	if len(defenders) > 0 {
		for _, city := range state.Cities {
			if city.TileID == defenders[0].TileID {
				defenderCity = true
				break
			}
		}
	}
	for _, attacker := range attackers {
		if attacker.Attack <= 0 && attacker.Ranged <= 0 {
			continue
		}
		for _, defender := range defenders {
			if attackerHasCanAttackMetadata(*attacker) {
				if attackerCanAttackTarget(*attacker, *defender) {
					return true
				}
				continue
			}
			if defenderCity || attacker.Domain == "" || defender.Domain == "" || attacker.Domain == defender.Domain || attacker.Domain == DomainAmphibious || defender.Domain == DomainAmphibious {
				return true
			}
		}
	}
	return false
}

func nativeCellFallbackCanArmyFight(state State, attackers, defenders []*Unit) bool {
	if len(defenders) == 0 || defenders[0] == nil {
		return false
	}
	// ArmyData::CanFight requires a positive melee member BEFORE its city and
	// movement branches. Ranged-only support cannot initiate ordinary combat.
	haveCombat := false
	for _, attacker := range attackers {
		if attacker != nil && attacker.Attack > 0 {
			haveCombat = true
			break
		}
	}
	if !haveCombat {
		return false
	}
	for _, city := range state.Cities {
		if city.TileID == defenders[0].TileID {
			return true
		}
	}
	water := false
	if tile, known := tileByID(state, defenders[0].TileID); known {
		water = isWaterTerrain(tile.Terrain)
	}
	for _, attacker := range attackers {
		if attacker == nil {
			continue
		}
		for _, defender := range defenders {
			if defender == nil {
				continue
			}
			if hasEffect(defender.Effects, EffectSubmarine) && !hasEffect(attacker.Effects, EffectCanAttackUnderwater) {
				continue
			}
			if attackerHasCanAttackMetadata(*attacker) {
				seaAttackException := water && defender.Domain != DomainSea && defender.Domain != DomainAir && hasEffect(attacker.Effects, EffectCanAttackSea)
				if attackerCanAttackTarget(*attacker, *defender) || seaAttackException {
					return true
				}
				continue
			}
			// Explicit bare-legacy domain compatibility remains unavailable as a
			// guess for the source's affirmative sea-attack exception above.
			if attacker.Domain == "" || defender.Domain == "" || attacker.Domain == defender.Domain || attacker.Domain == DomainAmphibious || defender.Domain == DomainAmphibious {
				return true
			}
		}
	}
	return false
}

func attackerHasCanAttackMetadata(attacker Unit) bool {
	return hasEffect(attacker.Effects, EffectCanAttackLand) || hasEffect(attacker.Effects, EffectCanAttackSea) || hasEffect(attacker.Effects, EffectCanAttackAir) || hasEffect(attacker.Effects, EffectCanAttackSpace) || hasEffect(attacker.Effects, EffectCanAttackUnderwater)
}

func attackerCanAttackTarget(attacker, target Unit) bool {
	if hasEffect(target.Effects, EffectSubmarine) {
		return hasEffect(attacker.Effects, EffectCanAttackUnderwater)
	}
	switch target.Domain {
	case DomainLand:
		return hasEffect(attacker.Effects, EffectCanAttackLand)
	case DomainSea:
		return hasEffect(attacker.Effects, EffectCanAttackSea)
	case DomainAir:
		return hasEffect(attacker.Effects, EffectCanAttackAir)
	case DomainSpace:
		return hasEffect(attacker.Effects, EffectCanAttackSpace)
	case DomainAmphibious:
		return hasEffect(attacker.Effects, EffectCanAttackLand) || hasEffect(attacker.Effects, EffectCanAttackSea)
	default:
		return true
	}
}

func bombardEligibleTargets(attacker Unit, targets []*Unit) []*Unit {
	eligible := targets[:0]
	for _, target := range targets {
		if unitCanBombardTarget(attacker, *target) {
			eligible = append(eligible, target)
		}
	}
	return eligible
}

func unitCanBombardTarget(attacker, target Unit) bool {
	if bombarderHasCanBombardMetadata(attacker) {
		return attackerCanBombardTarget(attacker, target)
	}
	return unitCanTarget(attacker, target)
}

func bombarderHasCanBombardMetadata(attacker Unit) bool {
	return hasEffect(attacker.Effects, EffectCanBombardLand) || hasEffect(attacker.Effects, EffectCanBombardSea) || hasEffect(attacker.Effects, EffectCanBombardAir) || hasEffect(attacker.Effects, EffectCanBombardSpace) || hasEffect(attacker.Effects, EffectCanBombardUnderwater)
}

func attackerCanBombardTarget(attacker, target Unit) bool {
	if hasEffect(target.Effects, EffectSubmarine) {
		return hasEffect(attacker.Effects, EffectCanBombardUnderwater)
	}
	switch target.Domain {
	case DomainLand:
		return hasEffect(attacker.Effects, EffectCanBombardLand)
	case DomainSea:
		return hasEffect(attacker.Effects, EffectCanBombardSea)
	case DomainAir:
		return hasEffect(attacker.Effects, EffectCanBombardAir)
	case DomainSpace:
		return hasEffect(attacker.Effects, EffectCanBombardSpace)
	case DomainAmphibious:
		return hasEffect(attacker.Effects, EffectCanBombardLand) || hasEffect(attacker.Effects, EffectCanBombardSea)
	default:
		return true
	}
}

func combatEligibleTargets(attacker Unit, targets []*Unit) []*Unit {
	eligible := targets[:0]
	for _, target := range targets {
		if unitCanTarget(attacker, *target) {
			eligible = append(eligible, target)
		}
	}
	return eligible
}

func unitCanTarget(attacker, target Unit) bool {
	if attackerHasCanAttackMetadata(attacker) {
		return attackerCanAttackTarget(attacker, target)
	}
	return attacker.Domain == "" || target.Domain == "" || attacker.Domain == target.Domain || attacker.Domain == DomainAmphibious || target.Domain == DomainAmphibious
}

func combatStrike(state *State, sources Sources, attackers, defenders []*Unit, ranged bool, result *CombatResult) {
	combatStrikeWithRuntime(state, sources, attackers, defenders, ranged, result, nil)
}

func combatStrikeWithRuntime(state *State, sources Sources, attackers, defenders []*Unit, ranged bool, result *CombatResult, runtime *rules.RuntimeRules) error {
	for attackerIndex, attacker := range attackers {
		if unitCurrentHealth(*attacker) <= 0 || (ranged && attacker.Ranged <= 0) || (!ranged && attacker.Attack <= 0) {
			continue
		}
		target := combatStrikeTarget(*attacker, attackerIndex, defenders, ranged)
		if target == nil {
			continue
		}
		attack := combatAttackValue(*attacker, ranged)
		attack += combatAttackModifierWithRuntime(*state, runtime, *attacker, *target)
		attack = combatVeteranAdjustedAttackWithRuntime(runtime, *attacker, attack)
		defense := target.Defense + combatDefenseModifierWithRuntime(*state, runtime, *target, *attacker)
		if attack <= 0 || defense < 0 {
			continue
		}
		roll := combatRoll(state, sources)
		if int(roll%1000) < attack*1000/(attack+defense) {
			damage := combatDamage(*attacker, *target)
			if err := applyOrdinaryCombatDamage(*state, target, damage, runtime, true); err != nil {
				return err
			}
		}
	}
	return nil
}

func combatStrikeTarget(attacker Unit, attackerIndex int, defenders []*Unit, ranged bool) *Unit {
	if ranged {
		return combatRangedTarget(attacker, attackerIndex, defenders)
	}
	return combatMeleeTarget(attacker, attackerIndex, defenders)
}

func combatRangedTarget(attacker Unit, attackerIndex int, defenders []*Unit) *Unit {
	for delta := 0; delta < len(defenders); delta++ {
		if row := attackerIndex + delta; defenderAtRowCanBeTargeted(attacker, defenders, row) {
			return defenders[row]
		}
		if delta != 0 {
			if row := attackerIndex - delta; defenderAtRowCanBeTargeted(attacker, defenders, row) {
				return defenders[row]
			}
		}
	}
	return firstEligibleLivingTarget(attacker, defenders)
}

func combatMeleeTarget(attacker Unit, attackerIndex int, defenders []*Unit) *Unit {
	if defenderAtRowCanBeTargeted(attacker, defenders, attackerIndex) {
		return defenders[attackerIndex]
	}
	sameRowOccupied := defenderRowOccupied(defenders, attackerIndex)
	if !hasEffect(attacker.Effects, EffectIsFlanker) {
		if sameRowOccupied {
			return firstEligibleLivingTarget(attacker, defenders)
		}
		return nil
	}
	for delta := 1; delta < len(defenders); delta++ {
		if row := attackerIndex + delta; defenderAtRowCanBeTargeted(attacker, defenders, row) {
			return defenders[row]
		}
		if row := attackerIndex - delta; defenderAtRowCanBeTargeted(attacker, defenders, row) {
			return defenders[row]
		}
	}
	if sameRowOccupied {
		return firstEligibleLivingTarget(attacker, defenders)
	}
	return nil
}

func defenderRowOccupied(defenders []*Unit, row int) bool {
	return row >= 0 && row < len(defenders) && defenders[row] != nil && unitCurrentHealth(*defenders[row]) > 0
}

func firstEligibleLivingTarget(attacker Unit, defenders []*Unit) *Unit {
	for _, defender := range defenders {
		if defender != nil && unitCurrentHealth(*defender) > 0 && unitCanTarget(attacker, *defender) {
			return defender
		}
	}
	return nil
}

func defenderAtRowCanBeTargeted(attacker Unit, defenders []*Unit, row int) bool {
	if row < 0 || row >= len(defenders) || defenders[row] == nil || unitCurrentHealth(*defenders[row]) <= 0 {
		return false
	}
	return unitCanTarget(attacker, *defenders[row])
}

func combatAttackValue(unit Unit, ranged bool) int {
	if ranged {
		return unit.Ranged
	}
	return unit.Attack
}

func combatAttackValueWithRuntime(runtime *rules.RuntimeRules, unit Unit, ranged bool) int {
	return combatVeteranAdjustedAttackWithRuntime(runtime, unit, combatAttackValue(unit, ranged))
}

func combatVeteranAdjustedAttackWithRuntime(runtime *rules.RuntimeRules, unit Unit, attack int) int {
	if attack <= 0 || !unit.Veteran {
		return attack
	}
	coef := retailVeteranCoefPercent(runtime)
	return attack + attack*coef/100
}

func retailVeteranCoefPercent(runtime *rules.RuntimeRules) int {
	if runtime != nil && runtime.Constants.VeteranCoefPercent != 0 {
		return runtime.Constants.VeteranCoefPercent
	}
	return 50
}

func combatDamage(attacker, target Unit) int {
	armor := target.Armor
	if armor < 1 {
		armor = 1
	}
	damage := attacker.Strength / armor
	if damage < 1 {
		damage = 1
	}
	firepower := attacker.Firepower
	if firepower < 1 {
		firepower = 1
	}
	return damage * firepower
}

func readinessAdjustedCombatDamage(state State, target Unit, baseDamage int) int {
	if baseDamage < 1 {
		baseDamage = 1
	}
	modifierCentis := readinessHPModifierCentis(state, target.OwnerID)
	if modifierCentis <= 0 {
		modifierCentis = 100
	}
	damage := (baseDamage*100 + modifierCentis - 1) / modifierCentis
	if damage < 1 {
		return 1
	}
	return damage
}

func readinessHPModifierCentis(state State, ownerID string) int {
	nation := nationForID(&state, nationForPlayer(state, ownerID))
	if nation == nil {
		return 100
	}
	kind := EffectReadyWarHP
	switch nation.Readiness {
	case "peace":
		kind = EffectReadyPeaceHP
	case "alert":
		kind = EffectReadyAlertHP
	case "war", "":
		kind = EffectReadyWarHP
	}
	modifier := 0
	for _, effect := range nation.Effects {
		if effect.Kind == kind && effect.Value > modifier {
			modifier = effect.Value
		}
	}
	if modifier <= 0 {
		return 100
	}
	return modifier
}

func combatRoll(state *State, sources Sources) uint64 {
	if state.RetailRNG != nil {
		return state.RetailRNG.Raw()
	}
	for i := range state.RNG {
		if state.RNG[i].Domain == RNGDomainCombat {
			next, value := sources.RNG.Next(RNGDomainCombat, state.RNG[i].State)
			state.RNG[i].State = next
			return value
		}
	}
	return 0
}

func combatArmyUnits(state State, army Army) []*Unit {
	units := make([]*Unit, 0, len(army.UnitIDs))
	for _, id := range army.UnitIDs {
		if unit, ok := unitByID(state, id); ok {
			units = append(units, unit)
		}
	}
	sort.Slice(units, func(i, j int) bool { return units[i].ID < units[j].ID })
	return units
}

func livingCombatUnits(units []*Unit) []*Unit {
	living := units[:0]
	for _, unit := range units {
		if unitCurrentHealth(*unit) > 0 {
			living = append(living, unit)
		}
	}
	return living
}

func combatDefenseModifier(state State, unit Unit, attacker Unit) int {
	return combatDefenseModifierWithRuntime(state, nil, unit, attacker)
}

func combatDefenseModifierWithRuntime(state State, runtime *rules.RuntimeRules, unit Unit, attacker Unit) int {
	return combatDefenseModifierWithCity(state, runtime, unit, attacker, true)
}

func combatDefenseModifierWithCity(state State, runtime *rules.RuntimeRules, unit, attacker Unit, includeCity bool) int {
	return combatDefenseModifierWithPolicies(state, runtime, unit, attacker, combatDefenseParts{city: includeCity, mounted: true, air: true, position: true})
}

type combatDefenseParts struct{ city, mounted, air, position bool }

func combatDefenseModifierWithPolicies(state State, runtime *rules.RuntimeRules, unit, attacker Unit, parts combatDefenseParts) int {
	modifier := combatModifierWithPosition(state, runtime, unit, false, parts.city, parts.position)
	if parts.position {
		modifier += tileImprovementDefenseModifier(state, unit)
	}
	if parts.city {
		cityWallDefense := cityWallDefenseAt(state, unit.TileID)
		if hasEffect(attacker.Effects, EffectIgnoreCityWalls) {
			modifier -= cityWallDefense
		} else if cityWallDefense != 0 {
			modifier += ownerEffectSum(state, attacker.OwnerID, EffectReduceCityWalls)
		}
	}
	if parts.mounted && hasEffect(attacker.Effects, EffectMounted) {
		modifier += unit.Defense * effectValue(unit.Effects, EffectCombatDefenseVsMountedPercent) / 100
	}
	if parts.air && attacker.Domain == DomainAir {
		modifier += unit.Defense * effectValue(unit.Effects, EffectCombatDefenseVsAirPercent) / 100
	}
	return modifier
}

func tileImprovementDefenseModifier(state State, unit Unit) int {
	if unit.TileID == "" || unit.Defense <= 0 {
		return 0
	}
	modifier := 0
	for _, overlay := range state.Overlays {
		if overlay.TileID == unit.TileID && overlay.Kind == "improvement" && overlay.Remaining == 0 {
			modifier += unit.Defense * overlay.DefenseBonusPercent / 100
		}
	}
	return modifier
}

func cityWallDefenseAt(state State, tileID string) int {
	for _, city := range state.Cities {
		if city.TileID == tileID {
			return effectValue(cityLocalEffects(state, city), EffectCityWalls)
		}
	}
	return 0
}

func combatAttackModifier(state State, unit Unit, target Unit) int {
	return combatAttackModifierWithRuntime(state, nil, unit, target)
}

func combatAttackModifierWithRuntime(state State, runtime *rules.RuntimeRules, unit Unit, target Unit) int {
	modifier := combatModifierWithRuntime(state, runtime, unit, true)
	if hasEffect(target.Effects, EffectWoodenShip) {
		modifier += unit.Attack * effectValue(unit.Effects, EffectCombatAttackVsWoodenShipPercent) / 100
	}
	for _, city := range state.Cities {
		if city.TileID == unit.TileID {
			modifier += effectsModifierAgainst(cityLocalEffects(state, city), true, target.Domain)
		}
	}
	return modifier
}

func combatModifier(state State, unit Unit, attack bool) int {
	return combatModifierWithRuntime(state, nil, unit, attack)
}

func combatModifierWithRuntime(state State, runtime *rules.RuntimeRules, unit Unit, attack bool) int {
	return combatModifierWithCity(state, runtime, unit, attack, true)
}

func combatModifierWithCity(state State, runtime *rules.RuntimeRules, unit Unit, attack, includeCity bool) int {
	return combatModifierWithPosition(state, runtime, unit, attack, includeCity, true)
}

func combatModifierWithPosition(state State, runtime *rules.RuntimeRules, unit Unit, attack, includeCity, includePosition bool) int {
	modifier := effectsModifierAgainst(unit.Effects, attack, "")
	if includePosition && !attack && unit.Fortified {
		modifier++
	}
	if !attack {
		if includePosition {
			if tile, ok := tileByID(state, unit.TileID); ok {
				modifier += terrainDefenseModifier(runtime, tile, unit.Defense)
			}
		}
		if includeCity {
			for _, city := range state.Cities {
				if city.TileID == unit.TileID {
					modifier += effectsModifierAgainst(cityLocalEffects(state, city), false, "")
				}
			}
		}
	}
	for _, player := range state.Players {
		if player.ID == unit.OwnerID {
			for _, nation := range state.Nations {
				if nation.ID == player.NationID {
					modifier += effectsModifierAgainst(nation.Effects, attack, "")
				}
			}
		}
	}
	return modifier
}

func terrainDefenseModifier(runtime *rules.RuntimeRules, tile Tile, defense int) int {
	if defense <= 0 {
		return 0
	}
	terrainID := tile.Terrain
	if runtime != nil {
		if terrain, ok := runtime.Movement.Terrain(terrainID); ok {
			percent := terrain.DefenseBonusPercent
			if tile.River {
				percent += terrain.RiverDefenseBonusPercent
			}
			return defense * percent / 100
		}
	}
	if terrainID == TerrainForest {
		return 1
	}
	return 0
}

func effectsModifierAgainst(effects []Effect, attack bool, targetDomain string) int {
	kind := EffectCombatDefense
	if attack {
		kind = EffectCombatAttack
	}
	value := 0
	for _, effect := range effects {
		if effect.Kind == kind || effect.Kind == EffectCombat || attack && combatAttackDomainEffectApplies(effect.Kind, targetDomain) {
			value += effect.Value
		}
	}
	return value
}

func combatAttackDomainEffectApplies(kind, targetDomain string) bool {
	switch kind {
	case EffectCombatAttackLand:
		return targetDomain == DomainLand || targetDomain == DomainAmphibious
	case EffectCombatAttackSea:
		return targetDomain == DomainSea || targetDomain == DomainAmphibious
	case EffectCombatAttackAir:
		return targetDomain == DomainAir
	default:
		return false
	}
}

const combatDefaultSightRadius = 2

func combatVisible(state State, playerID, tileID string) bool {
	if HasActiveWonderEffect(state, playerID, EffectGlobalRadar) {
		return true
	}
	for _, seen := range state.Fog {
		if seen.PlayerID == playerID && seen.TileID == tileID {
			return true
		}
	}
	return combatCurrentlyVisible(state, playerID, tileID)
}

func combatCurrentlyVisible(state State, playerID, tileID string) bool {
	target, ok := tileByID(state, tileID)
	if !ok {
		return false
	}
	for _, unit := range state.Units {
		if unit.OwnerID != playerID || unit.TileID == "" || unit.TransportID != "" {
			continue
		}
		radius := combatDefaultSightRadius
		if unit.VisibilityRange > radius {
			radius = unit.VisibilityRange
		}
		if combatTileVisibleFrom(state, unit.TileID, target, radius) {
			return true
		}
	}
	for _, city := range state.Cities {
		if city.OwnerID == playerID && combatTileVisibleFrom(state, city.TileID, target, combatDefaultSightRadius) {
			return true
		}
	}
	return false
}

func combatTileVisibleFrom(state State, originID string, target Tile, radius int) bool {
	origin, ok := tileByID(state, originID)
	if !ok || state.TileDistance(origin, target) > radius {
		return false
	}
	return combatHasLOS(state, origin, target)
}

func combatHasLOS(state State, origin, target Tile) bool {
	// Trace the shortest image. Stop each axis separately; the old fixed-sign
	// loop could run past a target with unequal axis distances.
	dx, dy := state.TileDelta(origin, target)
	x, y := 0, 0
	for x != dx || y != dy {
		x += combatSign(dx - x)
		y += combatSign(dy - y)
		if x == dx && y == dy {
			return true
		}
		point, valid := state.coordinate(origin.X+x, origin.Y+y)
		tile, ok := tileAtXY(state, point[0], point[1])
		if !valid || !ok || EffectiveTerrain(state, tile.ID) == TerrainForest {
			return false
		}
	}
	return true
}

func tileAtXY(state State, x, y int) (Tile, bool) {
	for _, tile := range state.Tiles {
		if tile.X == x && tile.Y == y {
			return tile, true
		}
	}
	return Tile{}, false
}

func combatSign(value int) int {
	switch {
	case value < 0:
		return -1
	case value > 0:
		return 1
	default:
		return 0
	}
}

func adjacentTiles(state State, fromID, toID string) bool {
	from, a := tileByID(state, fromID)
	to, b := tileByID(state, toID)
	return a && b && state.adjacent(from, to)
}
func moveArmyToTile(state *State, armyID, tileID string) {
	native, err := nativePhysicalMutationEnabled(state)
	if err != nil {
		noteNativePhysicalMutation(state, err)
		return
	}
	if native {
		army, known := armyByID(state, armyID)
		if !known {
			noteNativePhysicalMutation(state, ErrNativePhysicalOrderUnknown)
			return
		}
		runtime, err := runtimeRulesForState(*state)
		destination, hasDestination := tileByID(*state, tileID)
		if err != nil || !hasDestination {
			if err == nil {
				err = ErrNativePhysicalOrderUnknown
			}
			noteNativePhysicalMutation(state, err)
			return
		}
		for _, id := range army.UnitIDs {
			unit, known := unitByID(*state, id)
			if !known {
				noteNativePhysicalMutation(state, ErrNativePhysicalOrderUnknown)
				return
			}
			before := *unit
			unit.TileID = tileID
			unit.Fortified = false
			if err := NativePhysicalUnitMutated(state, before); err != nil {
				noteNativePhysicalMutation(state, err)
				return
			}
			// Victory movement also reaches UnitData::SetPos. Reuse the
			// ordinary writer so feat awards and the score ledger agree.
			if before.TileID != tileID {
				recordCircumnavigationColumns(state, unit, []int{destination.X}, runtime)
			}
		}
		return
	}
	for i := range state.Units {
		if state.Units[i].ArmyID == armyID {
			state.Units[i].TileID = tileID
			state.Units[i].Fortified = false
		}
	}
}
