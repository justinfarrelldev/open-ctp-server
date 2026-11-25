package engine

import (
	"bytes"
	"context"

	"fmt"
	"reflect"
	"strconv"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// NativeSourceProposalResponseTask is recipient-owned planner data. It carries
// no sender policy, cannot select the source actor, and grants no body authority.
type NativeSourceProposalResponseTask struct {
	ProposalID, ReceiverID      string
	Generation, ShownSerial     uint64
	Accept                      bool
	Action, Term, Stage, CityID string
}

// NativeSourceAIProposalRecipient is a scheduling hint for the sole published
// response window. An unresolved response still holds the sender's frontier.
func NativeSourceAIProposalRecipient(s State) string {
	actor := NativeDiplomaticReplyActor(s)
	if p, ok := playerByIDValue(s, actor); ok && p.Controller == ControllerAI && p.Lifecycle == PlayerActive {
		return actor
	}
	return ""
}

// NativeDiplomaticReplyActor is a discovery hint, not timing or command authority.
// Publish a human's initiative too: discovery must not resume their AI peer.
func NativeDiplomaticReplyActor(s State) string {
	sender := nativeSourceActiveProposalSender(s)
	if sender == "" {
		return ""
	}
	if _, c := nativeSourceResponseCycle(s, sender); c != nil {
		return nativeReplyActor(c.liveOffer(s, sender))
	}
	return nativeReplyActor(nativeOrdinaryInbox(s))
}

func nativeSourceAIProposalWindow(s State) (*NativeSourceNegotiations, *NativeNegotiationCycle) {
	if sender := nativeSourceActiveProposalSender(s); sender != "" {
		n, c := nativeSourceResponseCycle(s, sender)
		// The live ordinary offer already checks the recipient's supported terms.
		if c != nil && c.Offer.Generation != 0 && n.Callback.Actor == sender {
			if p, ok := playerByIDValue(s, nativeReplyActor(c.liveOffer(s, sender))); ok && p.Controller == ControllerAI {
				return n, c
			}
		}
	}
	return nil, nil
}

func OwnNativeSourceProposalResponseTask(ctx context.Context, s State, actor string) (*NativeSourceProposalResponseTask, error) {
	if ctx == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r, err := runtimeRulesForState(s)
	if err != nil {
		return nil, err
	}
	return nativeSourceProposalResponseTask(s, actor, r)
}

func nativeSourceProposalResponseTask(s State, actor string, r *rules.RuntimeRules) (*NativeSourceProposalResponseTask, error) {
	n, c := nativeSourceAIProposalWindow(s)
	if r == nil || r.NativeController == nil ||
		r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || r.NativeDiplomaticTermsVersion != rules.NativeDiplomaticTermsVersion ||
		!nativeProposalNotificationsSupported(r) {
		return nil, ErrNativeSourceFrameUnavailable
	}
	program, err := r.NativeController.Program()
	if err != nil {
		return nil, err
	}
	if c == nil {
		pending := nativeOrdinaryInbox(s)
		if pending == nil || nativeReplyActor(pending) != actor || r.NativeFairMotivationsVersion != rules.NativeFairMotivationsVersion {
			return nil, ErrNativeSourceFrameUnavailable
		}
		task := &NativeSourceProposalResponseTask{ProposalID: pending.Proposal.ID, ReceiverID: actor, Generation: pending.Proposal.ProtocolGeneration, Stage: pending.Stage}
		if !nativeFairNegotiationReply(s, pending, task, program) {
			return nil, ErrNativeSourceTurnCallbacksUnavailable
		}
		return task, nil
	}
	if nativeReplyActor(c.liveOffer(s, n.Callback.Actor)) != actor {
		return nil, ErrNativeSourceFrameUnavailable
	}
	sender := n.Callback.Actor
	live := c.liveOffer(s, sender)
	task := &NativeSourceProposalResponseTask{ProposalID: c.Offer.ProposalID, ReceiverID: actor, Generation: c.Offer.generation(), ShownSerial: c.Offer.ShownSerial}
	if live.Stage != diplomaticAwaitReceiver {
		task.Stage = live.Stage
		if !nativeFairNegotiationReply(s, live, task, program) {
			return nil, ErrNativeSourceTurnCallbacksUnavailable
		}
		return task, nil
	}
	var accept, known bool
	switch c.Offer.terms() {
	case nativeEndEmbargoTerms:
		accept, known = nativeSourceEndEmbargoReply(s, sender, actor, program)
	case nativePeaceTerms:
		// Shown belongs to the sender's retained traversal: NewTurnCount
		// has not switched to the off-turn recipient or the logical year.
		accept, known = nativeSourcePeaceReply(s, sender, actor, n.Callback.PlayerRound, program)
	case nativeMapTerms:
		accept, known = nativeSourceMapReply(s, n, c, r, program)
	}
	if !known && r.NativeFairMotivationsVersion == rules.NativeFairMotivationsVersion && nativeFairNegotiationReply(s, live, task, program) {
		return task, nil
	}
	if !known {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	task.Accept = accept
	return task, nil
}

// EndEmbargo_ProposalResponseEvent enters its ordinary ACCEPT branch only
// after eliminating both counters. Below FRIEND the first counter short
// circuits, so this slice never needs foreign MapAnalysis trade totals.
func nativeSourceEndEmbargoReply(s State, sender, receiver string, program *rules.OriginalAIProgram) (accept, known bool) {
	if !nativeDiplomaticEmbargo(s, receiver, sender) || nativeDiplomaticEmbargo(s, sender, receiver) || playersAtWar(s, sender, receiver) {
		return false, false
	}
	row := nativeDiplomaticParticipantFor(&s, receiver)
	if row == nil {
		return false, false
	}
	peer := diplomacy.ParticipantPeerFor(&row.Core, sender)
	if peer == nil || !peer.RegardComplete || nativeSourcePeacefulPublicRegard(s, receiver, sender, peer.Regard.Total) >= diplomacy.DiplomaticFriendRegard {
		return false, false
	}
	// Neither existing gift nor treaty PRE applies to a bare request. Check
	// the real catalog as these handlers classify FIRST and NONE by Category.
	first, ok := program.Record("DiplomacyProposal", nativeEndEmbargoRecord)
	if !ok || len(first.Record.FieldsByKey("Category")) != 1 || first.Record.FirstValue("Category") != "Request" {
		return false, false
	}
	a, b, known := nativeSourceProposalResponsePriorities(program, peer.PolicyID, nativeEndEmbargoRecord)
	if !known {
		return false, false
	}
	return nativeSourceEndEmbargoResponseWinner(a, b)
}

func nativeSourceProposalResponsePriorities(program *rules.OriginalAIProgram, policyID, record string) (accept, reject int64, known bool) {
	second, ok := program.Record("DiplomacyProposal", "PROPOSAL_NONE")
	if !ok || second.Record.FirstValue("Type") != "NONE" || len(second.Record.FieldsByKey("Category")) != 0 {
		return 0, 0, false
	}
	policy, err := program.Diplomacy(policyID)
	if err != nil {
		return 0, 0, false
	}
	elem, ok := nativeSourceProposalElement(program, policy, record)
	if !ok {
		return 0, 0, false
	}
	// Response.priority is signed16. The C++ getters leave the destination
	// untouched for an absent field: missing is not known zero.
	accept, aErr := strconv.ParseInt(elem.FirstValue("AcceptPriority"), 10, 16)
	reject, rErr := strconv.ParseInt(elem.FirstValue("RejectPriority"), 10, 16)
	return accept, reject, aErr == nil && rErr == nil
}

func nativeSourceEndEmbargoResponseWinner(accept, reject int64) (bool, bool) {
	// Retail eventcb.txt: SLIC Reject(10), specialist Accept(priority),
	// generic Reject(priority), generic Accept(50 iff accept > 0).
	// Foreigner::ConsiderResponse replaces only on strictly greater priority.
	// Do not use the advisory script alone as a headless robot's answer.
	priority, yes := int64(10), false
	if accept > priority {
		priority, yes = accept, true
	}
	if reject > priority {
		priority, yes = reject, false
	}
	if accept > 0 && 50 > priority {
		priority, yes = 50, true
	}
	return yes, priority > 10
}

func nativeSourcePeaceReply(s State, sender, receiver string, round int32, program *rules.OriginalAIProgram) (accept, known bool) {
	if round < 1 || playersAtWar(s, sender, receiver) || NativeDiplomaticPactActive(s, sender, receiver, "peace") || !nativePeaceProposalRecordSupported(program) {
		return false, false
	}
	row := nativeDiplomaticParticipantFor(&s, receiver)
	if row == nil {
		return false, false
	}
	peer := diplomacy.ParticipantPeerFor(&row.Core, sender)
	if peer == nil {
		return false, false
	}
	a, b, known := nativeSourceProposalResponsePriorities(program, peer.PolicyID, "PROPOSAL_TREATY_PEACE")
	if !known {
		return false, false
	}
	// PeaceTreaty_ProposalResponseEvent rejects COLDWAR in the personality/
	// never-war branch and requires NEUTRAL otherwise. With no active war or
	// Peace, both guards reduce to effective regard strictly above COLDWAR
	// (Diplomat::ComputeEffectiveRegard); no personality/war-age guess needed.
	var regard, trust, noWarDesire diplomacy.DiplomaticDecision
	if peer.RegardComplete {
		regard = diplomacy.DiplomaticKnown(peer.Regard.Effective > diplomacy.DiplomaticColdwarRegard)
	}
	if peer.TrustComplete {
		trust = diplomacy.DiplomaticKnown(peer.Trust >= diplomacy.DiplomaticColdwarRegard)
	}
	if peer.WarDesire.Known && !peer.WarDesire.Estimated {
		noWarDesire = diplomacy.DiplomaticNot(peer.WarDesire)
	}
	hotwar := nativeSourceLastHotwarAttackAge(s, *row, sender)
	coldwar := nativeSourceLastColdwarAttackAge(s, *row, sender, round)
	eligible := diplomacy.DiplomaticAnd(regard, trust, noWarDesire,
		diplomacy.DiplomaticNumber(hotwar, func(age int64) bool { return age > 10 }, false),
		diplomacy.DiplomaticNumber(coldwar, func(age int64) bool { return age > 5 }, false))
	intoReceiver := diplomacy.DiplomaticNumber(peer.LastIncursion, func(stamp int64) bool { return stamp == int64(round) }, false)
	withdraws, withdrawalKnown := nativeSourceOwnWithdrawal(s, sender, receiver)
	counter := diplomacy.DiplomaticAnd(intoReceiver, diplomacy.DiplomaticDecision{Value: withdraws, Known: withdrawalKnown})
	return nativeSourcePeaceResponseWinner(a, b, eligible, counter)
}

func nativeSourcePeaceResponseWinner(accept, reject int64, eligible, counter diplomacy.DiplomaticDecision) (bool, bool) {
	// eventcb.txt: SLIC Reject(10), Peace specialist, generic Reject, then
	// generic Accept(50 iff accept > 0). The bare treaty is not a gift, and
	// ProposalAnalysis::AcceptTreatyCondition leaves Peace at PROPOSAL_MAX;
	// without a gift, DefaultTreatyResponse proposes nothing. Bare Peace is
	// affordable. Earlier proposals win ties via Foreigner::ConsiderResponse.
	genericPriority, genericAccept := max(int64(10), reject), false
	if accept > 0 && 50 > genericPriority {
		genericPriority, genericAccept = 50, true
	}
	// The specialist precedes both generic handlers. At equal priority it
	// can change a Reject to Accept or a generic Accept to a withdrawal counter.
	if accept <= 10 || accept < genericPriority || eligible.Known && !eligible.Value {
		return genericAccept, genericPriority > 10 // The advisory SLIC alone cannot authorize a response.
	}
	if counter.Known && !counter.Value && (genericAccept || eligible.Known && eligible.Value) {
		return true, true
	}
	return false, false
}

func (task NativeSourceProposalResponseTask) CommandID() string {
	if task.Stage != "" {
		return fmt.Sprintf("native-proposal-response:%s:%d:%s", task.ProposalID, task.ShownSerial, task.Stage)
	}
	return fmt.Sprintf("native-proposal-response:%s:%d", task.ProposalID, task.ShownSerial)
}

func (task NativeSourceProposalResponseTask) matchesCommand(command Command) bool {
	kind, raw, err := task.OrdinaryBody()
	if err != nil {
		return false
	}
	actual, err := NormalizeNativeSourceBodyPayload(kind, command.Payload)
	return err == nil && command.ID == task.CommandID() && command.IdempotencyKey == task.CommandID() && command.ActorPlayerID == task.ReceiverID && command.Type == kind && bytes.Equal(raw, actual)
}

func (request NativeParticipantProgressRequest) sealedNativeSourceProposalResponse() bool {
	if request.origin == nil || !nativeReplyKind(request.origin.scope.Command.Type) || request.origin.purpose != nativeParticipantExecute || request.SourceCallback != nil || request.Command.AI == nil {
		return false
	}
	scope := cloneNativeProgressRequest(request)
	scope.origin = nil
	return reflect.DeepEqual(scope, request.origin.scope)
}

// The sender's Shown event has already retired. This ordinary receiver body
// must match the locked published window, not a fabricated receiver callback.
func (request NativeParticipantProgressRequest) NativeSourceProposalResponseTask(ctx context.Context) (*NativeSourceProposalResponseTask, error) {
	if !request.sealedNativeSourceProposalResponse() {
		return nil, ErrNativeSourceFrameUnavailable
	}
	task, err := OwnNativeSourceProposalResponseTask(ctx, request.origin.state, request.Cursor.PlayerID)
	if err != nil {
		return nil, err
	}
	if !task.matchesCommand(request.Command) {
		return nil, ErrNativeSourceFrameUnavailable
	}
	return task, nil
}

func NewNativeSourceProposalResponseAdmission(request NativeParticipantProgressRequest, body NativeParticipantPolicyBody) (*NativeParticipantProgressAdmission, error) {
	if !request.sealedNativeSourceProposalResponse() {
		return nil, ErrNativeSourceFrameUnavailable
	}
	command := Command{SchemaVersion: CommandSchemaV1, ID: body.CommandID, IdempotencyKey: body.CommandID, ActorPlayerID: request.Cursor.PlayerID, Type: body.Type, Payload: body.Payload, AI: body.Work}
	if !reflect.DeepEqual(command, request.Command) {
		return nil, fmt.Errorf("native receiver response differs from original body/work")
	}
	return &NativeParticipantProgressAdmission{origin: request.origin, proposal: &command, disposition: NativeParticipantPolicyProposeBody}, nil
}

func admitNativeSourceAIProposalResponse(ctx context.Context, state State, command Command, r *rules.RuntimeRules, sources Sources) error {
	task, err := nativeSourceProposalResponseTask(state, command.ActorPlayerID, r)
	if err != nil {
		return err
	}
	if command.AI == nil || !task.matchesCommand(command) {
		return ErrNativeSourceFrameUnavailable
	}
	cursor, err := nativeParticipantCursorFor(state, command.ActorPlayerID, r)
	if err != nil || cursor == nil {
		return ErrNativeSourceFrameUnavailable
	}
	admitted, err := requestNativeParticipantBody(state, *cursor, nil, &command, sources, nativeParticipantExecute)
	if err != nil {
		return err
	}
	if admitted.proposal == nil || !reflect.DeepEqual(*admitted.proposal, command) {
		return ErrNativeSourceFrameUnavailable
	}
	return ctx.Err()
}
