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

// RejectResponseEvent.cpp: city threats require request-city or withdrawal;
// the allied invasion threat requires Peace and an actual sender alliance.
// In their absence NoThreat(50) beats the released advisory SLIC reject(10).
func nativeSourceNoThreatReject(state State, sender string, terms nativeSourceOfferTerms) bool {
	if !terms.valid() || state.DiplomaticProtocol == nil {
		return false
	}
	if terms == nativePeaceTerms {
		for _, pact := range state.DiplomaticProtocol.Pacts {
			if pact.Kind == "alliance" && pact.EndedTurn == nil && (pact.A == sender || pact.B == sender) {
				return false
			}
		}
	}
	return true
}

// Run the actual PRIMARY and independently submit ordinary rejection under CAS.
func nativeSourceRejectTask(state State, e NativeSourceEvent, r *rules.RuntimeRules) (*NativeSourceProposalTask, error) {
	_, c := nativeProposalLifecycleCycle(state, e)
	if c == nil || e.Kind != NativeSourceEventProposalRejected {
		return nil, ErrNativeSourceFrameUnavailable
	}
	o := c.Offer
	if !o.Shown || o.Rejection == nil || !o.Rejection.Toggled || o.Rejection.Closed != nil || o.ContinueSerial != 0 || !nativeProposalNotificationsSupported(r) || !nativeReceiverRejected(c.liveOffer(state, e.Actor), c.PeerID) || r.NativeFairMotivationsVersion != rules.NativeFairMotivationsVersion && !nativeSourceNoThreatReject(state, e.Actor, o.terms()) {
		return nil, ErrNativeSourceFrameUnavailable
	}
	terms := o.terms()
	return &NativeSourceProposalTask{ProposalID: o.ProposalID, ReceiverID: c.PeerID, Kind: terms.Kind, SecondKind: terms.SecondKind, Gold: terms.Gold, Pollution: terms.Pollution, AdvanceID: terms.AdvanceID, Generation: o.generation(), Reject: true}, nil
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
	task := a.sourceOffer
	if task == nil || !task.Reject || task.ProposalID != payload.ProposalID {
		return ErrNativeSourceFrameUnavailable
	}
	ref := *scope.SourceCallback
	s := *sources.nativeSourceSession
	s.state, s.processing = state, true
	if err := ValidateNativeSourceCallbackReference(*state, ref, NativeSourceCallbackRejectProposal, s.actor); err != nil {
		return err
	}
	n, c := nativeProposalLifecycleCycle(*state, *state.NativeSourceTurn.Events.Current)
	if c == nil || c.PeerID != task.ReceiverID || c.Offer.generation() != task.Generation || c.Offer.terms() != task.terms() || c.Offer.Rejection == nil || !c.Offer.Rejection.Toggled || c.Offer.Rejection.Closed != nil || c.Offer.ProposalID != payload.ProposalID || !nativeSenderRejected(c.liveOffer(*state, s.actor), s.actor, state.Phase.Turn) || !nativeOfferEffectMatches(*state, n, *c) {
		return ErrNativeSourceFrameUnavailable
	}
	if err := logSourceOfferRejection(s.ctx, state, s.actor, c.PeerID, ref.PlayerRound, c.Offer.terms(), s.runtime); err != nil {
		return err
	}
	c.Offer.Rejection.Closed = &ref
	if err := s.enqueueNativeProposalContinuation(c); err != nil {
		return err
	}
	if err := s.finishCurrentSourceEvent(); err != nil {
		return err
	}
	return s.drainNativeProposalNotifications()
}

func logSourceOfferRejection(ctx context.Context, state *State, sender, receiver string, round int32, terms nativeSourceOfferTerms, r *rules.RuntimeRules) error {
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
	elem, ok := nativeSourceProposalElement(program, policy, nativeSourceOfferTermRecord(terms.Kind))
	if (!ok || elem.FirstValue("ViolationRegardCost") == "") && r.NativeFairMotivationsVersion == rules.NativeFairMotivationsVersion {
		return ctx.Err()
	} // no penalty configured for this proposal
	if !ok {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	cost, err := strconv.ParseInt(elem.FirstValue("ViolationRegardCost"), 10, 32)
	if err != nil {
		return err
	}
	// Diplomat::AddRejection uses the sender's own FIRST-term cost divided
	// by three. At zero it still records the source's nonpositive event.
	if delta := cost / 3; delta <= 0 {
		row.Core, err = diplomacy.LogParticipantRegard(ctx, row.Core, receiver, diplomacy.RegardDiplomacy, int64(round), delta, -1, sourceOfferRegardExplanation(true, delta))
	}
	return err
}
