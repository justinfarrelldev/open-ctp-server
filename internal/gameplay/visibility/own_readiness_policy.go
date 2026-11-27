package visibility

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"

// ReadOwnReadinessPolicy supplies the retained-country policy header, current
// owner level and ordinary actions. Spatial projection errors still take the
// full reader via prepareOwnPolicyInspection; no world rows reach the chooser.
func ReadOwnReadinessPolicy(state engine.State, actor string, ref engine.NativeSourceCallbackReference) (Projection, engine.ControllerRulesView, bool) {
	var zero engine.ControllerRulesView
	status := planningStatus(state, actor)
	if ref.Actor != actor || ref.Callback != engine.NativeSourceCallbackBeginReadiness || status == PlanningStatusQueued || engine.IsBarbarianPlayer(state, actor) {
		return Projection{}, zero, false
	}
	r, ok := prepareOwnPolicyInspection(state, actor)
	if !ok || r.frontier.Reference == nil || *r.frontier.Reference != ref {
		return Projection{}, zero, false
	}
	p := Projection{ViewerPlayerID: actor, Turn: state.Phase.Turn, Revision: state.Revision, PlanningStatus: status, OwnNativeIdentity: r.owner.OwnNativeIdentity, OwnNativeParticipant: r.owner.OwnNativeParticipant, OwnNativeDiplomaticParticipant: r.owner.OwnNativeDiplomaticParticipant, Contract: &ContractProjection{Version: viewerContractVersion}, Rules: &RulesProjection{ContentHash: state.Rules.ContentHash}}
	nationID := nationForPlayer(state, actor)
	for _, n := range state.Nations {
		if n.ID == nationID {
			p.Diplomacy = &DiplomacyProjection{Readiness: n.Readiness}
			if controllerReplayAdvice(state, actor) || viewerCanAct(state, p, actor) {
				p.LegalActions = appendReadinessActions(nil, actor, n.Readiness)
			}
			break
		}
	}
	return p, r.rules, true
}
