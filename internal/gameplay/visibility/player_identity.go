package visibility

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"sort"
)

// These are public lobby/participant identities, not inferred from visible units.
// ColorIndex is the persisted zero-based palette slot; nil is an older save with
// no assigned slot. The client chooses artwork/RGBA, not geopolitical ownership.
type PlayerIdentity struct {
	NativeIndex    *int   `json:"native_index,omitempty"`
	IsBarbarian    bool   `json:"is_barbarian,omitempty"`
	LeaderName     string `json:"leader_name,omitempty"`
	ID             string `json:"id"`
	NationID       string `json:"nation_id"`
	CivilizationID string `json:"civilization_id,omitempty"`
	ColorIndex     *int   `json:"color_index,omitempty"`
}

func playerIdentities(state engine.State) []PlayerIdentity {
	civilizations := map[string]string{}
	leaders := map[string]string{}
	for _, nation := range state.Nations {
		civilizations[nation.ID] = nation.CivilizationID
		leaders[nation.ID] = nation.LeaderName
	}
	result := make([]PlayerIdentity, 0, len(state.Players))
	for _, player := range state.Players {
		result = append(result, PlayerIdentity{NativeIndex: copyValue(player.NativeIndex), ID: player.ID, IsBarbarian: engine.IsBarbarianPlayer(state, player.ID), NationID: player.NationID, LeaderName: leaders[player.NationID], CivilizationID: civilizations[player.NationID], ColorIndex: copyValue(player.ColorIndex)})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result
}
