package ai

import (
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Public lobby identities may carry durable political slots. Palette indices,
// civilization IDs, controller types and canonical slice positions are never
// substitutes. Missing slots remain missing, even under a supported pin.
func observedNativePlayerIndices(input ControllerInput) (map[string]int, error) {
	p := input.Projection
	out := map[string]int{}
	if p.Rules.PlayerIndexVersion != "" && p.Rules.PlayerIndexVersion != rules.OriginalPlayerIndexVersion {
		return nil, fmt.Errorf("unsupported observed native player index version")
	}
	seen := [rules.OriginalMaxPlayers]bool{}
	ids := map[string]bool{}
	for _, player := range p.Players {
		if ids[player.ID] {
			return nil, fmt.Errorf("duplicate observed political player identity")
		}
		ids[player.ID] = true
		if player.NativeIndex == nil {
			continue
		}
		index := *player.NativeIndex
		if p.Rules.PlayerIndexVersion != rules.OriginalPlayerIndexVersion || index < 0 || index >= rules.OriginalMaxPlayers || seen[index] || (index == 0) != player.IsBarbarian {
			return nil, fmt.Errorf("unbound/duplicate/invalid observed political player index")
		}
		seen[index] = true
		out[player.ID] = index
	}
	return out, nil
}
