package engine

import (
	"encoding/json"
	"errors"
	"sort"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

var supportedVictoryEvaluators = []string{
	"bloodlust_conquest",
	"diplomatic_world_union",
	"score_2300",
	"science_gaia_controller",
}

type setResearchPayload struct {
	AdvanceID string `json:"advance_id"`
}

func applyLifecycleCommand(state *State, command Command, runtime *rules.RuntimeRules) (string, json.RawMessage, error) {
	switch command.Type {
	case CommandSetResearchObjectGoal:
		return setResearchObjectGoal(state, command.ActorPlayerID, command.Payload, runtime)
	case CommandSetResearchGoal:
		var payload struct {
			AdvanceID *string `json:"advance_id"`
		}
		if err := decodePayload(command.Payload, &payload); err != nil {
			return "", nil, err
		}
		if payload.AdvanceID == nil {
			return "", nil, errors.New("research goal requires advance_id; use an explicit empty string to clear")
		}
		return setResearchGoal(state, command.ActorPlayerID, setResearchPayload{AdvanceID: *payload.AdvanceID}, runtime)
	case CommandSetResearch:
		var payload setResearchPayload
		if err := json.Unmarshal(command.Payload, &payload); err != nil {
			return "", nil, errors.New("research payload is invalid")
		}
		return setResearch(state, command.ActorPlayerID, payload, runtime)
	case CommandEndGame:
		if _, ok := playerByID(state, command.ActorPlayerID); !ok {
			return "", nil, errors.New("owner is not a game player")
		}
		if err := endOwnerGame(state, command.ActorPlayerID); err != nil {
			return "", nil, err
		}
		return EventTerminal, terminalPayload(state), nil
	case CommandLeaveGame:
		player, ok := playerByID(state, command.ActorPlayerID)
		if !ok || player.Lifecycle != PlayerActive {
			return "", nil, errors.New("player is not active")
		}
		if player.TakeoverPending {
			return "", nil, errors.New("player departure is already scheduled")
		}
		player.TakeoverPending = true
		return EventPlayerDisconnected, lifecyclePayload(command.ActorPlayerID, player.Controller), nil
	case CommandTakeoverAI:
		if state.Phase.ResolutionLocked {
			return "", nil, errors.New("takeover is allowed only at a policy boundary")
		}
		player, ok := playerByID(state, command.ActorPlayerID)
		if !ok || !player.TakeoverPending {
			return "", nil, errors.New("player has no scheduled takeover")
		}
		player.Controller = ControllerAI
		player.TakeoverPending = false
		// The last deferred selection is a transient human callback result,
		// not robot policy or permission to execute an AI effect.
		if row := nativeDiplomaticParticipantFor(state, player.ID); row != nil && row.PolicyCandidates != nil {
			row.PolicyCandidates.LastDiplomaticDeferral = nil
		}
		return EventControllerChanged, lifecyclePayload(command.ActorPlayerID, ControllerAI), nil
	case CommandRoundComplete:
		next, err := RecalculateRound(*state)
		if err != nil {
			return "", nil, err
		}
		*state = next
		updateGaiaCountdown(state, runtime, state.Phase.Turn)
		if err := advanceRound(state, runtime); err != nil {
			return "", nil, err
		}
		if winner, reason := evaluateVictory(*state, runtime); winner != "" {
			endGame(state, winner, reason)
			return EventTerminal, terminalPayload(state), nil
		}
		advanceMovementOrders(state, runtime)
		return "round.completed", json.RawMessage(`{}`), nil
	default:
		return "", nil, errors.New("unsupported lifecycle command")
	}
}

func endGame(state *State, winner, reason string) {
	state.Victory = VictoryState{WinnerNationID: nationForPlayer(*state, winner), Reason: reason}
	setTerminal(state, winner, reason)
}

func setResearch(state *State, actorID string, payload setResearchPayload, runtime *rules.RuntimeRules) (string, json.RawMessage, error) {
	player, ok := playerByID(state, actorID)
	if !ok {
		return "", nil, errors.New("owner is not a game player")
	}
	nation := nationForID(state, player.NationID)
	if nation == nil {
		return "", nil, errors.New("actor nation does not exist")
	}
	if runtime == nil {
		return "", nil, errors.New("research rules are unavailable")
	}
	if _, ok := runtime.Advance(payload.AdvanceID); !ok {
		return "", nil, errors.New("research advance is unsupported")
	}
	if !canResearchAdvance(*nation, *runtime, payload.AdvanceID) {
		return "", nil, errors.New("research prerequisite is not met")
	}
	nation.ResearchTargetID = payload.AdvanceID
	if runtime.ResearchCommandsVersion != rules.OriginalResearchCommandsVersion {
		nation.ResearchProgress = 0
		nation.ResearchGoalID = "" // Legacy explicit manual research replaces goal routing.
	}
	payloadJSON, _ := json.Marshal(struct {
		AdvanceID string `json:"advance_id"`
	}{AdvanceID: payload.AdvanceID})
	return "research.selected", payloadJSON, nil
}

func advanceRound(state *State, runtime *rules.RuntimeRules) error {
	state.Phase.Turn++
	if len(state.Phase.ActivePlayerOrder) > 0 {
		state.Phase.ActivePlayerIndex = (state.Phase.ActivePlayerIndex + 1) % len(state.Phase.ActivePlayerOrder)
	}
	return advanceYearEffects(state, runtime)
}

// Shared by explicit lifecycle commands and the production policy scheduler.
// Neither path may omit setup-dependent economy, pollution, or barbarian risk.
func advanceYearEffects(state *State, runtime *rules.RuntimeRules) (err error) {
	if runtime != nil && runtime.NativeUnitHealthVersion == NativeUnitHealthVersion {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if nativeWorldEcologyEnabled(runtime) {
		return errors.New("native world economy requires source-phased player lifecycle")
	}
	defer func() {
		if err == nil {
			recordDiplomaticTurnStart(state)
		}
	}()
	if runtime != nil {
		advancePollution(state, runtime)
		if err := advanceBarbarians(state, runtime); err != nil {
			return err
		}
	}
	advanceTemporaryNationEffects(state)
	advanceDiplomaticRegard(state)
	advanceSpaceReentry(state)
	if !ownerProductionCadence(runtime) {
		resetUnitActionStates(state, runtime)
		if runtime == nil || runtime.Starter.Movement < 1 {
			return nil
		}
		if err := resetLegacyTurnUnits(state, runtime, ""); err != nil {
			return err
		}
	}
	if err := advanceTreasury(state, runtime); err != nil {
		return err
	}
	if err := advanceResearch(state, runtime); err != nil {
		return err
	}
	recordDifficultyStrengths(state, runtime)
	return nil
}

// An empty actor preserves all-player reset for legacy rules pins.
func resetLegacyTurnUnits(state *State, runtime *rules.RuntimeRules, actor string) error {
	if runtime == nil || runtime.Starter.Movement < 1 {
		return nil
	}
	crashedUnits := make([]string, 0)
	for index := range state.Units {
		if actor != "" && state.Units[index].OwnerID != actor {
			continue
		}
		if state.Units[index].InSpace {
			continue
		}
		state.Units[index].UsedActiveDefense = false
		if state.Units[index].TransportID == "" {
			if err := healUnitFromTerrainImprovements(state, &state.Units[index]); err != nil {
				return err
			}
		}
		if state.Units[index].TransportID == "" || runtime.Movement.RetailMovementVersion == 1 {
			state.Units[index].Movement = refreshedUnitMovement(*state, state.Units[index], runtime.Starter.Movement)
			state.Units[index].FirstMove = NewFirstMove(runtime)
		}
		if runtime.NativeNuclearAttack != nil && hasEffect(state.Units[index].Effects, EffectNoFuelThenCrash) {
			// ResetMovement restores ordinary new-turn MP after its source
			// CheckForRefuel call; this is not the mid-step zero-MP callback.
			canRefuel, refuelErr := nativeUnitCanRefuel(*state, state.Units[index], runtime)
			if refuelErr != nil {
				return refuelErr
			}
			if canRefuel {
				state.Units[index].Fuel = state.Units[index].MaxFuel
			}
			if state.Units[index].Fuel <= 0 {
				crashedUnits = append(crashedUnits, state.Units[index].ID)
			}
		} else {
			if state.Units[index].MaxFuel > 0 && unitCanRefuel(*state, state.Units[index]) {
				state.Units[index].Fuel = state.Units[index].MaxFuel
			}
			if state.Units[index].MaxFuel > 0 && state.Units[index].Fuel == 0 && hasEffect(state.Units[index].Effects, EffectNoFuelThenCrash) {
				crashedUnits = append(crashedUnits, state.Units[index].ID)
			}
		}

	}
	for _, unitID := range crashedUnits {
		removeUnitAndCargo(state, unitID)
	}
	return nil
}

func advanceSpaceReentry(state *State) {
	if state == nil {
		return
	}
	remove := map[string]bool{}
	for index := range state.Units {
		unit := &state.Units[index]
		if !unit.InSpace {
			continue
		}
		if unit.ReentryTurns > 0 {
			unit.ReentryTurns--
		}
		if unit.ReentryTurns > 0 {
			continue
		}
		city, ok := cityByTile(*state, unit.ReentryTileID)
		if !ok || city.OwnerID != unit.OwnerID {
			remove[unit.ID] = true
			continue
		}
		if unitsOnTileCount(*state, unit.ReentryTileID) >= maxArmySize {
			continue
		}
		beforePhysical := *unit
		unit.TileID = unit.ReentryTileID
		unit.InSpace = false
		unit.ReentryTileID = ""
		unit.ReentryTurns = 0
		noteNativePhysicalMutation(state, NativePhysicalUnitMutated(state, beforePhysical))
	}
	if len(remove) == 0 {
		return
	}
	native, err := nativePhysicalMutationEnabled(state)
	if err != nil {
		noteNativePhysicalMutation(state, err)
		return
	}
	if native {
		ids := []string{}
		for _, unit := range state.Units {
			if remove[unit.ID] {
				ids = append(ids, unit.ID)
			}
		}
		for _, id := range ids {
			removeUnitAndCargo(state, id)
		}
		return
	}
	units := state.Units[:0]
	for _, unit := range state.Units {
		if !remove[unit.ID] {
			units = append(units, unit)
		}
	}
	state.Units = units
}

func unitsOnTileCount(state State, tileID string) int {
	count := 0
	for _, unit := range state.Units {
		if unit.TileID == tileID {
			count++
		}
	}
	return count
}

func advanceDiplomaticRegard(state *State) {
	for index := range state.Diplomacy {
		advanceDirectionalRegard(&state.Diplomacy[index].RegardBonusAToB, &state.Diplomacy[index].RegardTurnsAToB)
		advanceDirectionalRegard(&state.Diplomacy[index].RegardBonusBToA, &state.Diplomacy[index].RegardTurnsBToA)
	}
}

func advanceDirectionalRegard(bonus *int, turns *int) {
	if *turns <= 0 {
		*bonus = 0
		*turns = 0
		return
	}
	*turns--
	if *turns == 0 {
		*bonus = 0
	}
}

func advanceTemporaryNationEffects(state *State) {
	for nationIndex := range state.Nations {
		effects := state.Nations[nationIndex].Effects[:0]
		for _, effect := range state.Nations[nationIndex].Effects {
			if effect.Turns > 0 {
				effect.Turns--
				if effect.Turns == 0 {
					continue
				}
			}
			effects = append(effects, effect)
		}
		state.Nations[nationIndex].Effects = effects
	}
}

func healUnitFromTerrainImprovements(state *State, unit *Unit) error {
	if unit == nil || unit.TileID == "" || unitCurrentHealth(*unit) <= 0 || unit.MaxHealth <= 0 || unitCurrentHealth(*unit) >= float64(unit.MaxHealth) {
		return nil
	}
	bestPercent := 0
	for _, overlay := range state.Overlays {
		if overlay.TileID != unit.TileID || overlay.Kind != "improvement" || overlay.Remaining > 0 || overlay.HealRatePercent <= bestPercent {
			continue
		}
		if overlay.OwnerID != "" && overlay.OwnerID != unit.OwnerID {
			continue
		}
		bestPercent = overlay.HealRatePercent
	}
	if bestPercent <= 0 {
		return nil
	}
	if unit.NativeHealth != nil {
		current, err := CurrentUnitHealth(*unit)
		if err != nil {
			return err
		}
		heal := float64(unit.MaxHealth) * float64(bestPercent) / 100
		return SetNativeUnitHealth(unit, min(float64(unit.MaxHealth), current+heal))
	}
	heal := unit.MaxHealth * bestPercent / 100
	if heal < 1 {
		heal = 1
	}
	if unit.ExactHealth != nil {
		return setLegacyExactHealth(unit, min(float64(unit.MaxHealth), unitCurrentHealth(*unit)+float64(heal)))
	}
	unit.Health += heal
	if unit.Health > unit.MaxHealth {
		unit.Health = unit.MaxHealth
	}
	return nil
}

func unitCanRefuel(state State, unit Unit) bool {
	if unit.TransportID != "" {
		return true
	}
	for _, city := range state.Cities {
		if city.TileID == unit.TileID && city.OwnerID == unit.OwnerID {
			return true
		}
	}
	for _, overlay := range state.Overlays {
		if overlay.TileID == unit.TileID && LegacyAirportCanRefuel(overlay, unit.OwnerID) {
			return true
		}
	}
	return false
}

// LegacyAirportCanRefuel is the shared legacy airport ownership/availability rule.
// Callers exposing observations must already have authorized the cell.
func LegacyAirportCanRefuel(overlay TileOverlay, actor string) bool {
	return overlay.Kind == "improvement" && overlay.Remaining <= 0 && overlay.Airport && (overlay.OwnerID == "" || overlay.OwnerID == actor)
}

func advancePollution(state *State, runtime *rules.RuntimeRules) {
	if runtime == nil || runtime.PollutionDisabled || len(runtime.PollutionTriggers) == 0 {
		return
	}
	pollutionByNation := playerPollutionTotals(*state)
	if state.Pollution == nil && len(pollutionByNation) == 0 {
		return
	}
	if state.Pollution == nil {
		state.Pollution = &PollutionState{}
	}
	trigger := runtimePollutionTrigger(*state, runtime.PollutionTriggers)
	retailState := rules.RetailPollutionState{Phase: state.Pollution.Phase, GWPhase: state.Pollution.GWPhase, History: append([]int64(nil), state.Pollution.History...), Trend: state.Pollution.Trend}
	retailTrigger := rules.RetailPollutionTriggerList{ID: trigger.ID, TriggerLevels: append([]int64(nil), trigger.TriggerLevels...), DisasterTypes: append([]string(nil), trigger.DisasterTypes...)}
	next, event := rules.RetailPollutionBeginTurn(retailState, retailTrigger, pollutionByNation, false)
	next = rules.RetailPollutionEndRound(next, pollutionByNation)
	state.Pollution.Phase = next.Phase
	state.Pollution.GWPhase = next.GWPhase
	state.Pollution.History = append([]int64(nil), next.History...)
	state.Pollution.Trend = next.Trend
	state.Pollution.LastPollutionLevel = event.PollutionLevel
	if event.Triggered {
		state.Pollution.LastDisaster = event.DisasterType
		state.Pollution.LastTriggerLevel = event.TriggerLevel
		applyPollutionDisaster(state, runtime, event.DisasterType)
		if event.DisasterType == "POLLUTION_FLOOD_DISASTER" {
			state.Pollution.GWPhase++
		}
	}
}

func applyPollutionDisaster(state *State, runtime *rules.RuntimeRules, disasterType string) {
	switch disasterType {
	case "POLLUTION_FLOOD_DISASTER":
		floodPollutionTile(state, runtime)
	case "POLLUTION_OZONE_DISASTER":
		ozonePollutionTile(state, runtime)
	}
}

func floodPollutionTile(state *State, runtime *rules.RuntimeRules) {
	index, ok := highestPollutedLandTile(*state, runtime)
	if !ok {
		return
	}
	tileID := state.Tiles[index].ID
	state.Tiles[index].Terrain = shallowWaterTerrain(runtime)
	state.Tiles[index].OwnerID = ""
	state.Tiles[index].Pollution = 0
	removeFloodedOccupants(state, tileID)
	removeOverlaysOnTile(state, tileID)
}

func ozonePollutionTile(state *State, runtime *rules.RuntimeRules) {
	index, ok := highestPollutedCanDieTile(*state, runtime)
	if !ok {
		return
	}
	tileID := state.Tiles[index].ID
	state.Tiles[index].Terrain = deadTerrain(runtime)
	state.Tiles[index].Pollution = 0
	removeOverlaysOnTile(state, tileID)
}

func highestPollutedLandTile(state State, runtime *rules.RuntimeRules) (int, bool) {
	return highestPollutedTileMatching(state, runtime, func(tile Tile) bool { return !waterTerrain(runtime, tile.Terrain) })
}

func highestPollutedCanDieTile(state State, runtime *rules.RuntimeRules) (int, bool) {
	return highestPollutedTileMatching(state, runtime, func(tile Tile) bool { return canDieTerrain(runtime, tile.Terrain) })
}

func highestPollutedTileMatching(state State, runtime *rules.RuntimeRules, eligible func(Tile) bool) (int, bool) {
	bestIndex := -1
	bestPollution := 0
	for index, tile := range state.Tiles {
		if tile.ID == "" || !eligible(tile) {
			continue
		}
		if bestIndex == -1 || tile.Pollution > bestPollution || tile.Pollution == bestPollution && tile.ID < state.Tiles[bestIndex].ID {
			bestIndex = index
			bestPollution = tile.Pollution
		}
	}
	return bestIndex, bestIndex >= 0
}

func canDieTerrain(runtime *rules.RuntimeRules, terrainID string) bool {
	if runtime != nil {
		if terrain, ok := runtime.Movement.Terrain(terrainID); ok {
			return terrain.CanDie
		}
	}
	return !waterTerrain(runtime, terrainID)
}

func waterTerrain(runtime *rules.RuntimeRules, terrainID string) bool {
	if runtime != nil {
		if terrain, ok := runtime.Movement.Terrain(terrainID); ok {
			return terrain.Allows(DomainSea) && !terrain.Allows(DomainLand)
		}
	}
	if terrainID == TerrainOcean || strings.HasPrefix(terrainID, "TERRAIN_WATER_") {
		return true
	}
	return false
}

func shallowWaterTerrain(runtime *rules.RuntimeRules) string {
	if runtime != nil {
		for _, id := range []string{"TERRAIN_WATER_SHALLOW", TerrainOcean} {
			if _, ok := runtime.Movement.Terrain(id); ok {
				return id
			}
		}
	}
	return TerrainOcean
}

func deadTerrain(runtime *rules.RuntimeRules) string {
	if runtime != nil {
		if _, ok := runtime.Movement.Terrain("TERRAIN_DEAD"); ok {
			return "TERRAIN_DEAD"
		}
	}
	return "TERRAIN_DEAD"
}

func removeFloodedOccupants(state *State, tileID string) {
	native, err := nativePhysicalMutationEnabled(state)
	if err != nil {
		noteNativePhysicalMutation(state, err)
		return
	}
	cities := state.Cities[:0]
	for _, city := range state.Cities {
		if city.TileID != tileID {
			cities = append(cities, city)
		} else {
			removeNativeOwnedCity(state, city.OwnerID, city.ID, "")
			recordAICityObservation(state, AICityLost, city, city.Population)
		}
	}
	state.Cities = cities
	if native {
		ids, err := SourceCellUnitRoster(*state, tileID)
		if err != nil {
			noteNativePhysicalMutation(state, err)
			return
		}
		for i := len(ids) - 1; i >= 0; i-- {
			unit, exists := unitByID(*state, ids[i])
			if exists && unit.Domain != DomainSea && unit.Domain != DomainAmphibious && unit.Domain != DomainAir {
				removeUnitAndCargo(state, unit.ID)
			}
		}
		pruneArmiesToExistingUnits(state)
		return
	}

	units := state.Units[:0]
	for _, unit := range state.Units {
		if unit.TileID != tileID || unit.Domain == DomainSea || unit.Domain == DomainAmphibious || unit.Domain == DomainAir {
			units = append(units, unit)
		}
	}
	state.Units = units
	pruneArmiesToExistingUnits(state)
}

func pruneArmiesToExistingUnits(state *State) {
	exists := make(map[string]bool, len(state.Units))
	for _, unit := range state.Units {
		exists[unit.ID] = true
	}
	armies := state.Armies[:0]
	for _, army := range state.Armies {
		members := army.UnitIDs[:0]
		for _, unitID := range army.UnitIDs {
			if exists[unitID] {
				members = append(members, unitID)
			}
		}
		if len(members) == 0 {
			noteNativePhysicalMutation(state, nativeArmyRemoving(state, army.ID))
			continue
		}
		army.UnitIDs = members
		armies = append(armies, army)
	}
	state.Armies = armies
}

func removeOverlaysOnTile(state *State, tileID string) {
	err := removePhysicalOverlays(state, func(overlay TileOverlay) bool { return overlay.TileID == tileID })
	noteNativePhysicalMutation(state, err)
}

func runtimePollutionTrigger(state State, triggers []rules.RuntimePollutionTriggerDefinition) rules.RuntimePollutionTriggerDefinition {
	if len(triggers) == 0 {
		return rules.RuntimePollutionTriggerDefinition{}
	}
	for _, id := range pollutionTriggerIDsForTileCount(len(state.Tiles)) {
		for _, trigger := range triggers {
			if trigger.ID == id {
				return trigger
			}
		}
	}
	return triggers[0]
}

func pollutionTriggerIDsForTileCount(tileCount int) []string {
	switch {
	case tileCount <= 1152:
		return []string{"POLLUTION_TRIGGER_LIST_SMALL_MAP"}
	case tileCount <= 4608:
		return []string{"POLLUTION_TRIGGER_LIST_MEDIUM_MAP", "POLLUTION_TRIGGER_LIST_SMALL_MAP"}
	case tileCount <= 8192:
		return []string{"POLLUTION_TRIGGER_LIST_LARGE_MAP", "POLLUTION_TRIGGER_LIST_MEDIUM_MAP", "POLLUTION_TRIGGER_LIST_SMALL_MAP"}
	default:
		return []string{"POLLUTION_TRIGGER_LIST_GIGANTIC_MAP", "POLLUTION_TRIGGER_LIST_HUGE_MAP", "POLLUTION_TRIGGER_LIST_LARGE_MAP", "POLLUTION_TRIGGER_LIST_MEDIUM_MAP", "POLLUTION_TRIGGER_LIST_SMALL_MAP"}
	}
}

func playerPollutionTotals(state State) []int64 {
	var total int64
	for _, tile := range state.Tiles {
		total += int64(tile.Pollution)
	}
	if total == 0 {
		return nil
	}
	return []int64{total}
}

func refreshedUnitMovement(state State, unit Unit, fallback int) int {
	movement := fallback
	if unit.MaxMovement == 0 && hasEffect(unit.Effects, EffectHasPopAndCanBuild) {
		return 0
	}
	if unit.MaxMovement > 0 {
		movement = unit.MaxMovement
	}
	movement = LegacyMovementAfterDamage(unit, movement)
	if unit.Domain == DomainSea || unit.Domain == DomainAmphibious {
		movement += boatMovementBonus(state, unit.OwnerID)
	}
	return max(0, movement)
}

// LegacyMovementAfterDamage uses only the unit's own known current health and
// effects. It does not predict healing, new effects, or boat movement bonuses.
func LegacyMovementAfterDamage(unit Unit, movement int) int {
	current := unitCurrentHealth(unit)
	if !hasEffect(unit.Effects, EffectLossMoveToDmgNone) && current > 0 && unit.MaxHealth > 0 && current < float64(unit.MaxHealth) {
		if unit.NativeHealth != nil || unit.ExactHealth != nil {
			movement = int(float64(movement) * current / float64(unit.MaxHealth))
		} else {
			movement = movement * unit.Health / unit.MaxHealth
		}
		if hasEffect(unit.Effects, EffectLossMoveToDmgTwo) && movement < 2 {
			movement = 2
		}
	}
	return movement
}

func boatMovementBonus(state State, ownerID string) int {
	bonus := ownerEffectSum(state, ownerID, EffectIncreaseBoatMovement)
	for _, wonder := range state.Wonders {
		if !wonderAppliesToPlayer(state, wonder, ownerID) {
			continue
		}
		for _, effect := range wonder.Effects {
			if effect.Kind == EffectIncreaseBoatMovement {
				bonus += effect.Value
			}
		}
	}
	return bonus
}

func advanceResearch(state *State, runtime *rules.RuntimeRules) error {
	if runtime == nil || len(runtime.Advances) == 0 {
		return nil
	}
	for index := range state.Nations {
		nation := &state.Nations[index]
		if nation.ResearchTargetID == "" {
			continue
		}
		rate := effectiveResearchRate(*state, *nation)
		nation.ResearchProgress += rate
		for nation.ResearchTargetID != "" {
			advance, ok := runtime.Advance(nation.ResearchTargetID)
			if !ok || !canResearchAdvance(*nation, *runtime, advance.ID) {
				nation.ResearchTargetID = ""
				nation.ResearchProgress = 0
				break
			}
			cost := researchCost(*state, *nation, advance, runtime)
			if nation.ResearchProgress < cost {
				break
			}
			nation.ResearchProgress -= cost
			if err := grantNativeResearchAdvance(state, nation, runtime, advance.ID); err != nil {
				return err
			}
			if nation.ResearchTargetID == "" {
				nation.ResearchProgress = 0
			}
		}
	}
	return nil
}

func applyAdvanceTriggerFeat(state *State, nation *Nation, advance rules.RuntimeAdvanceDefinition, runtime *rules.RuntimeRules) {
	if nation == nil || runtime == nil || advance.TriggerFeatID == "" {
		return
	}
	feat, ok := runtime.Feat(advance.TriggerFeatID)
	if !ok {
		return
	}
	applyRuntimeFeat(state, nation, feat)
}

func applyRuntimeFeat(state *State, nation *Nation, feat rules.RuntimeFeatDefinition) bool {
	if nation == nil || feat.ID == "" {
		return false
	}
	if feat.Duration < 1 || len(feat.Effects) == 0 {
		if state != nil && !containsString(state.AchievedFeatIDs, feat.ID) {
			// Retail can award a feat even when its effects are unsupported here.
			nation.NativeScoreHistory = nil
		}
		return false
	}
	if state != nil {
		if containsString(state.AchievedFeatIDs, feat.ID) {
			return false
		}
		state.AchievedFeatIDs = append(state.AchievedFeatIDs, feat.ID)
		sort.Strings(state.AchievedFeatIDs)
		recordNativeScoreFeat(nation)
	}
	for _, effect := range feat.Effects {
		if effect.Kind == "" {
			continue
		}
		effectID := "feat:" + feat.ID + ":" + effect.Kind
		refreshed := false
		for index := range nation.Effects {
			if nation.Effects[index].ID == effectID {
				nation.Effects[index].Kind = effect.Kind
				nation.Effects[index].Value = effect.Value
				nation.Effects[index].Turns = feat.Duration
				refreshed = true
				break
			}
		}
		if !refreshed {
			nation.Effects = append(nation.Effects, Effect{ID: effectID, Kind: effect.Kind, Value: effect.Value, Turns: feat.Duration})
		}
	}
	normalizeEffects(nation.Effects)
	return true
}

func advanceTreasury(state *State, runtimes ...*rules.RuntimeRules) error {
	var runtime *rules.RuntimeRules
	if len(runtimes) > 0 {
		runtime = runtimes[0]
	}
	if runtime != nil && runtime.NativeEconomy != nil {
		return advanceNativeTreasury(state, runtime)
	}
	for index := range state.Nations {
		nation := &state.Nations[index]
		sciencePercent := nationSciencePercent(*nation, maxSciencePercentForNation(*nation))
		income, grossIncome, maintenance, otherIncome := 0, 0, 0, 0
		for _, city := range state.Cities {
			if nationForPlayer(*state, city.OwnerID) != nation.ID {
				continue
			}
			if city.Yields.HasGoldFlow {
				gross, net, costs := retailCityGoldFlow(state, city, runtime, sciencePercent)
				grossIncome += gross
				income += net
				maintenance += costs
				continue
			}
			cityGold := city.Yields.Gold
			if cityGold > 0 {
				grossIncome += cityGold - cityGold*sciencePercent/100
				cityGold -= payConversionGold(state, city, runtime)
				if cityGold < 0 {
					cityGold = 0
				}
				income += cityGold - cityGold*sciencePercent/100
			}
			maintenance += cityBuildingMaintenanceDeficit(*state, city)
		}
		for _, player := range state.Players {
			if player.NationID == nation.ID {
				otherIncome += wonderGoldForPlayerWithRules(*state, player.ID, runtime)
				otherIncome += piracyGoldForPlayer(*state, player.ID, runtime)
			}
		}
		income = adjustedDifficultyIncome(*state, *nation, runtime, grossIncome, income)
		if runtime != nil && runtime.DifficultyEffects() != nil {
			strength := income
			nation.GoldIncomeStrength = &strength
		}
		income += otherIncome
		income -= maintenance + unitUpkeepForNation(*state, nation.ID)
		nation.Gold += income
		if nation.Gold < 0 {
			sellHighestUpkeepBuildingsForShortfall(state, nation.ID, -nation.Gold)
			nation.Gold = 0
		}
	}
	return nil
}

func wonderGoldForPlayer(state State, playerID string) int {
	return wonderGoldForPlayerWithRules(state, playerID, nil)
}

func wonderGoldForPlayerWithRules(state State, playerID string, runtime *rules.RuntimeRules) int {
	ownedRoutesOnly := runtime != nil && runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion
	gold := ownerWonderEffectSum(state, playerID, EffectBonusGold)
	waterGold := ownerWonderEffectSum(state, playerID, EffectGoldPerWaterTradeRoute)
	internationalGold := ownerWonderEffectSum(state, playerID, EffectGoldPerInternationalTradeRoute)
	if waterGold > 0 || internationalGold > 0 {
		for _, route := range state.TradeRoutes {
			// CTP-SUPPORT-001: CalcWonderGold's disabled owner guard lets
			// unrelated civilizations fund this player's trade-route wonder.
			if ownedRoutesOnly {
				source, known := cityByID(state, route.SourceCityID)
				if !known || source.OwnerID != playerID {
					continue
				}
			}
			if route.CrossesWater {
				gold += waterGold
			}
			if internationalGold <= 0 {
				continue
			}
			source, sourceOK := cityByID(state, route.SourceCityID)
			destination, destinationOK := cityByID(state, route.DestinationCityID)
			if sourceOK && destinationOK && source.OwnerID != destination.OwnerID {
				gold += internationalGold
			}
		}
	}
	tvGold := ownerWonderEffectSum(state, playerID, EffectGoldPerTelevision)
	if tvGold > 0 {
		for _, city := range state.Cities {
			// Native broadcasts earn from domestic receivers, not a hidden world census.
			if (city.OwnerID == playerID) != ownedRoutesOnly || city.Population <= 0 || !cityHasTelevision(state, city) {
				continue
			}
			gold += tvGold * city.Population
		}
	}
	return gold
}

func cityHasTelevision(state State, city City) bool {
	return hasEffect(cityLocalEffects(state, city), EffectTelevision)
}

func piracyGoldForPlayer(state State, playerID string, runtime *rules.RuntimeRules) int {
	percent := 100
	if runtime != nil && runtime.Constants.PiracyWastePercent > 0 {
		percent = runtime.Constants.PiracyWastePercent
	}
	total := 0
	for _, route := range state.TradeRoutes {
		if route.PiratingArmyID == "" {
			continue
		}
		army, ok := armyByID(&state, route.PiratingArmyID)
		if !ok || army.OwnerID != playerID || !armyTouchesTradeRoute(state, *army, route) {
			continue
		}
		value := route.Gold
		if value <= 0 {
			value = tradeRouteGold(route.GoodID)
		}
		total += value * percent / 100
	}
	return total
}

func armyTouchesTradeRoute(state State, army Army, route TradeRoute) bool {
	for _, unitID := range army.UnitIDs {
		unit, ok := unitByID(state, unitID)
		if ok && unit.TileID != "" && tradeRouteTouchesTile(state, route, unit.TileID) {
			return true
		}
	}
	return false
}

func payConversionGold(state *State, city City, runtime *rules.RuntimeRules) int {
	if state == nil || city.ConvertedToPlayerID == "" || city.ConvertedToPlayerID == city.OwnerID || city.Yields.Gold <= 0 {
		return 0
	}
	convertedNationID := nationForPlayer(*state, city.ConvertedToPlayerID)
	if convertedNationID == "" {
		return 0
	}
	percent := conversionGoldPercent(*state, city, runtime)
	if percent <= 0 {
		return 0
	}
	amount := city.Yields.Gold * percent / 100
	if amount < 1 {
		amount = 1
	}
	if amount > city.Yields.Gold {
		amount = city.Yields.Gold
	}
	if nation := nationForID(state, convertedNationID); nation != nil {
		nation.Gold += amount
		return amount
	}
	return 0
}

func conversionGoldPercent(state State, city City, runtime *rules.RuntimeRules) int {
	clericPercent := 20
	if runtime != nil && runtime.Constants.ClericConversionPercent > 0 {
		clericPercent = runtime.Constants.ClericConversionPercent
	}
	if city.ConvertedBy != "televangelist" {
		return clericPercent
	}
	if !hasEffect(cityEffects(state, city), EffectDoubleTelevangelists) {
		return clericPercent
	}
	if runtime != nil && runtime.Constants.TelevangelistConversionPercent > 0 {
		return runtime.Constants.TelevangelistConversionPercent
	}
	return 40
}

type buildingUpkeepCandidate struct {
	cityID     string
	buildingID string
	upkeep     int
}

func sellHighestUpkeepBuildingsForShortfall(state *State, nationID string, shortfall int) {
	if state == nil || shortfall <= 0 {
		return
	}
	candidates := make([]buildingUpkeepCandidate, 0)
	for _, city := range state.Cities {
		if nationForPlayer(*state, city.OwnerID) != nationID {
			continue
		}
		for _, building := range city.Buildings {
			if building.Upkeep <= 0 || isObsolete(city.Obsolete, building.ObsoletedBy) {
				continue
			}
			candidates = append(candidates, buildingUpkeepCandidate{cityID: city.ID, buildingID: building.ID, upkeep: building.Upkeep})
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].upkeep == candidates[j].upkeep {
			if candidates[i].cityID == candidates[j].cityID {
				return candidates[i].buildingID < candidates[j].buildingID
			}
			return candidates[i].cityID < candidates[j].cityID
		}
		return candidates[i].upkeep > candidates[j].upkeep
	})
	for _, candidate := range candidates {
		if shortfall <= 0 {
			return
		}
		city, ok := cityByID(*state, candidate.cityID)
		if !ok {
			continue
		}
		removed, err := removeBuildingByIDInState(state, city, candidate.buildingID)
		if err != nil {
			state.NativePhysicalOrderError = err
			return
		}
		if removed {
			shortfall -= candidate.upkeep
		}
	}
}

func removeBuildingByID(city *City, buildingID string) bool {
	for index := range city.Buildings {
		if city.Buildings[index].ID != buildingID {
			continue
		}
		city.Buildings = append(city.Buildings[:index], city.Buildings[index+1:]...)
		return true
	}
	return false
}

func maxSciencePercentForNation(nation Nation) int {
	maxSciencePercent := -1
	for _, effect := range nation.Effects {
		if effect.Kind == EffectMaxSciencePercent {
			maxSciencePercent = effect.Value
		}
	}
	return maxSciencePercent
}

// effectiveResearchRate is shared by execution and display. The supported
// legacy/synthetic pipeline grants a minimum point; native retail pins follow
// Player::BeginTurnScience and may stall at zero without inventing free science.
func effectiveResearchRate(state State, nation Nation) int {
	rate := researchRate(state, nation)
	if stateDifficulty(state) != nil {
		return max(0, rate)
	}
	if rate < 1 {
		return 1
	}
	return rate
}

func researchRate(state State, nation Nation) int {
	if runtime, err := readOnlyRuntimeForState(state); err == nil && runtime != nil && runtime.NativeEconomy != nil {
		return nativeResearchRate(state, nation)
	}
	native := stateDifficulty(state) != nil
	rate := 1
	if native {
		rate = 0
	}
	nationResearchFlat := 0
	nationResearchPercent := 0
	maxSciencePercent := maxSciencePercentForNation(nation)
	for _, effect := range nation.Effects {
		switch effect.Kind {
		case EffectResearch:
			nationResearchFlat += effect.Value
		case EffectResearchPercent:
			nationResearchPercent += effect.Value
		}
	}
	sciencePercent := nationSciencePercent(nation, maxSciencePercent)
	cityResearch := 0
	for _, city := range state.Cities {
		if nationForPlayer(state, city.OwnerID) != nation.ID {
			continue
		}
		if native && city.Rioting {
			continue
		}
		cityGoldResearch := city.Yields.Gold * sciencePercent / 100
		if native && city.Yields.HasGoldFlow {
			cityGoldResearch = (city.Yields.GrossGoldBeforeCosts*sciencePercent + 99) / 100
		}
		cityRate := cityGoldResearch + city.Yields.Science + ownerWonderEffectSum(state, city.OwnerID, EffectIncreaseScientists)
		cityResearchFlat := 0
		cityResearchPercent := 0
		for _, effect := range cityResearchEffects(state, city) {
			switch effect.Kind {
			case EffectResearch:
				cityResearchFlat += effect.Value
			case EffectResearchPercent:
				cityResearchPercent += effect.Value
			}
		}
		cityRate += signedYieldPercentDelta(cityRate, cityResearchPercent)
		cityRate += cityResearchFlat
		if native {
			if city.Yields.HasGoldFlow {
				cityRate -= (cityRate*city.Yields.GoldCrimePercent + 99) / 100
			}
			cityRate += signedYieldPercentDelta(cityRate, nationResearchPercent)
		}
		if cityRate > 0 {
			cityResearch += cityRate
		}
	}
	rate += cityResearch + nationResearchFlat
	if !native {
		rate += signedYieldPercentDelta(cityResearch, nationResearchPercent)
	}
	if rate < 0 {
		return 0
	}
	return rate
}

func nationSciencePercent(nation Nation, maxSciencePercent int) int {
	percent := 100
	if nation.SciencePercent != nil {
		percent = *nation.SciencePercent
	}
	if percent > 100 {
		percent = 100
	}
	if maxSciencePercent >= 0 && percent > maxSciencePercent {
		percent = maxSciencePercent
	}
	if percent < 0 {
		return 0
	}
	return percent
}

func unitUpkeepForNation(state State, nationID string) int {
	upkeep := 0
	for _, unit := range state.Units {
		if nationForPlayer(state, unit.OwnerID) == nationID {
			upkeep += unit.Upkeep
		}
	}
	return upkeep
}

func cityResearchEffects(state State, city City) []Effect {
	return cityLocalEffects(state, city)
}

func GrantStartingAgeAdvances(state *State, runtime *rules.RuntimeRules, startAgeID string) error {
	if state == nil || runtime == nil || len(runtime.Ages) == 0 {
		return nil
	}
	if nativeAdvanceKnowledgeSelected(runtime) {
		return errors.New("source starting advances require genuine participant construction")
	}
	if startAgeID == "" {
		startAgeID = runtime.StartAgeID
	}
	if startAgeID == "" {
		if first, ok := runtime.FirstAge(); ok {
			startAgeID = first.ID
		}
	}
	startAge, ok := runtime.Age(startAgeID)
	if !ok {
		return nil
	}
	for index := range state.Nations {
		nation := &state.Nations[index]
		nation.CurrentAgeID = startAge.ID
		for _, advance := range runtime.Advances {
			age, ok := runtime.Age(advance.AgeID)
			if ok && age.Index < startAge.Index && !containsString(nation.Advances, advance.ID) {
				nation.Advances = append(nation.Advances, advance.ID)
			}
		}
		sort.Strings(nation.Advances)
		clearCompletedResearchGoal(nation)
		if nation.ResearchTargetID == "" {
			nation.ResearchTargetID = nextResearchAdvance(*nation, *runtime)
		}
	}
	return nil
}

func nextResearchAdvance(nation Nation, runtime rules.RuntimeRules) string {
	if nation.ResearchOffers != nil && runtime.ResearchOffers != nil {
		if nation.ResearchGoalID != "" {
			if next, err := researchGoalNext(nation, runtime, nation.ResearchGoalID); err == nil && nativeResearchOffered(nation, runtime, next) {
				return next
			}
			// AI-054: source leaves the completed/owned research index active
			// when goal recursion finds no offered route. Keep the pending goal,
			// but stop rather than re-research owned content or invent a fallback.
			return ""
		}
		order, err := rules.OriginalResearchAdvanceOrder(runtime)
		if err != nil {
			return ""
		}
		for i, advance := range order {
			if i < len(nation.ResearchOffers.Offered) && nation.ResearchOffers.Offered[i] {
				return advance.ID
			}
		}
		return ""
	}
	if nation.ResearchGoalID != "" {
		if next, err := researchGoalNext(nation, runtime, nation.ResearchGoalID); err == nil && next != "" {
			return next
		}
	}
	for _, advance := range runtime.Advances {
		if canResearchAdvance(nation, runtime, advance.ID) {
			return advance.ID
		}
	}
	return ""
}

func CanResearchAdvance(nation Nation, runtime rules.RuntimeRules, advanceID string) bool {
	return canResearchAdvance(nation, runtime, advanceID)
}

func canResearchAdvance(nation Nation, runtime rules.RuntimeRules, advanceID string) bool {
	if runtime.ResearchCommandsVersion == rules.OriginalResearchCommandsVersion {
		return nation.ResearchOffers != nil && !containsString(nation.Advances, advanceID) && nativeResearchOffered(nation, runtime, advanceID)
	}
	advance, ok := runtime.Advance(advanceID)
	if !ok || containsString(nation.Advances, advanceID) || ((runtime.ResearchOffers == nil || runtime.NetworkGame) && advanceBeyondEndAge(advance, runtime)) {
		return false
	}
	for _, prerequisite := range advance.Prerequisites {
		if !containsString(nation.Advances, prerequisite) {
			return false
		}
	}
	return true
}

func advanceBeyondEndAge(advance rules.RuntimeAdvanceDefinition, runtime rules.RuntimeRules) bool {
	if advance.AgeID == "" || runtime.EndAgeID == "" || len(runtime.Ages) == 0 {
		return false
	}
	advanceAge, ok := runtime.Age(advance.AgeID)
	if !ok {
		return false
	}
	endAge, ok := runtime.Age(runtime.EndAgeID)
	return ok && advanceAge.Index > endAge.Index
}

func maybeEnterAdvanceAge(nation *Nation, advance rules.RuntimeAdvanceDefinition, runtime rules.RuntimeRules) {
	if nation == nil || advance.AgeID == "" || len(runtime.Ages) == 0 {
		return
	}
	advanceAge, ok := runtime.Age(advance.AgeID)
	if !ok {
		return
	}
	currentAge := currentNationAge(*nation, runtime)
	if currentAge.ID != "" && advanceAge.Index <= currentAge.Index {
		return
	}
	count := 0
	for _, knownAdvanceID := range nation.Advances {
		knownAdvance, ok := runtime.Advance(knownAdvanceID)
		if !ok || knownAdvance.AgeID != advanceAge.ID {
			continue
		}
		count++
	}
	if count >= advanceAge.NeedAdvances {
		nation.CurrentAgeID = advanceAge.ID
	}
}

func currentNationAge(nation Nation, runtime rules.RuntimeRules) rules.RuntimeAgeDefinition {
	if nation.CurrentAgeID != "" {
		if age, ok := runtime.Age(nation.CurrentAgeID); ok {
			return age
		}
	}
	if runtime.StartAgeID != "" {
		if age, ok := runtime.Age(runtime.StartAgeID); ok {
			return age
		}
	}
	age, _ := runtime.FirstAge()
	return age
}

func endOwnerGame(state *State, owner string) error {
	setTerminal(state, owner, "owner_ended")
	if state.NativeSourceTurn != nil && state.NativeSourceTurn.Events != nil {
		return cancelNativeTerminalFrontier(state)
	}
	return nil
}

func setTerminal(state *State, winner, reason string) {
	if state.NativeMapIntelligence != nil {
		for n := range state.NativeMapIntelligence.Recipients {
			invalidateNativeMapRecipient(state, state.NativeMapIntelligence.Recipients[n].PlayerID)
		}
	}
	cancelNativeNuclearAttempts(state, func(NativeDiplomaticNuclearAttempt) bool { return true })
	if d := state.Policy.Deadline; d != nil && d.PlanningTurn != 0 {
		state.Policy.Deadline = nil
	}
	state.Terminal = TerminalState{Ended: true, Reason: reason, WinningPlayerID: winner}
	state.Phase.ResolutionLocked = true
	state.Deadlines = nil
	state.Phase.DeadlineID = ""
	state.Policy.Deadline = nil
	state.Policy.Queue = nil
	state.Policy.EarlyEnds = nil
	if h := state.NativeSourceTurn; h != nil && h.Scheduler != nil {
		// Preserve immutable birth archives and allocation history, not tasks.
		for i := range h.Scheduler.Slots {
			clearRetiredSourceSlot(&h.Scheduler.Slots[i])
		}
	}
}

func clearRetiredSourceSlot(slot *NativeSourceSchedulerSlot) {
	slot.Goals, slot.NewGoals, slot.Work = []NativeSourceGoal{}, []NativeSourceGoal{}, nil
}

func evaluateVictory(state State, runtime *rules.RuntimeRules) (string, string) {
	evaluators := supportedVictoryEvaluators
	if runtime != nil {
		evaluators = runtime.VictoryEvaluatorIDs()
	}
	for _, evaluator := range evaluators {
		var winner string
		switch evaluator {
		case sourceConquestVictory:
			if runtime == nil || runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion {
				winner = conquestWinner(state, runtime)
			}
		case "diplomatic_world_union":
			// Native World Union belongs to its actual source callback and
			// captured alliance/object/countdown mechanics, for BOTH controllers.
			// An unavailable source producer is not permission to win through
			// the legacy instant-embassy heuristic. Old pins retain that path.
			if runtime == nil || runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion {
				winner = unionWinner(state)
			}
		case sourceCalendarVictory:
			if runtime == nil || runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion {
				winner = scoreWinner(state, runtime)
			}
		case nativeGaiaVictory:
			// Selected source games resolve Gaia only at the real PlayerEnd.
			if runtime == nil || runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion {
				winner = gaiaWinner(state, runtime)
			}
		}
		if winner != "" {
			return winner, evaluator
		}
	}
	return "", ""
}

func conquestWinner(state State, runtime *rules.RuntimeRules) string {
	if runtime == nil {
		return soleActiveNationPlayer(state)
	}
	nations := survivingNationIDs(state)
	if len(nations) != 1 {
		return ""
	}
	return playerForNation(state, nations[0])
}

func unionWinner(state State) string {
	activeNations := activeNationIDs(state)
	if len(activeNations) < 2 {
		return ""
	}
	activePlayers := activePlayerIDs(state)
	for _, nationID := range activeNations {
		nation := nationForID(&state, nationID)
		if nation == nil || !containsAll(nation.Embassies, activeNations, nationID) {
			if !hasUnionTreaties(state, activePlayers) {
				return ""
			}
			break
		}
	}
	return playerForNation(state, activeNations[0])
}

func hasUnionTreaties(state State, players []string) bool {
	if len(players) < 2 {
		return false
	}
	for i := 0; i < len(players); i++ {
		for j := i + 1; j < len(players); j++ {
			relation := relationForPlayers(state, players[i], players[j])
			if relation == nil || relation.Treaty != "union" {
				return false
			}
		}
	}
	return true
}

func activePlayerIDs(state State) []string {
	ids := make([]string, 0, len(state.Players))
	for _, player := range state.Players {
		if player.Lifecycle == PlayerActive && !isBarbarianPlayer(state, player.ID) {
			ids = append(ids, player.ID)
		}
	}
	sort.Strings(ids)
	return ids
}

func scoreWinner(state State, runtime *rules.RuntimeRules) string {
	finalTurn := 2300
	if runtime != nil {
		finalTurn = runtime.Calendar.FinalTurn
	}
	if state.Phase.Turn < finalTurn {
		return ""
	}
	scores := make(map[string]int)
	for _, city := range state.Cities {
		if player, ok := playerByIDValue(state, city.OwnerID); ok && player.Lifecycle == PlayerActive && !isBarbarianPlayer(state, player.ID) {
			scores[city.OwnerID] += cityScore(city)
		}
	}
	winner, best, tied := "", 0, false
	for _, playerID := range sortedKeys(scores) {
		score := scores[playerID]
		if winner == "" || score > best {
			winner, best, tied = playerID, score, false
		} else if score == best {
			tied = true
		}
	}
	if winner == "" || best <= 0 || tied {
		return ""
	}
	return winner
}

func gaiaWinner(state State, runtime *rules.RuntimeRules) string {
	if runtime == nil {
		for _, nation := range state.Nations {
			for _, effect := range nation.Effects {
				if effect.Kind == EffectVictory && effect.Value > 0 {
					return playerForNation(state, nation.ID)
				}
			}
		}
		return ""
	}
	gaia, ok := gaiaPrerequisites(runtime)
	if !ok {
		return ""
	}
	for _, nation := range state.Nations {
		if !isBarbarianPlayer(state, playerForNation(state, nation.ID)) && nation.GaiaCompletionTurn > 0 && state.Phase.Turn >= nation.GaiaCompletionTurn && nationHasGaiaRuntimePrerequisites(state, nation.ID, gaia) {
			return playerForNation(state, nation.ID)
		}
	}
	return ""
}

func updateGaiaCountdown(state *State, runtime *rules.RuntimeRules, resolvedTurn int) {
	if runtime == nil || runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion {
		return
	}
	gaia, ok := gaiaPrerequisites(runtime)
	for index := range state.Nations {
		nation := &state.Nations[index]
		if !ok || isBarbarianPlayer(*state, playerForNation(*state, nation.ID)) || !nationHasGaiaRuntimePrerequisites(*state, nation.ID, gaia) {
			nation.GaiaCompletionTurn = 0
			continue
		}
		if nation.GaiaCompletionTurn == 0 {
			nation.GaiaCompletionTurn = resolvedTurn + runtime.Gaia.ActivationTurns
		}
	}
}

func gaiaPrerequisiteIDs(runtime *rules.RuntimeRules) (string, string, bool) {
	gaia, ok := gaiaPrerequisites(runtime)
	return gaia.BuildingID, gaia.WonderID, ok
}

func gaiaPrerequisites(runtime *rules.RuntimeRules) (rules.RuntimeGaia, bool) {
	if runtime == nil || runtime.Bloodlust || runtime.NetworkGame {
		return rules.RuntimeGaia{}, false
	}
	if runtime.Gaia.BuildingID != "" && runtime.Gaia.WonderID != "" {
		return normalizeGaiaPrerequisites(runtime.Gaia), true
	}
	buildingID, wonderID := "", ""
	for _, production := range runtime.Production {
		switch {
		case production.Kind == ProductionBuilding && production.ID == "IMPROVE_SYNTHETIC":
			buildingID = production.ID
		case production.Kind == ProductionWonder && production.ID == "WONDER_SYNTHETIC":
			wonderID = production.ID
		}
	}
	if buildingID == "" || wonderID == "" {
		return rules.RuntimeGaia{}, false
	}
	return normalizeGaiaPrerequisites(rules.RuntimeGaia{ActivationTurns: runtime.Gaia.ActivationTurns, BuildingID: buildingID, WonderID: wonderID}), true
}

func normalizeGaiaPrerequisites(gaia rules.RuntimeGaia) rules.RuntimeGaia {
	if gaia.MinBuildingCount < 1 {
		gaia.MinBuildingCount = 1
	}
	if gaia.SatelliteBuildingID != "" && gaia.MinSatelliteCount < 1 {
		gaia.MinSatelliteCount = 1
	}
	if gaia.TowerImprovementID != "" && gaia.MinTowerCount < 1 {
		gaia.MinTowerCount = 1
	}
	return gaia
}

func nationHasGaiaPrerequisites(state State, nationID, buildingID, wonderID string) bool {
	return nationHasGaiaRuntimePrerequisites(state, nationID, normalizeGaiaPrerequisites(rules.RuntimeGaia{BuildingID: buildingID, WonderID: wonderID}))
}

func nationHasGaiaRuntimePrerequisites(state State, nationID string, gaia rules.RuntimeGaia) bool {
	owners := make(map[string]bool)
	for _, player := range state.Players {
		if player.NationID == nationID {
			owners[player.ID] = true
		}
	}
	if len(owners) == 0 || !nationHasGaiaWonder(state, owners, gaia.WonderID) {
		return false
	}
	computerCount := nationGaiaBuildingCount(state, owners, gaia.BuildingID)
	if computerCount < gaia.MinBuildingCount {
		return false
	}
	satelliteCount := 0
	if gaia.SatelliteBuildingID != "" {
		satelliteCount = nationGaiaBuildingCount(state, owners, gaia.SatelliteBuildingID)
		if satelliteCount < gaia.MinSatelliteCount {
			return false
		}
	}
	if gaia.TowerImprovementID != "" {
		towerCount := nationGaiaTowerCount(state, owners, gaia.TowerImprovementID)
		if towerCount < gaia.MinTowerCount || !nationHasGaiaTowerCoverage(state, owners, gaia, satelliteCount) {
			return false
		}
	}
	return true
}

func nationGaiaBuildingCount(state State, owners map[string]bool, buildingID string) int {
	if buildingID == "" {
		return 0
	}
	count := 0
	for _, city := range state.Cities {
		if !owners[city.OwnerID] {
			continue
		}
		for _, building := range city.Buildings {
			if building.ID == buildingID && !isObsolete(city.Obsolete, building.ObsoletedBy) {
				count++
			}
		}
	}
	return count
}

func nationGaiaTowerCount(state State, owners map[string]bool, towerID string) int {
	count := 0
	for _, overlay := range state.Overlays {
		if overlay.Kind == "improvement" && overlay.Remaining <= 0 && overlay.ImprovementID == towerID && owners[overlay.OwnerID] {
			count++
		}
	}
	return count
}

func nationHasGaiaTowerCoverage(state State, owners map[string]bool, gaia rules.RuntimeGaia, satelliteCount int) bool {
	if gaia.MinTowerCoveragePercent <= 0 {
		return true
	}
	if len(state.Tiles) == 0 {
		return false
	}
	radius := gaiaTowerRadius(gaia, satelliteCount)
	covered := make(map[string]bool, len(state.Tiles))
	for _, overlay := range state.Overlays {
		if overlay.Kind != "improvement" || overlay.Remaining > 0 || overlay.ImprovementID != gaia.TowerImprovementID || !owners[overlay.OwnerID] {
			continue
		}
		center, ok := tileByID(state, overlay.TileID)
		if !ok {
			continue
		}
		for _, tile := range state.Tiles {
			if state.TileDistance(center, tile) <= radius {
				covered[tile.ID] = true
			}
		}
	}
	return len(covered)*100 >= gaia.MinTowerCoveragePercent*len(state.Tiles)
}

func gaiaTowerRadius(gaia rules.RuntimeGaia, satelliteCount int) int {
	radius := gaia.TowerMinRadius
	if radius < 0 {
		radius = 0
	}
	if gaia.TowerMaxRadius <= radius || gaia.MaxSatelliteCount <= gaia.MinSatelliteCount || satelliteCount <= gaia.MinSatelliteCount {
		return radius
	}
	deltaSatellites := satelliteCount - gaia.MinSatelliteCount
	maxDeltaSatellites := gaia.MaxSatelliteCount - gaia.MinSatelliteCount
	if deltaSatellites > maxDeltaSatellites {
		deltaSatellites = maxDeltaSatellites
	}
	radiusDelta := gaia.TowerMaxRadius - radius
	return radius + (deltaSatellites*radiusDelta+maxDeltaSatellites-1)/maxDeltaSatellites
}

func nationHasGaiaWonder(state State, owners map[string]bool, wonderID string) bool {
	for _, wonder := range state.Wonders {
		if wonder.ID != wonderID || wonder.Destroyed || !owners[wonder.OwnerID] {
			continue
		}
		city, ok := cityByID(state, wonder.CityID)
		if !ok || isObsolete(city.Obsolete, wonder.ObsoletedBy) {
			continue
		}
		return true
	}
	return false
}

func soleActiveNationPlayer(state State) string {
	nations := activeNationIDs(state)
	if len(nations) != 1 {
		return ""
	}
	return playerForNation(state, nations[0])
}

func activeNationIDs(state State) []string {
	seen := make(map[string]bool)
	for _, player := range state.Players {
		if player.Lifecycle == PlayerActive && player.NationID != "" && !isBarbarianPlayer(state, player.ID) {
			seen[player.NationID] = true
		}
	}
	return sortedKeys(seen)
}

func survivingNationIDs(state State) []string {
	seen := make(map[string]bool)
	for _, player := range state.Players {
		if player.Lifecycle == PlayerActive && player.NationID != "" && !isBarbarianPlayer(state, player.ID) && nationHasAssets(state, player) {
			seen[player.NationID] = true
		}
	}
	return sortedKeys(seen)
}

func nationHasAssets(state State, player Player) bool {
	for _, unit := range state.Units {
		if unit.OwnerID == player.ID {
			return true
		}
	}
	for _, city := range state.Cities {
		if city.OwnerID == player.ID {
			return true
		}
	}
	return false
}

func playerForNation(state State, nationID string) string {
	var players []string
	for _, player := range state.Players {
		if player.NationID == nationID && player.Lifecycle == PlayerActive {
			players = append(players, player.ID)
		}
	}
	sort.Strings(players)
	if len(players) == 0 {
		return ""
	}
	return players[0]
}

func playerByID(state *State, id string) (*Player, bool) {
	for index := range state.Players {
		if state.Players[index].ID == id {
			return &state.Players[index], true
		}
	}
	return nil, false
}

func playerByIDValue(state State, id string) (Player, bool) {
	for _, player := range state.Players {
		if player.ID == id {
			return player, true
		}
	}
	return Player{}, false
}

func terminalPayload(state *State) json.RawMessage {
	return lifecyclePayload(state.Terminal.WinningPlayerID, state.Terminal.Reason)
}

func lifecyclePayload(playerID, value string) json.RawMessage {
	body, _ := json.Marshal(struct {
		PlayerID string `json:"player_id"`
		Value    string `json:"value"`
	}{PlayerID: playerID, Value: value})
	return body
}

func containsAll(values, required []string, self string) bool {
	for _, value := range required {
		if value != self && !containsLifecycleString(values, value) {
			return false
		}
	}
	return true
}

func containsLifecycleString(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}

func sortedKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
