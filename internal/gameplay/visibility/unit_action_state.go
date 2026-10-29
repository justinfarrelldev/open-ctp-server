package visibility

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Public immutable native readiness policy. This does not expose the other
// gameplay constants or claim ordinary command/target permission.
type UnitActionPolicyProjection struct {
	Version               string `json:"version"`
	SpecialActionMoveCost int    `json:"special_action_move_cost"`
}

func projectUnitActionPolicy(runtime rules.RuntimeRules) *UnitActionPolicyProjection {
	if runtime.UnitActionStateVersion == "" {
		return nil
	}
	return &UnitActionPolicyProjection{Version: runtime.UnitActionStateVersion, SpecialActionMoveCost: runtime.Constants.SpecialActionMoveCost}
}

// Called only in the current owner's projection branch, never foreign sight or
// fog memory. Both the header and optional known-false flags are viewer-owned.
func projectUnitActions(state *engine.UnitActionState) *engine.UnitActionState {
	if state == nil {
		return nil
	}
	result := *state
	if state.UsedSpecial != nil {
		value := *state.UsedSpecial
		result.UsedSpecial = &value
	}
	if state.Fought != nil {
		value := *state.Fought
		result.Fought = &value
	}
	return &result
}
