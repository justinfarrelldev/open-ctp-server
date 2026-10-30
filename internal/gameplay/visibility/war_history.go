package visibility

import (
	"sort"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type OwnWarClockProjection struct {
	TargetPlayerID string `json:"target_player_id"`
	StartedTurn    *int   `json:"started_turn,omitempty"`
	LastEndedTurn  *int   `json:"last_ended_turn,omitempty"`
}
type OwnWarProjection struct {
	Version  string                  `json:"version"`
	Complete bool                    `json:"complete"`
	Wars     []OwnWarClockProjection `json:"wars"`
}

// projectOwnWars exposes ONLY this viewer's current ordinary war edges. Source
// absent/civilization0 slots are excluded here using actual canonical identity,
// never a guessed ordinal or a foreign war census. Dates remain unknown if nil.
func projectOwnWars(state engine.State, playerID string) *OwnWarProjection {
	result := &OwnWarProjection{Version: rules.OriginalWarHistoryVersion, Complete: true, Wars: []OwnWarClockProjection{}}
	active := make(map[string]bool, len(state.Players))
	for _, player := range state.Players {
		active[player.ID] = player.Lifecycle == engine.PlayerActive
	}
	if !active[playerID] {
		return result
	}
	relations := make(map[[2]string]*engine.DiplomaticWarHistory, len(state.Diplomacy))
	for _, relation := range state.Diplomacy {
		if relation.PlayerAID == playerID || relation.PlayerBID == playerID {
			relations[[2]string{relation.PlayerAID, relation.PlayerBID}] = relation.WarHistory
		}
	}
	for _, war := range state.Policy.Wars {
		if war.A != playerID && war.B != playerID {
			continue
		}
		target := war.A
		if target == playerID {
			target = war.B
		}
		if target == playerID || !active[target] || engine.IsBarbarianPlayer(state, target) {
			continue
		}
		clock := OwnWarClockProjection{TargetPlayerID: target}
		history := relations[[2]string{war.A, war.B}]
		if history != nil && history.Version == rules.OriginalWarHistoryVersion {
			if history.StartedTurn != nil {
				date := *history.StartedTurn
				clock.StartedTurn = &date
			}
			if history.LastEndedTurn != nil {
				date := *history.LastEndedTurn
				clock.LastEndedTurn = &date
			}
		}
		result.Wars = append(result.Wars, clock)
	}
	sort.Slice(result.Wars, func(i, j int) bool { return result.Wars[i].TargetPlayerID < result.Wars[j].TargetPlayerID })
	return result
}
