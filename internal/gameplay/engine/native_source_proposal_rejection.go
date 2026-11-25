package engine

import (
	"context"
	"strconv"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

var nativeSourceRejectCallbacks = [...]NativeSourceCallbackKind{
	"Reject:Default_ThreatResponseEvent", // released SLIC pre
	"ThreatenAttackCity_RejectResponseEvent", "ThreatenAlliedInvasion_RejectResponseEvent", "NoThreat_RejectResponseEvent",
	NativeSourceCallbackRejectProposal,
}

// RejectResponseEvent.cpp: both threat recipes filter out an end-embargo
// request before reading military/private facts. NoThreat(50) wins over the
// released advisory SLIC reject(10). The caller runs the actual PRIMARY and
// independently submits the sender's ordinary rejection under work CAS.
func nativeSourceRejectTask(state State, e NativeSourceEvent, r *rules.RuntimeRules) (*NativeSourceProposalTask, error) {
	if err := validateNativeProposalLifecycleEvent(state, e); err != nil {
		return nil, err
	}
	_, c := nativeProposalCycle(state, e.Actor)
	o := c.Offer
	if e.Kind != NativeSourceEventProposalRejected || !o.Shown || o.Rejection == nil || !o.Rejection.Toggled || o.Rejection.Closed != nil || o.ContinueSerial != 0 || !nativeHumanProposalNotificationsSupported(r) || !nativeReceiverRejected(nativeIssuedNegotiation(state, e.Actor, c.PeerID, o.ProposalID), c.PeerID) {
		return nil, ErrNativeSourceFrameUnavailable
	}
	return &NativeSourceProposalTask{ProposalID: o.ProposalID, ReceiverID: c.PeerID, Kind: "request-end-embargo", Reject: true}, nil
}

func nativeReceiverRejected(n *DiplomaticNegotiation, receiver string) bool {
	return n != nil && n.Stage == diplomaticReceiverRejected && n.ResponsePlayerID == receiver && n.ResponseAccept != nil && !*n.ResponseAccept && n.ResolvedTurn == nil
}

func nativeSenderRejected(n *DiplomaticNegotiation, sender string, turn int) bool {
	return n != nil && n.Stage == diplomaticSenderRejected && n.ResponsePlayerID == sender && n.ResponseAccept != nil && !*n.ResponseAccept && n.ResolvedTurn != nil && *n.ResolvedTurn == turn
}

func finishNativeSourceRejectionBody(state *State, a *NativeParticipantProgressAdmission, eventType string, sources Sources) error {
	scope := a.origin.scope
	if eventType != EventAgreementResponded || scope.Command.Type != CommandRespondAgreement || scope.SourceCallback == nil || sources.nativeSourceSession == nil || sources.context == nil {
		return ErrNativeSourceFrameUnavailable
	}
	var payload respondAgreementPayload
	if err := decodeDiplomaticRequiredObject(scope.Command.Payload, map[string]any{"proposal_id": &payload.ProposalID, "accept": &payload.Accept}); err != nil || payload.Accept {
		return ErrNativeSourceFrameUnavailable
	}
	ref := *scope.SourceCallback
	s := *sources.nativeSourceSession
	s.state, s.processing = state, true
	if err := ValidateNativeSourceCallbackReference(*state, ref, NativeSourceCallbackRejectProposal, s.actor); err != nil {
		return err
	}
	n, c := nativeProposalCycle(*state, s.actor)
	if c == nil || n.OutstandingProposals != 1 || c.PeerID != ref.SubjectID || c.Offer == nil || c.Offer.Rejection == nil || !c.Offer.Rejection.Toggled || c.Offer.Rejection.Closed != nil || c.Offer.Rejection.RejectSerial != ref.EventSerial || c.Offer.ProposalID != payload.ProposalID || !nativeSenderRejected(nativeIssuedNegotiation(*state, s.actor, c.PeerID, payload.ProposalID), s.actor, state.Phase.Turn) || !nativeDiplomaticEmbargo(*state, c.PeerID, s.actor) {
		return ErrNativeSourceFrameUnavailable
	}
	if err := logSourceEndEmbargoRejection(s.ctx, state, s.actor, c.PeerID, ref.PlayerRound, s.runtime); err != nil {
		return err
	}
	c.Offer.Rejection.Closed = &ref
	if err := s.enqueueNativeProposalContinuation(c); err != nil {
		return err
	}
	return s.finishCurrentSourceEvent()
}

func logSourceEndEmbargoRejection(ctx context.Context, state *State, sender, receiver string, round int32, r *rules.RuntimeRules) error {
	row := nativeDiplomaticParticipantFor(state, sender)
	if row == nil {
		return ErrNativeDiplomaticParticipantUnavailable
	}
	peer := diplomacy.ParticipantPeerFor(&row.Core, receiver)
	if peer == nil {
		return ErrNativeDiplomaticParticipantUnavailable
	}
	program, err := r.NativeController.Program()
	if err != nil {
		return err
	}
	policy, err := program.Diplomacy(peer.PolicyID)
	if err != nil {
		return err
	}
	for _, e := range policy.Elements("ProposalElement") {
		if e.FirstValue("Proposal") != nativeEndEmbargoRecord {
			continue
		}
		cost, err := strconv.ParseInt(e.FirstValue("ViolationRegardCost"), 10, 32)
		if err != nil {
			return err
		}
		// Diplomat::AddRejection uses the sender's own cost divided by
		// three. At zero it still records the source's nonpositive event.
		if delta := cost / 3; delta <= 0 {
			row.Core, err = diplomacy.LogParticipantRegard(ctx, row.Core, receiver, diplomacy.RegardDiplomacy, int64(round), delta, -1, sourceOfferRegardExplanation(true, delta))
		}
		return err
	}
	return ErrNativeSourceTurnCallbacksUnavailable
}
