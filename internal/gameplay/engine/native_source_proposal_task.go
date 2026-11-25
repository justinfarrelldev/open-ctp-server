package engine

import (
	"context"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const (
	NativeSourceCallbackNewProposal    NativeSourceCallbackKind = "NewProposalEvent"
	NativeSourceCallbackRejectProposal NativeSourceCallbackKind = "Reject:ResponseEvent"
)

// NativeSourceProposalTask is owned planner data and confers no body authority.
// The locked factory derives the same task again from its sealed callback.
type NativeSourceProposalTask struct {
	ProposalID, ReceiverID, Kind string
	Reject                       bool
}

func (request NativeParticipantProgressRequest) NativeSourceProposalTask(ctx context.Context) (*NativeSourceProposalTask, error) {
	if request.origin == nil || request.SourceCallback == nil || (request.SourceCallback.Callback != NativeSourceCallbackNewProposal && request.SourceCallback.Callback != NativeSourceCallbackRejectProposal) {
		return nil, ErrNativeSourceFrameUnavailable
	}
	supplied := cloneNativeProgressRequest(request)
	supplied.origin = nil
	if !reflect.DeepEqual(supplied, request.origin.scope) {
		return nil, ErrNativeSourceFrameUnavailable
	}
	return OwnNativeSourceProposalTask(ctx, request.origin.state, request.Cursor.PlayerID)
}

func OwnNativeSourceProposalTask(ctx context.Context, state State, actor string) (*NativeSourceProposalTask, error) {
	r, err := runtimeRulesForState(state)
	if err != nil {
		return nil, err
	}
	if state.NativeSourceTurn == nil || state.NativeSourceTurn.Events == nil || state.NativeSourceTurn.Events.Current == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	event := *state.NativeSourceTurn.Events.Current
	switch event.Callback {
	case NativeSourceCallbackNewProposal, NativeSourceCallbackRejectProposal:
		if _, err := CurrentNativeSourceCallbackReference(state, actor, event.Callback); err != nil {
			return nil, err
		}
	default:
		return nil, ErrNativeSourceFrameUnavailable
	}
	if event.Callback == NativeSourceCallbackRejectProposal {
		return nativeSourceRejectTask(state, event, r)
	}
	return nativeSourceProposalForReaction(ctx, state, event, r)
}

// Only end-embargo currently has joined ordinary outcome and notification
// handling. Evaluating another candidate is not permission to issue it.
func nativeSourceProposalTransportSupports(candidate *diplomacy.OriginalProposalCandidate) bool {
	return candidate != nil && candidate.Kind == "request-end-embargo" && candidate.SecondKind == "" && candidate.Tone == "equal"
}

// This slice joins only a single visited human in ordinary sequential pace.
// Re-run the PRE reads during Reaction and arbitrate in actual source order.
// The saved milestone is not a candidate, decision, or body grant.
func nativeSourceProposalForReaction(ctx context.Context, state State, event NativeSourceEvent, r *rules.RuntimeRules) (*NativeSourceProposalTask, error) {
	if event.Kind != NativeSourceEventReactionMotivation {
		return nil, nil
	}
	row := nativeDiplomaticParticipantFor(&state, event.Actor)
	if row == nil || row.Negotiations == nil || row.Negotiations.Traversal == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	var cycle *NativeNegotiationCycle
	for i := range row.Negotiations.Traversal.Cycles {
		c := &row.Negotiations.Traversal.Cycles[i]
		if c.ReactionSerial == event.Serial {
			cycle = c
			break
		}
	}
	if cycle == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	if cycle.MotivationResult == nil || int(cycle.Index) >= len(row.BeginCaches.Motivations) {
		return nil, nil
	}
	motivation := NativeSourceEvent{Actor: event.Actor, SubjectID: event.SubjectID, Kind: nativeMotivationEvent(row.BeginCaches.Motivations[cycle.Index].Kind), NegotiationIndex: event.NegotiationIndex}
	assessment, err := nativeNegotiationAssessment(ctx, state, motivation, r)
	if err != nil {
		return nil, err
	}
	reaction, err := nativeNegotiationAssessment(ctx, state, event, r)
	if err != nil {
		return nil, err
	}
	winner, complete := diplomacy.ChooseOriginalProposalCandidate(assessment, reaction)
	if complete && winner == nil {
		return nil, nil
	}
	from, fromKnown := playerByIDValue(state, event.Actor)
	to, toKnown := playerByIDValue(state, event.SubjectID)
	_, pending := nativeProposalCycle(state, event.Actor)
	if state.Phase.Mode != turns.ModeSequential || !complete || !nativeSourceProposalTransportSupports(winner) || pending != cycle || !nativeSourceFirstSinglePeerOffer(row.Negotiations.Traversal) || !fromKnown || !toKnown || from.Controller != ControllerAI || to.Controller != ControllerHuman || from.NativeIndex == nil || to.NativeIndex == nil || state.Phase.ResolutionLocked || !nativeHumanProposalNotificationsSupported(r) {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	if d := nativeDirection(state.DiplomaticProtocol, to.ID, from.ID, false); d == nil || d.Generation != 0 || d.Latest != nil || len(d.ActiveThreats) != 0 {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	if _, known, err := invariantEndEmbargoRegard(r); err != nil || !known {
		if err != nil {
			return nil, err
		}
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	id, err := NativeDiplomaticProposalID(*from.NativeIndex, *to.NativeIndex, 1)
	if err != nil {
		return nil, err
	}
	return &NativeSourceProposalTask{ProposalID: id, ReceiverID: to.ID, Kind: "request-end-embargo"}, nil
}

func nativeSourceFirstSinglePeerOffer(t *NativeNegotiationTraversal) bool {
	eligible := 0
	for _, visit := range t.Visits {
		if visit.Eligible {
			eligible++
		}
	}
	if eligible != 1 {
		return false
	}
	for _, cycle := range t.Cycles {
		if cycle.Offer != nil {
			return false
		}
	}
	return true
}

// The released SLIC PRE merely considers an advisory reject. It cannot execute
// a response for the headless human. Exclude additional or changed scripts.
func nativeHumanProposalNotificationsSupported(r *rules.RuntimeRules) bool {
	if !nativeSourceScriptsExcludeEvent(r, "ToggleInitiative") || !nativeSourceScriptsExcludeEvent(r, "NewProposalReady") || !nativeSourceScriptsExcludeEvent(r, "ContinueDiplomacy") || r.CombatModifierAbsence == nil {
		return false
	}
	body := nativeSourceSLICTokens("ConsiderResponse(player[0].owner, player[1].owner, 10, 1, 1, 1, 1);")
	for _, hook := range [][2]string{{"NewProposal", "Default_ProposalResponseEvent"}, {"Reject", "Default_ThreatResponseEvent"}} {
		found := false
		for _, file := range r.CombatModifierAbsence.Files {
			name, err := nativeSLICRegistrationWithBody(file.Source, hook[0], body)
			if err != nil || name != "" && (found || name != hook[1]) {
				return false
			}
			found = found || name != ""
		}
		if !found {
			return false
		}
	}
	return true
}
