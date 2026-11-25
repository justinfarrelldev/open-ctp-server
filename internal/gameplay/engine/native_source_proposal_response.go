package engine

import (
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
	ProposalID, ReceiverID  string
	Generation, ShownSerial uint64
	Accept                  bool
}

// NativeSourceAIProposalRecipient is a scheduling hint for the sole published
// response window. An unresolved response still holds the sender's frontier.
func NativeSourceAIProposalRecipient(s State) string {
	if _, c := nativeSourceAIProposalWindow(s); c != nil {
		return c.PeerID
	}
	return ""
}

func nativeSourceAIProposalWindow(s State) (string, *NativeNegotiationCycle) {
	sender := nativeSourceActiveProposalSender(s)
	if sender != "" {
		_, c := nativeSourceResponseCycle(s, sender)
		if c != nil && c.Offer.Generation != 0 && c.Offer.terms() == nativeEndEmbargoTerms {
			if p, ok := playerByIDValue(s, c.PeerID); ok && p.Controller == ControllerAI {
				return sender, c
			}
		}
	}
	return "", nil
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
	sender, c := nativeSourceAIProposalWindow(s)
	if c == nil || c.PeerID != actor || r == nil || r.NativeController == nil ||
		r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || r.NativeDiplomaticTermsVersion != rules.NativeDiplomaticTermsVersion ||
		!nativeProposalNotificationsSupported(r) {
		return nil, ErrNativeSourceFrameUnavailable
	}
	program, err := r.NativeController.Program()
	if err != nil {
		return nil, err
	}
	accept, known := nativeSourceEndEmbargoReply(s, sender, actor, program)
	if !known {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	return &NativeSourceProposalResponseTask{ProposalID: c.Offer.ProposalID, ReceiverID: actor, Generation: c.Offer.generation(), ShownSerial: c.Offer.ShownSerial, Accept: accept}, nil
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
	first, firstOK := program.Record("DiplomacyProposal", nativeEndEmbargoRecord)
	second, secondOK := program.Record("DiplomacyProposal", "PROPOSAL_NONE")
	if !firstOK || !secondOK || len(first.Record.FieldsByKey("Category")) != 1 || first.Record.FirstValue("Category") != "Request" ||
		second.Record.FirstValue("Type") != "NONE" || len(second.Record.FieldsByKey("Category")) != 0 {
		return false, false
	}
	policy, err := program.Diplomacy(peer.PolicyID)
	if err != nil {
		return false, false
	}
	elem, ok := nativeSourceProposalElement(program, policy, nativeEndEmbargoRecord)
	if !ok {
		return false, false
	}
	// Response.priority is signed16. The C++ getters leave the destination
	// untouched for an absent field: missing is not known zero.
	a, aErr := strconv.ParseInt(elem.FirstValue("AcceptPriority"), 10, 16)
	b, bErr := strconv.ParseInt(elem.FirstValue("RejectPriority"), 10, 16)
	if aErr != nil || bErr != nil {
		return false, false
	}
	return nativeSourceEndEmbargoResponseWinner(a, b)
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

func (task NativeSourceProposalResponseTask) CommandID() string {
	return fmt.Sprintf("native-proposal-response:%s:%d", task.ProposalID, task.ShownSerial)
}

func (task NativeSourceProposalResponseTask) matchesCommand(command Command) bool {
	var response respondAgreementPayload
	id := task.CommandID()
	return command.ID == id && command.IdempotencyKey == id && command.ActorPlayerID == task.ReceiverID && command.Type == CommandRespondAgreement &&
		decodeDiplomaticRequiredObject(command.Payload, map[string]any{"proposal_id": &response.ProposalID, "accept": &response.Accept}) == nil &&
		response.ProposalID == task.ProposalID && response.Accept == task.Accept
}

func (request NativeParticipantProgressRequest) sealedNativeSourceProposalResponse() bool {
	if request.origin == nil || request.origin.scope.Command.Type != CommandRespondAgreement || request.origin.purpose != nativeParticipantExecute || request.SourceCallback != nil || request.Command.AI == nil {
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
