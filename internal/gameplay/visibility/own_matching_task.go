package visibility

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"

// MatchingTaskRead contains only the controller fields read when converting an
// ordinary matching task into an order. It is not a public viewer projection.
type MatchingTaskRead struct {
	Projection Projection
	Task       *engine.NativeSourceMatchingTask
	Rules      engine.ControllerRulesView
	Reference  *engine.NativeSourceCallbackReference
}

func ReadOwnMatchingTask(state engine.State, actor string, ref engine.NativeSourceCallbackReference) (MatchingTaskRead, bool) {
	if ref.Actor != actor || ref.Callback != engine.NativeSourceCallbackMatchResources || planningStatus(state, actor) == PlanningStatusQueued || engine.IsBarbarianPlayer(state, actor) {
		return MatchingTaskRead{}, false
	}
	read, ok := prepareOwnPolicyInspection(state, actor)
	if !ok || read.frontier.Reference == nil || *read.frontier.Reference != ref || read.frontier.OptionsError != nil {
		return MatchingTaskRead{}, false
	}
	o := read.frontier.Options
	// Refuel, bombardment and strategic opportunities use different readers and
	// precede a plain task. Never discard a higher-priority offer.
	if o.Refuel != nil || o.Bombard != nil || o.Strategic != nil || o.Task == nil {
		return MatchingTaskRead{}, false
	}
	p := Projection{ViewerPlayerID: actor, Turn: state.Phase.Turn, Revision: state.Revision, OwnNativeParticipant: read.owner.OwnNativeParticipant, OwnNativeIdentity: read.owner.OwnNativeIdentity}
	for _, u := range state.Units {
		if u.ID == o.Task.UnitID && u.OwnerID == actor && unitVisibleToPlayer(state, actor, read.visible, u) {
			p.Units = []UnitProjection{{ID: u.ID, OwnerID: actor}}
			break
		}
	}
	return MatchingTaskRead{Projection: p, Task: o.Task, Rules: read.rules, Reference: read.frontier.Reference}, true
}
