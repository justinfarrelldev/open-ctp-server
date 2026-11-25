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
	ProposalID, ReceiverID, Kind, SecondKind string
	Generation                               uint64
	Reject                                   bool
	legacyEndEmbargo                         *nativeSourceOfferReceipt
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
	return nativeSourceProposalTaskForEvent(ctx, state, event, r)
}

func nativeSourceProposalTransportSupports(candidate *diplomacy.OriginalProposalCandidate) bool {
	if candidate == nil {
		return false
	}
	terms := nativeSourceOfferTerms{Kind: candidate.Kind, SecondKind: candidate.SecondKind}
	return terms.valid() && (terms == nativePeaceTerms && candidate.Tone == "kind" || terms != nativePeaceTerms && candidate.Tone == "equal")
}

// SupportsOrderedTerms checks shape only; it does not confer body authority.
func (task NativeSourceProposalTask) SupportsOrderedTerms() bool {
	return (nativeSourceOfferTerms{Kind: task.Kind, SecondKind: task.SecondKind}).valid()
}

func (task *NativeSourceProposalTask) matchesCommand(c *Command) bool {
	if task == nil || c == nil {
		return false
	}
	if task.Reject {
		var p respondAgreementPayload
		return c.Type == CommandRespondAgreement && decodeDiplomaticRequiredObject(c.Payload, map[string]any{"proposal_id": &p.ProposalID, "accept": &p.Accept}) == nil && p.ProposalID == task.ProposalID && !p.Accept
	}
	var p proposeAgreementPayload
	if c.Type != CommandProposeAgreement || decodeDiplomaticObject(c.Payload, map[string]any{"proposal_id": &p.ProposalID, "target_player_id": &p.TargetPlayerID, "kind": &p.Kind}, map[string]any{"initial_second": &p.InitialSecond}) != nil {
		return false
	}
	terms := nativeSourceOfferTerms{Kind: task.Kind, SecondKind: task.SecondKind}
	return p.ProposalID == task.ProposalID && p.TargetPlayerID == task.ReceiverID && terms.matches(DiplomaticProposal{Kind: p.Kind, InitialSecond: p.InitialSecond})
}

func nativeSourceArbitrateProposal(assessments ...diplomacy.OriginalProposalAssessment) (*diplomacy.OriginalProposalCandidate, error) {
	winner, complete := diplomacy.ChooseOriginalProposalCandidate(assessments...)
	if !complete || winner != nil && !nativeSourceProposalTransportSupports(winner) {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	return winner, nil
}

// ChooseNewProposal queues the motivation and Reaction together. No body runs
// between them. Recompute PRE in that order rather than treating the earlier
// milestone or an unsupported candidate as a transport decision.
func nativeSourceProposalTaskForEvent(ctx context.Context, state State, event NativeSourceEvent, r *rules.RuntimeRules) (*NativeSourceProposalTask, error) {
	if err := validateNativeNegotiationEvent(state, event); err != nil {
		return nil, err
	}
	if event.Kind != NativeSourceEventReactionMotivation {
		assessment, err := nativeNegotiationAssessment(ctx, state, event, r)
		if err != nil {
			return nil, err
		}
		if _, complete := diplomacy.ChooseOriginalProposalCandidate(assessment); !complete {
			return nil, ErrNativeSourceTurnCallbacksUnavailable
		}
		return nil, nil // complete PRE, not yet a transport decision
	}
	row := nativeDiplomaticParticipantFor(&state, event.Actor)
	cycle := row.Negotiations.cycleForEvent(event)
	var assessment diplomacy.OriginalProposalAssessment
	if cycle.MotivationResult != nil {
		motivation := event
		motivation.Kind = nativeMotivationEvent(row.BeginCaches.Motivations[cycle.Index].Kind)
		var err error
		assessment, err = nativeNegotiationAssessment(ctx, state, motivation, r)
		if err != nil {
			return nil, err
		}
	}
	reaction, err := nativeNegotiationAssessment(ctx, state, event, r)
	if err != nil {
		return nil, err
	}
	winner, err := nativeSourceArbitrateProposal(assessment, reaction)
	if err != nil || winner == nil {
		return nil, err
	}
	from, to, parties := nativeSourceOfferParties(state, event.Actor, event.SubjectID)
	terms := nativeSourceOfferTerms{Kind: winner.Kind, SecondKind: winner.SecondKind}
	if state.Phase.Mode != turns.ModeSequential || !parties || !nativeSourceRecipientSupportsTerms(to, terms) || state.Phase.ResolutionLocked || !nativeProposalNotificationsSupported(r) {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	prefix, known := nativeSourceOfferPrefix(state, from.ID, to.ID)
	if !known || !nativeSourceIncomingHistoryKnown(state, from.ID, to.ID) || !nativeSourceNoThreatReject(state, from.ID, terms) {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	if len(prefix) >= nativeSourceOffersPerDirectionLimit {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	if terms == nativeMapTerms {
		if r.NativeMapSharingVersion != rules.NativeMapSharingVersion || validateInitialCompoundState(state) != nil || nativeMapRecipient(&state, from.ID) == nil || nativeMapRecipient(&state, to.ID) == nil {
			return nil, ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	regardAge := nativeSourceAcceptedRecipeAge(prefix, to.ID, terms, int64(event.PlayerRound))
	if regardAge == nil {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	if _, known, err := invariantSourceOfferRegardAtAge(r, terms, *regardAge); err != nil || !known {
		if err != nil {
			return nil, err
		}
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	generation := uint64(len(prefix)) + 1
	id, err := NativeDiplomaticProposalID(*from.NativeIndex, *to.NativeIndex, generation)
	if err != nil {
		return nil, err
	}
	task := &NativeSourceProposalTask{ProposalID: id, ReceiverID: to.ID, Kind: terms.Kind, SecondKind: terms.SecondKind, Generation: generation}
	if len(row.SourceOfferHistory) == 0 && row.EndEmbargoOutcome != nil {
		legacy, ok := nativeLegacyEndEmbargoReceipt(state, *row)
		if !ok {
			return nil, ErrNativeSourceTurnCallbacksUnavailable
		}
		task.legacyEndEmbargo = &legacy
	}
	return task, nil
}

// Only the released advisory Reject(10) may participate in PRE. It does
// not select a response for a human; AI policy must beat it or stay blocked.
func nativeProposalNotificationsSupported(r *rules.RuntimeRules) bool {
	if r == nil || !nativeSourceScriptsExcludeEvent(r, "ToggleInitiative") || !nativeSourceScriptsExcludeEvent(r, "NewProposalReady") || !nativeSourceScriptsExcludeEvent(r, "ContinueDiplomacy") || r.CombatModifierAbsence == nil {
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
