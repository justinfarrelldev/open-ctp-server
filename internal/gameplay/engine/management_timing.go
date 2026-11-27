package engine

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// IsManagementCommand classifies only the approved current-phase body family.
// Availability, ownership, costs and target legality remain ordinary mechanics.
// Unitless construction is a distinct typed variant; physical unit orders and
// freight-consuming route creation are deliberately not inferred by purpose.
func IsManagementCommand(version, kind string, payload json.RawMessage) bool {
	if version != rules.OriginalManagementTimingVersion {
		return false
	}
	switch kind {
	case CommandSetGovernment, CommandSetPublicWorksRate, CommandSetScienceRate, CommandSetResearch, CommandSetResearchGoal, CommandSetResearchObjectGoal, CommandSetReadiness, CommandSetSocialPolicy,
		CommandQueueProduction, CommandCancelProduction, CommandEditProduction, CommandRushBuy, CommandSellBuilding, CommandSetSpecialists,
		CommandEstablishContact, CommandSetWar, CommandProposeAgreement, CommandRespondAgreement, CommandCounterAgreement, CommandThreatenAgreement, CommandRespondThreat, CommandSetEmbargo, CommandDiplomaticFollowThrough, CommandCancelResearchStop:
		return true
	case CommandBuildImprovement:
		var body BuildImprovementPayload
		return json.Unmarshal(payload, &body) == nil && body.UnitID == "" && body.TileID != "" && body.ImprovementID != ""
	default:
		return false
	}
}
func immediateManagement(runtime *rules.RuntimeRules, command Command) bool {
	return runtime != nil && IsManagementCommand(runtime.ManagementTimingVersion, command.Type, command.Payload)
}

func applyManagementCommand(next State, command Command, runtime *rules.RuntimeRules, sources Sources, observation *finalizedCommandObservation) (State, []Event, Result, error) {
	policy, err := turns.New(next.Phase.Mode, time.Second)
	if err != nil {
		return State{}, nil, Result{}, err
	}
	// Management does not start deadlines, reopen early ends, consume an order
	// slot or replace the existing policy. The resolver checks exactly the usual
	// eligible/open/active-component authority without reading a wall clock.
	_, result, err := policy.Apply(next.AsTurnPolicyState(), turns.Command{Kind: turns.CommandManagement, ActorID: command.ActorPlayerID}, time.Time{})
	if err != nil {
		return State{}, nil, Result{}, err
	}
	if !result.Immediate || result.Resolved {
		return State{}, nil, Result{}, fmt.Errorf("management unexpectedly deferred or advanced turn")
	}
	// As in ordinary planning resolution, the already-authorized body executes
	// in resolver context so eligible non-active planners pass activeActor.
	// Never publish this transient context or loosen activeActor globally.
	locked := next.Phase.ResolutionLocked
	if next.Phase.Mode == turns.ModeSimultaneous || next.Phase.Mode == turns.ModeHybrid {
		next.Phase.ResolutionLocked = true
	}
	event, payload, combat, err := applyValidatedMutation(&next, command, runtime, sources)
	next.Phase.ResolutionLocked = locked
	if err != nil {
		return State{}, nil, Result{}, err
	}
	if err := scheduleNativeDiplomaticNuclearIntents(&next, command.ActorPlayerID, runtime, sources); err != nil {
		return State{}, nil, Result{}, err
	}
	return finalizeApplyObserving(observation, next, command, event, payload, combat, sources)
}
