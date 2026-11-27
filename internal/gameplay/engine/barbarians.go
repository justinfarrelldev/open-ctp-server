package engine

import (
	"fmt"
	"math"
	"sort"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// The hostile barbarian faction is provisioned at startup but joins the turn
// order only when it has units. It never consumes an empire slot or can win.
type BarbarianState struct {
	NationTemplate *Nation `json:"nation_template,omitempty"`
	PlayerID       string  `json:"player_id"`
	SpawnSequence  uint64  `json:"spawn_sequence"`
}

func nextBarbarianRoll(state *State, n int) int {
	if state.RetailRNG == nil {
		return 0
	}
	return state.RetailRNG.Next(n)
}

func chooseBarbarianUnit(state *State, runtime *rules.RuntimeRules) (rules.RuntimeUnitDefinition, bool) {
	if runtime == nil || runtime.Risk == nil {
		return rules.RuntimeUnitDefinition{}, false
	}
	candidates := make([]rules.RuntimeUnitDefinition, 0)
	for _, unit := range runtime.Units {
		if unit.Domain != DomainLand || unit.Attack < 1 || hasEffect(runtimeUnitEffects(unit), EffectCantBuild) {
			continue
		}
		available := len(unit.Prerequisites) == 0
		for _, nation := range state.Nations {
			known := true
			for _, id := range unit.Prerequisites {
				known = known && containsString(nation.Advances, id)
			}
			available = available || known
		}
		if !available && state.Barbarians != nil && state.Barbarians.NationTemplate != nil {
			available = true
			for _, id := range unit.Prerequisites {
				available = available && containsString(state.Barbarians.NationTemplate.Advances, id)
			}
		}
		if available {
			candidates = append(candidates, unit)
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].Attack != candidates[j].Attack {
			return candidates[i].Attack > candidates[j].Attack
		}
		if candidates[i].SourceIndex != candidates[j].SourceIndex {
			return candidates[i].SourceIndex < candidates[j].SourceIndex
		}
		return candidates[i].ID < candidates[j].ID
	})
	count := min(len(candidates), runtime.Risk.RankMin)
	if count == 0 {
		return rules.RuntimeUnitDefinition{}, false
	} // retail asserted/crashed
	rank := min(runtime.Risk.RankMax, count-1)
	return candidates[rank+nextBarbarianRoll(state, count-rank)], true
}

func barbarianNeighbors(state State, center Tile, index map[[2]int]Tile) []Tile {
	result := make([]Tile, 8)
	for direction, d := range [][2]int{{0, -1}, {1, -1}, {1, 0}, {1, 1}, {0, 1}, {-1, 1}, {-1, 0}, {-1, -1}} {
		point, ok := state.coordinate(center.X+d[0], center.Y+d[1])
		if !ok {
			continue
		}
		if tile, exists := index[point]; exists && tile.ID != center.ID {
			result[direction] = tile
		}
	}
	return result
}
func barbarianTileIndex(state State) map[[2]int]Tile {
	result := make(map[[2]int]Tile, len(state.Tiles))
	for _, tile := range state.Tiles {
		result[[2]int{tile.X, tile.Y}] = tile
	}
	return result
}

// Source: barbarians.cpp::AddBarbarians. The last turn is exclusive; the random
// count is 1..max-1, not 1..max. Neighbor attempts are without replacement.
func addBarbarians(state *State, centerID string, fromHut bool, runtime *rules.RuntimeRules) (bool, error) {
	return addBarbariansAtRound(state, centerID, fromHut, state.Phase.Turn-1, runtime, nil)
}

func addBarbariansAtRound(state *State, centerID string, fromHut bool, round int, runtime *rules.RuntimeRules, annual *nativeSourceResolutionSession) (bool, error) {
	if runtime == nil || runtime.Risk == nil || state.Barbarians == nil || state.RetailRNG == nil {
		return false, nil
	}
	risk := runtime.Risk
	if round < risk.FirstTurn || round >= risk.LastTurn {
		return false, nil
	}
	maximum := risk.MaxSpontaneousBarbarians
	if fromHut {
		maximum = risk.MaxHutBarbarians
	}
	if maximum <= 1 {
		return false, nil // Never reproduce the source's invalid Next(maximum-1) bound.
	}
	if annual != nil && (state.RetailRNG.Calls > math.MaxUint64-2 || risk.RankMin < 1 || risk.RankMax < 0) {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	definition, ok := chooseBarbarianUnit(state, runtime)
	if !ok {
		return false, nil
	}
	center, ok := tileByID(*state, centerID)
	if !ok {
		return false, nil
	}
	wanted := nextBarbarianRoll(state, maximum-1) + 1
	neighbors := barbarianNeighbors(*state, center, barbarianTileIndex(*state))
	count := 0
	_, actorExisted := playerByIDValue(*state, state.Barbarians.PlayerID)
	var tried [8]bool
	for attempts := 0; attempts < 8 && count < wanted; attempts++ {
		if annual != nil {
			if err := annual.pollContext(); err != nil {
				return false, err
			}
			if state.RetailRNG.Calls == math.MaxUint64 {
				return false, ErrNativeSourceTurnCallbacksUnavailable
			}
		}
		which := nextBarbarianRoll(state, 8)
		for tried[which] {
			which = (which + 1) % 8
		}
		tried[which] = true
		tile := neighbors[which]
		if tile.ID == "" {
			continue
		}
		if isWaterTerrain(EffectiveTerrain(*state, tile.ID)) || stackCount(*state, tile.ID) >= maxArmySize {
			continue
		}
		if _, exists := cityByTile(*state, tile.ID); exists {
			continue
		}
		blocked := false
		for _, unit := range state.Units {
			if unit.TileID == tile.ID && unit.OwnerID != state.Barbarians.PlayerID {
				blocked = true
				break
			}
		}
		if blocked {
			continue
		}
		if annual == nil {
			if err := ensureBarbarianActor(state, runtime); err != nil {
				return false, err
			}
		} else if !actorExisted || state.Barbarians.SpawnSequence == math.MaxUint64 {
			return false, ErrNativeSourceTurnCallbacksUnavailable
		}
		state.Barbarians.SpawnSequence++
		id := fmt.Sprintf("barbarian-unit-%d", state.Barbarians.SpawnSequence)
		if annual != nil {
			if _, duplicate := unitByID(*state, id); duplicate {
				return false, ErrNativeSourceTurnCallbacksUnavailable
			}
		}
		unit := Unit{ID: id, OwnerID: state.Barbarians.PlayerID, TileID: tile.ID, ArmyID: "army:" + id}
		if runtime.NativeArmyRosterVersion != "" {
			unit.ArmyID = ""
		}
		applyUnitDefinition(&unit, definition)
		unit.FirstMove = NewFirstMove(runtime)
		unit.ActionState = NewUnitActionState(runtime)
		state.Units = append(state.Units, unit)
		seed := "barbarian-unit:" + unit.ID
		if annual == nil {
			noteNativePhysicalMutation(state, NativePhysicalUnitAppended(state, unit.ID, seed))
		} else if err := annual.appendNativeAnnualBarbarian(unit.ID, seed); err != nil {
			return false, err
		}
		if runtime.NativeArmyRosterVersion == "" {
			army := Army{ID: unit.ArmyID, OwnerID: unit.OwnerID, UnitIDs: []string{id}}
			if state.NativePhysicalOrder != nil {
				army.MemberOrderVersion = rules.OriginalArmyMemberOrderVersion
			}
			state.Armies = append(state.Armies, army)
		}
		count++
	}
	if count > 0 && !actorExisted && runtime.NativePhysicalOrderVersion != "" {
		if err := InitializeNativeObserverLifecycle(state, state.Barbarians.PlayerID); err != nil {
			return false, err
		}
		if runtime.NativePhysicalQueueVersion != "" {
			if err := InitializeNativeLifecycleJournal(state, state.Barbarians.PlayerID); err != nil {
				return false, err
			}
		}
	}
	return count > 0, nil
}

func IsBarbarianPlayer(state State, playerID string) bool { return isBarbarianPlayer(state, playerID) }

func BarbarianCommandAllowed(command string) bool {
	switch command {
	case CommandSetResearch, CommandSetResearchGoal, CommandSetResearchObjectGoal, CommandSetGovernment, CommandSetScienceRate, CommandSetPublicWorksRate, CommandSetSocialPolicy, CommandSetReadiness, CommandProposeAgreement, CommandRespondAgreement, CommandEstablishContact, CommandCancelResearchStop:
		return false
	default:
		return true
	}
}

func ensureBarbarianActor(state *State, runtime *rules.RuntimeRules) error {
	id := state.Barbarians.PlayerID
	if _, exists := playerByID(state, id); exists {
		return nil
	}
	candidate := *state
	candidate.Players = append([]Player(nil), state.Players...)
	candidate.Nations = append([]Nation(nil), state.Nations...)
	player := Player{ID: id, NationID: "nation-barbarian", Lifecycle: PlayerActive, Controller: ControllerAI}
	if runtime != nil && runtime.PlayerIndexVersion == rules.OriginalPlayerIndexVersion {
		index := 0
		player.NativeIndex = &index
	}
	candidate.Players = append(candidate.Players, player)
	nation := Nation{ID: "nation-barbarian", CivilizationID: "BARBARIAN", LeaderName: "Barbarians"}
	if template := state.Barbarians.NationTemplate; template != nil {
		nation = *template
		nation.Advances = append([]string(nil), template.Advances...)
		nation.Effects = cloneEffects(template.Effects)
	}
	zero := 0
	nation.SciencePercent, nation.PublicWorksPercent, nation.Readiness = &zero, &zero, "war"
	if runtime.CityNaming != nil {
		if civilization, ok := runtime.CityNaming.Civilization("BARBARIAN"); ok && civilization.LeaderName != "" {
			nation.LeaderName = civilization.LeaderName
		}
	}
	if government, ok := runtime.Government("GOVERNMENT_ANARCHY"); ok {
		nation.GovernmentID = government.ID
		upsertGovernmentEffects(&nation, government)
	}
	if runtime != nil && runtime.NativeController != nil {
		// A dormant/live template is not the late participant's own history.
		nation.NativeIdentity = nil
		nation.NativeEconomy = nil
		nation.NativeParticipant = nil
	}
	candidate.Nations = append(candidate.Nations, nation)
	if err := initializeNativeBarbarianBirth(&candidate, runtime); err != nil {
		return err
	}
	if runtime != nil && runtime.NativePhysicalOrderVersion != "" {
		if err := RegisterNativePhysicalActorBirth(&candidate, id); err != nil {
			return err
		}
		if runtime.NativeArmyRosterVersion != "" {
			if err := RegisterNativeArmyRosterActorBirth(&candidate, id); err != nil {
				return err
			}
		}
	}
	*state = candidate
	state.Phase.ActivePlayerOrder = append([]string{id}, state.Phase.ActivePlayerOrder...)
	state.Phase.ActivePlayerIndex++ // preserve the actor if a hut opened mid-turn
	for _, player := range state.Players {
		if player.ID != id {
			setWarState(state, id, player.ID, true)
		}
	}
	return nil
}

func spawnAnnualBarbarians(state *State, tileID string, runtime *rules.RuntimeRules) error {
	_, existed := playerByID(state, state.Barbarians.PlayerID)
	added, err := addBarbarians(state, tileID, false, runtime)
	if err != nil {
		return err
	}
	if added && !existed {
		state.Phase.ActivePlayerIndex = 0 // original Vandals take the first turn of the new year
		state.Policy.Deadline = nil
	}
	return nil
}

func barbarianTileVisible(state State, tileID string) bool {
	for _, player := range state.Players {
		if !isBarbarianPlayer(state, player.ID) && player.Lifecycle == PlayerActive && combatCurrentlyVisible(state, player.ID, tileID) {
			return true
		}
	}
	return false
}

// Source: Barbarians::BeginYear. Bound all searches. Fix the original
// single-human loop that accidentally ignored other empires' current visibility.
func advanceBarbarians(state *State, runtime *rules.RuntimeRules) error {
	if runtime == nil || runtime.Risk == nil || state.Barbarians == nil || state.RetailRNG == nil || len(state.Tiles) == 0 {
		return nil
	}
	risk := runtime.Risk
	round := state.Phase.Turn - 1
	if round < risk.FirstTurn || nextBarbarianRoll(state, 10000) >= risk.BarbarianChanceBPS {
		return nil
	}
	humans := []string{}
	for _, player := range state.Players {
		if player.Controller == ControllerHuman && player.Lifecycle == PlayerActive {
			humans = append(humans, player.ID)
		}
	}
	if len(humans) != 1 {
		width, height := 0, 0
		for _, tile := range state.Tiles {
			width = max(width, tile.X+1)
			height = max(height, tile.Y+1)
		}
		for tries := 0; tries < 400; tries++ {
			x, y := nextBarbarianRoll(state, width), nextBarbarianRoll(state, height)
			tile, exists := tileAtXY(*state, x, y)
			if exists && !barbarianTileVisible(*state, tile.ID) {
				return spawnAnnualBarbarians(state, tile.ID, runtime)
			}
		}
		return nil
	}
	cities := []City{}
	for _, city := range state.Cities {
		if city.OwnerID == humans[0] {
			cities = append(cities, city)
		}
	}
	if len(cities) == 0 {
		return nil
	}
	city := cities[nextBarbarianRoll(state, len(cities))]
	origin, ok := tileByID(*state, city.TileID)
	if !ok {
		return nil
	}
	current := origin
	visited := map[string]bool{current.ID: true}
	index := barbarianTileIndex(*state)
	for steps := 0; steps < 4000; steps++ {
		neighbors := barbarianNeighbors(*state, current, index)
		if len(neighbors) == 0 {
			return nil
		}
		candidate := neighbors[nextBarbarianRoll(state, len(neighbors))]
		if candidate.ID == "" || visited[candidate.ID] {
			continue
		}
		current = candidate
		visited[current.ID] = true
		if isWaterTerrain(EffectiveTerrain(*state, current.ID)) || barbarianTileVisible(*state, current.ID) {
			continue
		}
		close := false
		for _, city := range cities {
			if tile, ok := tileByID(*state, city.TileID); ok {
				dx, dy := state.TileDelta(current, tile)
				if max(absInt(dx), absInt(dy)) < risk.MinimumDistance {
					close = true
					break
				}
			}
		}
		if !close {
			return spawnAnnualBarbarians(state, current.ID, runtime)
		}
	}
	return nil
}
