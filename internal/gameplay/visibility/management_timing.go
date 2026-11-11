package visibility

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func managementTimingEnabled(projection Projection) bool {
	return projection.Rules != nil && projection.Rules.ManagementTimingVersion == rules.OriginalManagementTimingVersion
}

// Only current ordinary management options are retained while physical orders
// are queued. Existing eligibility/cost/owner producers remain authoritative;
// no generic non-hostile or unit-bound action gains immediate timing.
func managementActions(state engine.State, p Projection, actor string, inspector *engine.Inspector) []ActionProjection {
	actions := researchActions(p, actor)
	actions = append(actions, researchGoalActions(state, actor, inspector)...)
	actions = append(actions, governmentActions(p, actor)...)
	actions = append(actions, diplomacyActions(state, p, actor)...)
	actions = append(actions, specialistActions(p, actor)...)
	actions = append(actions, preparedProductionActions(p, actor, inspector)...)
	actions = append(actions, publicWorksTerrainActions(p, actor)...)
	kept := actions[:0]
	for _, a := range actions {
		if engine.IsManagementCommand(p.Rules.ManagementTimingVersion, a.Command, a.Payload) {
			kept = append(kept, a)
		}
	}
	return kept
}
