package engine

import (
	"errors"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// InitializeBarbarianPolicy captures Player::InitPlayer's hostile AI civilization
// at new-game creation, even though its first units/turn arrive much later. The
// original Vandals also begin with explored terrain, not omniscient unit/city
// visibility. Human projections never receive these private observations.
func InitializeBarbarianPolicy(state State, runtime *rules.RuntimeRules, playerID string, roll StartingAdvanceRoll) (State, error) {
	if state.RetailRNG == nil {
		return State{}, errors.New("barbarian initialization requires original shared RNG")
	}
	if playerID == "" || state.Barbarians != nil || state.Revision != 0 || state.EventSequence != 0 || state.Phase.Turn != 1 || len(state.Cities) != 0 {
		return State{}, errors.New("barbarian policy requires a fresh new-game state")
	}
	if _, exists := playerByIDValue(state, playerID); exists {
		return State{}, errors.New("barbarian actor collides with an empire")
	}
	template := State{
		SchemaVersion: StateSchemaV1, Rules: state.Rules, Tiles: state.Tiles, RNG: state.RNG, RetailRNG: state.RetailRNG,
		Phase:   PhaseState{Mode: "sequential", ModeVersion: "turn-policy-v1", Turn: 1, ActivePlayerOrder: []string{playerID}},
		Players: []Player{{ID: playerID, NationID: "nation-barbarian", Lifecycle: PlayerActive, Controller: ControllerAI}},
		Nations: []Nation{{ID: "nation-barbarian", CivilizationID: "BARBARIAN", LeaderName: "Barbarians"}},
	}
	initialized, err := InitializeStartingAdvances(template, runtime, roll)
	if err != nil {
		return State{}, err
	}
	nation := initialized.Nations[0]
	if runtime != nil {
		if difficulty := runtime.DifficultyEffects(); difficulty != nil {
			if difficulty.ControllerPolicy == rules.ControllerNeutralDifficultyV1 {
				nation.Gold = difficulty.StartingGold
				nation.PublicWorks = 0
			} else {
				nation.Gold = difficulty.AIStartingGold
				nation.PublicWorks = difficulty.AIStartingPublicWorks
			}
		}
	}
	candidate := state
	candidate.RetailRNG = initialized.RetailRNG
	candidate.Barbarians = &BarbarianState{PlayerID: playerID, NationTemplate: &nation}
	candidate.Fog = append([]FogObservation(nil), state.Fog...)
	// Native neutral setup explores the entire world. Under the explicit
	// anti-privilege policy it learns geography only through ordinary sight.
	if runtime != nil && runtime.DifficultyEffects() != nil && runtime.DifficultyEffects().ControllerPolicy == rules.ControllerNeutralDifficultyV1 {
		return candidate, nil
	}
	for _, tile := range state.Tiles {
		river, good := tile.River, tile.GoodID
		candidate.Fog = append(candidate.Fog, FogObservation{PlayerID: playerID, TileID: tile.ID, Turn: 1, Terrain: tile.Terrain, River: &river, GoodID: &good})
	}
	return candidate, nil
}
