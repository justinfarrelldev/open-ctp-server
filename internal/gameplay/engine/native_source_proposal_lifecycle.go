package engine

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const (
	NativeSourceEventProposalReady     NativeSourceEventKind = "new-proposal-ready"
	NativeSourceEventProposalShown     NativeSourceEventKind = "new-proposal"
	NativeSourceEventToggleInitiative  NativeSourceEventKind = "toggle-proposal-initiative"
	NativeSourceEventProposalRejected  NativeSourceEventKind = "reject-proposal"
	NativeSourceEventContinueDiplomacy NativeSourceEventKind = "continue-diplomacy"
)

// History of the exact ordinary body and its deferred source handoff. Pending
// means no continuation receipt yet, not that the proposal is still answerable.
type NativeNegotiationOffer struct {
	ProposalID     string                         `json:"proposal_id"`
	Generation     uint64                         `json:"generation,omitempty"`
	Terms          *nativeSourceOfferTerms        `json:"terms,omitempty"`
	ReadySerial    uint64                         `json:"ready_serial"`
	ShownSerial    uint64                         `json:"shown_serial"`
	Ready          bool                           `json:"ready"`
	Shown          bool                           `json:"shown"`
	Rejection      *NativeOfferRejection          `json:"rejection,omitempty"`
	ContinueSerial uint64                         `json:"continue_serial,omitempty"`
	Continued      *NativeSourceCallbackReference `json:"continued,omitempty"`
}

type NativeOfferRejection struct {
	ToggleSerial uint64                         `json:"toggle_serial"`
	RejectSerial uint64                         `json:"reject_serial"`
	Toggled      bool                           `json:"toggled"`
	Closed       *NativeSourceCallbackReference `json:"closed,omitempty"`
}

func (p *NativeOfferRejection) UnmarshalJSON(raw []byte) error {
	type plain NativeOfferRejection
	return decodeNativeGenesisObject(raw, (*plain)(p))
}

func (p *NativeNegotiationOffer) UnmarshalJSON(raw []byte) error {
	type plain NativeNegotiationOffer
	return decodeNativeGenesisObject(raw, (*plain)(p))
}

func nativeProposalLifecycleEvent(kind NativeSourceEventKind) bool {
	switch kind {
	case NativeSourceEventProposalReady, NativeSourceEventProposalShown, NativeSourceEventToggleInitiative, NativeSourceEventProposalRejected, NativeSourceEventContinueDiplomacy:
		return true
	}
	return false
}

func nativeNegotiationsFor(s State, actor string) *NativeSourceNegotiations {
	if row := nativeDiplomaticParticipantFor(&s, actor); row != nil && row.Negotiations != nil && row.Negotiations.Traversal != nil {
		return row.Negotiations
	}
	return nil
}

func (n *NativeSourceNegotiations) cycleForEvent(e NativeSourceEvent) *NativeNegotiationCycle {
	if n == nil || e.NegotiationIndex == nil || e.Actor != n.Callback.Actor || e.Turn != n.Callback.FrameTurn || e.PlayerRound != n.Callback.PlayerRound {
		return nil
	}
	for i := range n.Traversal.Cycles {
		c := &n.Traversal.Cycles[i]
		if c.PeerID == e.SubjectID && c.Index == *e.NegotiationIndex {
			return c
		}
	}
	return nil
}

func nativeProposalCycleByOffer(n *NativeSourceNegotiations, id string) *NativeNegotiationCycle {
	if n == nil || n.Traversal == nil || id == "" {
		return nil
	}
	var result *NativeNegotiationCycle
	for i := range n.Traversal.Cycles {
		c := &n.Traversal.Cycles[i]
		if c.Offer == nil || c.Offer.ProposalID != id {
			continue
		}
		if result != nil {
			return nil
		}
		result = c
	}
	return result
}

func validateNativeProposalLifecycleEvent(s State, e NativeSourceEvent) error {
	if _, c := nativeProposalLifecycleCycle(s, e); c == nil {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}

func nativeProposalLifecycleCycle(s State, e NativeSourceEvent) (*NativeSourceNegotiations, *NativeNegotiationCycle) {
	n := nativeNegotiationsFor(s, e.Actor)
	c := n.cycleForEvent(e)
	if c == nil || c.Offer == nil || c.Offer.Continued != nil || n.OutstandingProposals < 1 {
		return n, nil
	}
	var serial uint64
	switch e.Kind {
	case NativeSourceEventProposalReady:
		serial = c.Offer.ReadySerial
	case NativeSourceEventProposalShown:
		serial = c.Offer.ShownSerial
	case NativeSourceEventToggleInitiative:
		if c.Offer.Rejection != nil {
			serial = c.Offer.Rejection.ToggleSerial
		}
	case NativeSourceEventProposalRejected:
		if c.Offer.Rejection != nil {
			serial = c.Offer.Rejection.RejectSerial
		}
	case NativeSourceEventContinueDiplomacy:
		serial = c.Offer.ContinueSerial
	}
	if serial == 0 || e.Serial != serial {
		return n, nil
	}
	return n, c
}

func nativeSourceOfferParties(s State, actor, receiver string) (Player, Player, bool) {
	if s.DiplomaticProtocol == nil {
		return Player{}, Player{}, false
	}
	from, fromErr := nativeProtocolParty(s, actor)
	to, toErr := nativeProtocolParty(s, receiver)
	return from, to, fromErr == nil && toErr == nil && from.Controller == ControllerAI && (to.Controller == ControllerHuman || to.Controller == ControllerAI)
}

func nativeSourceRecipientSupportsTerms(receiver Player, terms nativeSourceOfferTerms) bool {
	return (receiver.Controller == ControllerHuman || receiver.Controller == ControllerAI) && terms.valid()
}

func nativeIssuedNegotiation(s State, actor, receiver, id string, generation uint64, terms nativeSourceOfferTerms) *DiplomaticNegotiation {
	from, to, ok := nativeSourceOfferParties(s, actor, receiver)
	if !ok || !nativeSourceRecipientSupportsTerms(to, terms) {
		return nil
	}
	expected, err := NativeDiplomaticProposalID(*from.NativeIndex, *to.NativeIndex, generation)
	if err != nil || expected != id {
		return nil
	}
	d := nativeDirection(s.DiplomaticProtocol, actor, receiver, false)
	if d == nil || d.Generation != generation || d.Latest == nil {
		return nil
	}
	p := d.Latest.Proposal
	if p.ID != id || p.ProtocolGeneration != generation || p.FromPlayerID != actor || p.ToPlayerID != receiver || !terms.matches(p) {
		return nil
	}
	return d.Latest
}

func (o NativeNegotiationOffer) generation() uint64 {
	if o.Terms == nil && o.Generation == 0 {
		return 1 // original implicit End Embargo record
	}
	return o.Generation
}

func (o NativeNegotiationOffer) terms() nativeSourceOfferTerms {
	if o.Terms != nil && o.Generation != 0 {
		return *o.Terms
	}
	if o.Terms == nil && o.Generation == 0 {
		return nativeEndEmbargoTerms
	}
	return nativeSourceOfferTerms{}
}

func (c NativeNegotiationCycle) liveOffer(s State, actor string) *DiplomaticNegotiation {
	if c.Offer == nil {
		return nil
	}
	o := c.Offer
	return nativeIssuedNegotiation(s, actor, c.PeerID, o.ProposalID, o.generation(), o.terms())
}

func validateNativeNegotiationOffer(s State, n *NativeSourceNegotiations, c NativeNegotiationCycle, generation uint64, live map[uint64]bool, r *rules.RuntimeRules) error {
	o := c.Offer
	p := s.NativeSourceTurn.Events
	receiver, known := playerByIDValue(s, c.PeerID)
	if o == nil || !known || !nativeSourceRecipientSupportsTerms(receiver, o.terms()) || (receiver.Controller == ControllerAI && o.Generation == 0) ||
		!nativeProposalNotificationsSupported(r) || o.ReadySerial <= c.ReactionSerial || o.ShownSerial != o.ReadySerial+1 || o.ShownSerial >= p.NextSerial || o.Shown && !o.Ready {
		return fmt.Errorf("invalid source proposal notification history")
	}
	negotiation := c.liveOffer(s, n.Callback.Actor)
	if o.Continued == nil && (negotiation == nil || negotiation.Proposal.CreatedTurn != n.Callback.FrameTurn) {
		return fmt.Errorf("source offer lost its live ordinary proposal")
	}
	previousSerial := o.ShownSerial
	if rejection := o.Rejection; rejection != nil {
		if !o.Shown || rejection.ToggleSerial <= o.ShownSerial || rejection.RejectSerial != rejection.ToggleSerial+1 || rejection.RejectSerial >= p.NextSerial || live[rejection.ToggleSerial] == rejection.Toggled {
			return fmt.Errorf("invalid source rejection chronology")
		}
		if rejection.Closed == nil {
			if o.ContinueSerial != 0 || o.Continued != nil || !live[rejection.RejectSerial] || !nativeReceiverRejected(negotiation, c.PeerID) || !nativeOfferEffectMatches(s, n, c) {
				return fmt.Errorf("source rejection lost receiver outcome or sender response")
			}
			return nil
		}
		closed := rejection.Closed
		want := *c.ReactionResult
		want.EventKind, want.Callback, want.CallbackOrdinal = NativeSourceEventProposalRejected, NativeSourceCallbackRejectProposal, len(nativeSourceRejectCallbacks)-1
		want.EventSerial, want.FrameGeneration = rejection.RejectSerial, closed.FrameGeneration
		if !rejection.Toggled || *closed != want || live[closed.EventSerial] || closed.FrameGeneration <= generation || closed.FrameGeneration > s.NativeSourceTurn.Generation || o.ContinueSerial == 0 {
			return fmt.Errorf("unbound final source rejection")
		}
		generation, previousSerial = closed.FrameGeneration, rejection.RejectSerial
	}
	if o.ContinueSerial == 0 {
		if o.Continued != nil || nativeReplyActor(negotiation) == "" || !o.Shown && negotiation.Stage != diplomaticAwaitReceiver || o.Shown && (p.Current != nil || p.Pause != "" || s.NativeSourceTurn.Stage != NativeSourceStageDispatch || p.SelectedActor != n.Callback.Actor) {
			return fmt.Errorf("invalid pending source offer")
		}
		return nil
	}
	if !o.Shown || o.ContinueSerial <= previousSerial || o.ContinueSerial >= p.NextSerial {
		return fmt.Errorf("source continuation lacks actual terminal outcome")
	}
	if post := o.Continued; post != nil {
		want := *c.ReactionResult
		want.EventKind, want.Callback, want.CallbackOrdinal = NativeSourceEventContinueDiplomacy, NativeSourceCallbackKind(NativeSourceEventContinueDiplomacy), 0
		want.EventSerial, want.FrameGeneration = o.ContinueSerial, post.FrameGeneration
		if *post != want || live[post.EventSerial] || post.FrameGeneration <= generation || post.FrameGeneration > s.NativeSourceTurn.Generation {
			return fmt.Errorf("unbound source continuation receipt")
		}
	} else if !live[o.ContinueSerial] || !nativeOfferTerminal(negotiation, n, c) || !nativeOfferEffectMatches(s, n, c) {
		return fmt.Errorf("terminal outcome lost its effect or queued continuation")
	}
	return nil
}

// Retain the first End Embargo reference for older pins. New attempts use
// directional receipts and never use this marker as response authority.
func validateNativeEndEmbargoOutcome(s State, row NativeDiplomaticParticipant, cursor *NativeParticipantCursor, r *rules.RuntimeRules) error {
	ref := row.EndEmbargoOutcome
	if ref == nil {
		return validateNoEndEmbargoOutcome(s, row, r)
	}
	for _, o := range row.SourceOfferHistory {
		if o.Terms == nativeEndEmbargoTerms && o.Continued == *ref {
			return nil // independently checked against the directional lineage
		}
	}
	if err := validateNativeSourceOfferContinuation(s, row, cursor, r, *ref); err != nil {
		return err
	}
	offer, ok := nativeLegacyEndEmbargoReceipt(s, row)
	if !ok {
		return fmt.Errorf("legacy End Embargo history lost its exact ordinary result")
	}
	if n := row.Negotiations; n != nil && n.Callback.ParticipantInvocation == ref.ParticipantInvocation {
		match := nativeProposalCycleByOffer(n, offer.ProposalID)
		if match == nil || match.Offer.Continued == nil || *match.Offer.Continued != *ref || (match.Offer.Rejection == nil) != (offer.Stage == diplomaticAccepted) {
			return fmt.Errorf("End Embargo history differs from live traversal")
		}
	}
	return nil
}

func validateNativeSourceOfferContinuation(s State, row NativeDiplomaticParticipant, cursor *NativeParticipantCursor, r *rules.RuntimeRules, ref NativeSourceCallbackReference) error {
	if r == nil || r.NativeFairMotivationsVersion != rules.NativeFairMotivationsVersion || cursor.SourceRound == nil || s.NativeDiplomacy == nil || s.NativeSourceTurn == nil || s.NativeSourceTurn.Events == nil || ref.Callback != NativeSourceCallbackKind(NativeSourceEventContinueDiplomacy) || ref.EventKind != NativeSourceEventContinueDiplomacy || ref.CallbackOrdinal != 0 || ref.MatchCycle != 0 || ref.FrameStage != NativeSourceStageCallback || ref.Actor != row.PlayerID || ref.EventActor != row.PlayerID || ref.SubjectID == "" || ref.NativeIdentityHash != cursor.NativeIdentityHash || ref.RulesHash != s.Rules.ContentHash || ref.ProgramHash != s.NativeDiplomacy.CatalogHash || ref.Version != rules.NativeSourceEventsVersion || ref.PlayerRound < 1 || ref.PlayerRound > *cursor.SourceRound || ref.FrameTurn < cursor.Genesis.Turn || ref.FrameTurn > s.Phase.Turn || ref.ParticipantInvocation == 0 || ref.ParticipantInvocation > cursor.Invocation || ref.FrameGeneration == 0 || ref.FrameGeneration > s.NativeSourceTurn.Generation || ref.EventSerial == 0 || ref.EventSerial >= s.NativeSourceTurn.Events.NextSerial {
		return fmt.Errorf("unbound source offer outcome history")
	}
	for _, event := range appendLiveProposalEvents(s.NativeSourceTurn.Events) {
		if event.Serial == ref.EventSerial {
			return fmt.Errorf("source offer outcome event is still live")
		}
	}
	return nil
}

func validateNoEndEmbargoOutcome(s State, row NativeDiplomaticParticipant, r *rules.RuntimeRules) error {
	if r == nil || r.NativeFairMotivationsVersion != rules.NativeFairMotivationsVersion || s.DiplomaticProtocol == nil {
		return nil
	}
	for _, dir := range s.DiplomaticProtocol.Directions {
		if dir.FromPlayerID != row.PlayerID || dir.Latest == nil || dir.Latest.Proposal.Kind != "request-end-embargo" || dir.Latest.Stage != diplomaticSenderRejected {
			continue
		}
		n := nativeIssuedNegotiation(s, row.PlayerID, dir.ToPlayerID, dir.Latest.Proposal.ID, dir.Generation, nativeEndEmbargoTerms)
		if n == nil || !nativeSenderRejected(n, row.PlayerID, n.Proposal.CreatedTurn) {
			continue
		}
		// After the sender's ordinary close, the only valid interval before
		// publication of the durable receipt is a live awaiting Continue.
		c := nativeProposalCycleByOffer(row.Negotiations, n.Proposal.ID)
		if c == nil || (!nativeChangedNegotiationTerminal(n, n.Proposal.CreatedTurn) && (c.Offer.Rejection == nil || c.Offer.Rejection.Closed == nil)) || c.Offer.ContinueSerial == 0 || c.Offer.Continued != nil {
			return fmt.Errorf("terminal source rejection lost timeout outcome")
		}
	}
	return nil
}

func appendLiveProposalEvents(p *NativeSourceEventFrontier) []NativeSourceEvent {
	if p.Current == nil {
		return p.Queue
	}
	return append([]NativeSourceEvent{*p.Current}, p.Queue...)
}

func nativeEndEmbargoEffectPresent(s State, sender, receiver string) bool {
	return s.DiplomaticProtocol != nil && nativeDirection(s.DiplomaticProtocol, receiver, sender, false) != nil && !nativeDiplomaticEmbargo(s, receiver, sender)
}

func nativeOfferAccepted(n *DiplomaticNegotiation, receiver string, turn int) bool {
	return n != nil && n.Stage == diplomaticAccepted && n.ResolvedTurn != nil && *n.ResolvedTurn == turn && n.ResponsePlayerID == receiver && n.ResponseAccept != nil && *n.ResponseAccept
}

func nativeOfferTerminal(negotiation *DiplomaticNegotiation, n *NativeSourceNegotiations, c NativeNegotiationCycle) bool {
	if c.Offer.Rejection != nil {
		return c.Offer.Rejection.Closed != nil && nativeSenderRejected(negotiation, n.Callback.Actor, n.Callback.FrameTurn)
	}
	return nativeOfferAccepted(negotiation, c.PeerID, n.Callback.FrameTurn) || nativeChangedNegotiationTerminal(negotiation, n.Callback.FrameTurn)
}

func nativeOfferEffectMatches(s State, n *NativeSourceNegotiations, c NativeNegotiationCycle) bool {
	sender := n.Callback.Actor
	terms := c.Offer.terms()
	if live := c.liveOffer(s, sender); nativeChangedNegotiationTerminal(live, n.Callback.FrameTurn) {
		// A rejected counter/threat enacts neither FIRST nor SECOND. Acceptance
		// is checked against the original FIRST effect below (not reversed parties).
		if !*live.ResponseAccept {
			return true
		}
	}
	if c.Offer.Rejection != nil {
		// The ordinary rejection body never enacts terms. In the embargo
		// case the existing embargo is also a prerequisite to the offer.
		return terms.valid() && (terms != nativeEndEmbargoTerms || nativeDiplomaticEmbargo(s, c.PeerID, sender))
	}
	switch terms {
	case nativeEndEmbargoTerms:
		return nativeEndEmbargoEffectPresent(s, sender, c.PeerID)
	case nativePeaceTerms:
		relation := relationForPlayers(s, sender, c.PeerID)
		if relation == nil || relation.Treaty != "peace" || playersAtWar(s, sender, c.PeerID) || s.DiplomaticProtocol == nil {
			return false
		}
		for _, p := range s.DiplomaticProtocol.Pacts {
			if p.Kind == "peace" && p.FromPlayerID == sender && p.ToPlayerID == c.PeerID && p.Generation == c.Offer.generation() && p.StartedTurn == n.Callback.FrameTurn && p.EndedTurn == nil {
				return true
			}
		}
		return false
	case nativeMapTerms:
		// Accepted is published by the ordinary response only after both
		// map transfers run. A transfer may disclose zero new tiles or units.
		return nativeOfferAccepted(c.liveOffer(s, sender), c.PeerID, n.Callback.FrameTurn) && nativeMapRecipient(&s, sender) != nil && nativeMapRecipient(&s, c.PeerID) != nil
	case nativeSourceOfferTerms{Kind: "ceasefire"}, nativeSourceOfferTerms{Kind: "trade"}, nativeSourceOfferTerms{Kind: "research-pact"}, nativeSourceOfferTerms{Kind: "alliance"}, nativeSourceOfferTerms{Kind: "military-pact"}:
		return NativeDiplomaticPactActive(s, sender, c.PeerID, terms.Kind)
	default:
		live := c.liveOffer(s, sender)
		return terms.valid() && (nativeOfferAccepted(live, c.PeerID, n.Callback.FrameTurn) || nativeChangedNegotiationTerminal(live, n.Callback.FrameTurn) && *live.ResponseAccept)
	}
}

// The contacted-human idle proof may ignore an exact closed notification, not
// a pending negotiation or an arbitrary terminal Latest. Active agreements
// still affect the independent war/cache checks.
func nativeSourceCompletedOfferTo(s State, receiver string, direction DiplomaticDirection) bool {
	if direction.ToPlayerID != receiver || direction.Latest == nil || len(direction.ActiveThreats) != 0 {
		return false
	}
	proposal := direction.Latest.Proposal
	if proposal.CreatedTurn >= s.Phase.Turn || proposal.ProtocolGeneration != direction.Generation {
		return false
	}
	row := nativeDiplomaticParticipantFor(&s, direction.FromPlayerID)
	if row == nil {
		return false
	}
	receipt := nativeSourceReceiptFor(*row, proposal.ID)
	if receipt == nil {
		legacy, ok := nativeLegacyEndEmbargoReceipt(s, *row)
		if !ok {
			return false
		}
		receipt = &legacy
	}
	if receipt.Continued.Actor != direction.FromPlayerID || receipt.Continued.SubjectID != receiver || !receipt.matches(direction.Latest) {
		return false
	}
	// While present, the original traversal must have released. Later Begin
	// retires it without changing the terminal receipt of this generation.
	n := nativeNegotiationsFor(s, direction.FromPlayerID)
	if n == nil || n.Callback.FrameTurn > proposal.CreatedTurn {
		return true
	}
	c := nativeProposalCycleByOffer(n, proposal.ID)
	return c != nil && c.PeerID == receiver && c.Offer.Continued != nil && *c.Offer.Continued == receipt.Continued && n.Traversal.Complete && n.Traversal.Released != nil
}

// NativeSourceProposalWaiting is owner-scoped planner data. It cannot admit
// a response or stand in for a source callback.
func NativeSourceProposalWaiting(s State, actor string) bool {
	if actor == "" || actor != nativeSourceActiveProposalSender(s) {
		return false
	}
	return NativeDiplomaticReplyActor(s) != ""
}

// The actual Shown callback opens the sole receiver response window. Queued
// work stays at the frontier; it is not evidence of initiative or visibility.
func nativeSourceResponseCycle(s State, sender string) (*NativeSourceNegotiations, *NativeNegotiationCycle) {
	h := s.NativeSourceTurn
	if h == nil || h.Events == nil || h.Events.SelectedActor != sender || h.Stage != NativeSourceStageDispatch || h.Events.Current != nil || h.Events.Pause != "" {
		return nil, nil
	}
	n := nativeNegotiationsFor(s, sender)
	if n == nil || n.Traversal == nil || n.OutstandingProposals < 1 || n.Callback.FrameTurn != s.Phase.Turn {
		return n, nil
	}
	var result *NativeNegotiationCycle
	for i := range n.Traversal.Cycles {
		c := &n.Traversal.Cycles[i]
		if !c.awaitingSourceResponse() {
			continue
		}
		latest := c.liveOffer(s, sender)
		if result != nil || latest == nil || nativeReplyActor(latest) == "" || latest.Proposal.CreatedTurn != n.Callback.FrameTurn {
			return n, nil
		}
		result = c
	}
	return n, result
}

func (c *NativeNegotiationCycle) awaitingSourceResponse() bool {
	o := c.Offer
	return c.ReactionResult != nil && o != nil && o.Ready && o.Shown && o.Rejection == nil && o.ContinueSerial == 0 && o.Continued == nil
}

// Locked replay is a selected country dispatch, never an open planning window.
func nativeDiplomaticDispatchPhase(s State) bool {
	switch s.Phase.Mode {
	case turns.ModeSequential, turns.ModeLongTurn:
		return !s.Phase.ResolutionLocked
	case turns.ModeHybrid:
		if s.Policy.Stage == turns.StageConflict {
			return !s.Phase.ResolutionLocked
		}
		fallthrough
	case turns.ModeSimultaneous:
		return s.Phase.ResolutionLocked && s.Policy.Stage == turns.StageSourceReplay
	}
	return false
}

func nativeSourceActiveProposalSender(s State) string {
	if s.Terminal.Ended || s.NativeSourcePreflight || !nativeDiplomaticDispatchPhase(s) || s.NativeSourceTurn == nil || s.NativeSourceTurn.Events == nil || s.NativeSourceTurn.Stage != NativeSourceStageDispatch {
		return ""
	}
	sender := s.NativeSourceTurn.Events.SelectedActor
	if s.Phase.ActivePlayerIndex < 0 || s.Phase.ActivePlayerIndex >= len(s.Phase.ActivePlayerOrder) || s.Phase.ActivePlayerOrder[s.Phase.ActivePlayerIndex] != sender {
		return ""
	}
	return sender
}

// The authenticated receiver of an exact, visible source offer can submit off
// turn. This is timing only; an AI body also needs locked source admission.
func AllowsNativeSourceProposalResponse(s State, actor, kind string, raw json.RawMessage) bool {
	sender := nativeSourceActiveProposalSender(s)
	if sender == "" {
		return false
	}
	_, c := nativeSourceResponseCycle(s, sender)
	if c == nil {
		return nativeReplyAllowed(nativeOrdinaryInbox(s), actor, kind, raw)
	}
	return nativeReplyAllowed(c.liveOffer(s, sender), actor, kind, raw)
}

func finishNativeSourceProposalBody(state *State, admitted *NativeParticipantProgressAdmission, eventType string, sources Sources) error {
	scope := admitted.origin.scope
	if eventType != EventAgreementProposed || scope.Command.Type != CommandProposeAgreement || scope.SourceCallback == nil || sources.nativeSourceSession == nil || sources.context == nil {
		return ErrNativeSourceFrameUnavailable
	}
	task := admitted.sourceOffer
	if task == nil || task.Reject {
		return ErrNativeSourceFrameUnavailable
	}
	ref := *scope.SourceCallback
	s := *sources.nativeSourceSession
	s.state, s.processing = state, true
	if err := ValidateNativeSourceCallbackReference(*state, ref, NativeSourceCallbackNewProposal, s.actor); err != nil {
		return err
	}
	n := nativeNegotiationsFor(*state, s.actor)
	c := n.cycleForEvent(*state.NativeSourceTurn.Events.Current)
	terms := task.terms()
	offer := nativeIssuedNegotiation(*state, s.actor, ref.SubjectID, task.ProposalID, task.Generation, terms)
	if c == nil || c.ReactionSerial != ref.EventSerial || c.MotivationResult == nil && task.Kind != "request-withdraw-troops" || c.ReactionResult != nil || task.ReceiverID != ref.SubjectID || c.Offer != nil || offer == nil || offer.Stage != diplomaticAwaitReceiver || offer.Proposal.CreatedTurn != ref.FrameTurn {
		return ErrNativeSourceFrameUnavailable
	}
	if task.legacyEndEmbargo != nil {
		// Captured before the ordinary body superseded generation one.
		row := nativeDiplomaticParticipantFor(state, s.actor)
		row.SourceOfferHistory = append(row.SourceOfferHistory, *task.legacyEndEmbargo)
	}
	serial := state.NativeSourceTurn.Events.NextSerial
	c.Offer = &NativeNegotiationOffer{ProposalID: task.ProposalID, Generation: task.Generation, Terms: &terms, ReadySerial: serial, ShownSerial: serial + 1}
	c.ReactionResult = &ref
	if err := s.insertBatch(nativeSourceTail, []NativeSourceEvent{
		{Kind: NativeSourceEventProposalReady, Actor: s.actor, SubjectID: c.PeerID, NegotiationIndex: copyMapValue(&c.Index)},
		{Kind: NativeSourceEventProposalShown, Actor: s.actor, SubjectID: c.PeerID, NegotiationIndex: copyMapValue(&c.Index)},
	}); err != nil {
		return err
	}
	if err := s.finishCurrentSourceEvent(); err != nil {
		return err
	}
	return s.drainNativeProposalNotifications()
}

// An admitted body can publish already-enqueued notifications, but may not
// authorize a second ordinary body. Always take the real queue head; stop at
// a response window or an unresolved/body boundary without moving later work.
func (s *nativeSourceResolutionSession) drainNativeProposalNotifications() error {
	for {
		n := nativeNegotiationsFor(*s.state, s.actor)
		p := s.state.NativeSourceTurn.Events
		if n == nil || p.Current != nil || p.Pause != "" || len(p.Queue) == 0 || NativeSourceProposalWaiting(*s.state, s.actor) {
			return nil
		}
		unshown := false
		for _, c := range n.Traversal.Cycles {
			unshown = unshown || c.Offer != nil && !c.Offer.Shown
		}
		if !unshown {
			return nil
		}
		head := p.Queue[0]
		if head.Actor != s.actor {
			return nil
		}
		var run func() error
		switch head.Kind {
		case NativeSourceEventAIFinishBegin:
			run = s.runGovernorFinishEvent
		case NativeSourceEventFearMotivation, NativeSourceEventDesireMotivation, NativeSourceEventReactionMotivation:
			run = s.finishNativeNegotiationEvent
		case NativeSourceEventProposalReady, NativeSourceEventProposalShown, NativeSourceEventToggleInitiative, NativeSourceEventContinueDiplomacy:
			run = s.runNativeProposalLifecycleEvent
		default:
			return nil
		}
		before := s.state.NativeSourceTurn
		if err := beginNativeSourceEvent(s.state, s); err != nil {
			return err
		}
		if nativeNegotiationEvent(head.Kind) {
			current := *s.state.NativeSourceTurn.Events.Current
			if task, err := nativeSourceProposalTaskForEvent(s.ctx, *s.state, current, s.runtime); err != nil || task != nil {
				// Negotiation entry changes only the owned header. Restore the same
				// head for the regular sender dispatcher to arbitrate and admit.
				s.state.NativeSourceTurn = before
				return s.pollContext()
			}
		}
		if err := run(); err != nil {
			return err
		}
	}
}

func (s *nativeSourceResolutionSession) runNativeProposalLifecycleEvent() error {
	current := s.state.NativeSourceTurn.Events.Current
	if !s.processing || current == nil || current.Actor != s.actor {
		return ErrNativeSourceFrameUnavailable
	}
	n, c := nativeProposalLifecycleCycle(*s.state, *current)
	if c == nil {
		return ErrNativeSourceFrameUnavailable
	}
	ref, err := CurrentNativeSourceCallbackReference(*s.state, s.actor, NativeSourceCallbackKind(current.Kind))
	if err != nil {
		return err
	}
	o := c.Offer
	switch current.Kind {
	case NativeSourceEventProposalReady:
		if o.Ready || o.Shown || o.ReadySerial != current.Serial {
			return ErrNativeSourceFrameUnavailable
		}
		o.Ready = true
	case NativeSourceEventProposalShown:
		if !o.Ready || o.Shown || o.ShownSerial != current.Serial {
			return ErrNativeSourceFrameUnavailable
		}
		o.Shown = true
	case NativeSourceEventToggleInitiative:
		if !o.Shown || o.Rejection == nil || o.Rejection.Toggled || o.Rejection.ToggleSerial != current.Serial || !nativeReceiverRejected(c.liveOffer(*s.state, s.actor), c.PeerID) {
			return ErrNativeSourceFrameUnavailable
		}
		o.Rejection.Toggled = true
	case NativeSourceEventContinueDiplomacy:
		terminal := c.liveOffer(*s.state, s.actor)
		if !o.Shown || o.ContinueSerial != current.Serial || o.Continued != nil || !nativeOfferTerminal(terminal, n, *c) || !nativeOfferEffectMatches(*s.state, n, *c) {
			return ErrNativeSourceFrameUnavailable
		}
		row := nativeDiplomaticParticipantFor(s.state, s.actor)
		if nativeSourceReceiptFor(*row, o.ProposalID) != nil {
			return ErrNativeSourceFrameUnavailable
		}
		// Insertion validates the still-live Continue. Queue its successor
		// before publishing the receipt that marks this callback consumed.
		end := int(c.Index) == len(row.BeginCaches.Motivations)
		stop := end || terminal.ResponseAccept == nil || !*terminal.ResponseAccept
		if !stop {
			if err := s.chooseNativeProposal(c.PeerID, c.Index+1); err != nil {
				return err
			}
		}
		if o.terms() == nativeEndEmbargoTerms && row.EndEmbargoOutcome == nil {
			row.EndEmbargoOutcome = &ref
		}
		o.Continued = &ref
		row.SourceOfferHistory = append(row.SourceOfferHistory, nativeSourceOfferReceipt{ProposalID: o.ProposalID, Generation: o.generation(), Terms: o.terms(), Stage: terminal.Stage, Continued: ref})
		n.OutstandingProposals--
		if stop {
			// ContinueDiplomacy advances the stored iterator but does not
			// call ChooseNewProposal after the receiver's real REJECT.
			peer, known := playerByIDValue(*s.state, c.PeerID)
			if !known || peer.NativeIndex == nil || *peer.NativeIndex < 1 || *peer.NativeIndex >= rules.OriginalMaxPlayers {
				return ErrNativeSourceFrameUnavailable
			}
			next := c.Index + 1
			row.BeginCaches.LastMotivation[*peer.NativeIndex] = nil
			if int(next) < len(row.BeginCaches.Motivations) {
				row.BeginCaches.LastMotivation[*peer.NativeIndex] = &next
			}
			s.finishNativeNegotiationTraversal(n, ref)
		}
	default:
		return ErrNativeSourceFrameUnavailable
	}
	return s.finishCurrentSourceEvent()
}

func applyNativeSourceProposalResponse(ctx context.Context, state State, command Command, r *rules.RuntimeRules, sources Sources) (State, []Event, Result, error) {
	if !AllowsNativeSourceProposalResponse(state, command.ActorPlayerID, command.Type, command.Payload) {
		return State{}, nil, Result{}, ErrNativeSourceFrameUnavailable
	}
	receiver, _ := playerByIDValue(state, command.ActorPlayerID) // Already joined to the live offer.
	if receiver.Controller == ControllerAI {
		if err := admitNativeSourceAIProposalResponse(ctx, state, command, r, sources); err != nil {
			return State{}, nil, Result{}, err
		}
	} else if command.AI != nil {
		return State{}, nil, Result{}, ErrNativeSourceFrameUnavailable
	}
	sender := state.NativeSourceTurn.Events.SelectedActor
	n, c := nativeSourceResponseCycle(state, sender)
	// No new player Begin or event is minted by an off-turn response. Bind
	// clocked ordinary effects to the actual selected-player source window.
	var replyDate *NativeSourceWarDate
	if c != nil {
		replyDate = &NativeSourceWarDate{SelectedActor: sender, Round: n.Callback.PlayerRound, EventSerial: c.Offer.ShownSerial, FrameGeneration: state.NativeSourceTurn.Generation, Revision: state.Revision, Sequence: state.EventSequence}
	} else if row := nativeDiplomaticParticipantFor(&state, sender); row != nil && row.BeginCaches != nil && row.BeginCaches.LastReset != nil {
		ref := row.BeginCaches.LastReset
		if ref.FrameTurn == state.Phase.Turn {
			replyDate = &NativeSourceWarDate{SelectedActor: sender, Round: ref.PlayerRound, EventSerial: ref.EventSerial, FrameGeneration: state.NativeSourceTurn.Generation, Revision: state.Revision, Sequence: state.EventSequence}
		}
	}
	inbox := nativeOrdinaryInbox(state)
	initialStage := ""
	if inbox != nil {
		initialStage = inbox.Stage
	}
	if state.AIObservationTrace == nil {
		state.AIObservationTrace = &aiObservationTrace{}
	}
	state.AIObservationTrace.nativeReplyDate = replyDate
	event, payload, err := applyNativeDiplomacyCommand(&state, command)
	state.AIObservationTrace.nativeReplyDate = nil
	if err != nil {
		return State{}, nil, Result{}, err
	}
	if c == nil {
		if replyDate != nil && inbox != nil {
			_, outcome := nativeNegotiation(state.DiplomaticProtocol, inbox.Proposal.ID)
			if outcome != nil && outcome.ResponseAccept != nil {
				if *outcome.ResponseAccept {
					err = logNativeNegotiatedRegard(ctx, &state, outcome.Proposal, replyDate.Round, -1, r)
				} else if outcome.Stage != diplomaticSenderRejected || initialStage != diplomaticReceiverRejected {
					err = logSourceOfferRejection(ctx, &state, outcome.Proposal.FromPlayerID, outcome.Proposal.ToPlayerID, replyDate.Round, nativeSourceOfferTerms{Kind: outcome.Proposal.Kind}, r)
				}
				if err != nil {
					return State{}, nil, Result{}, err
				}
			}
		}
		return finalizeApply(state, command, event, payload, nil, sources)
	}
	// A physical term (war/route removal) may replace the trial graph. Bind
	// continuation to the post-body cycle, not the previous graph's pointer.
	n = nativeNegotiationsFor(state, sender)
	if n == nil {
		return State{}, nil, Result{}, ErrNativeSourceFrameUnavailable
	}
	c = nativeProposalCycleByOffer(n, c.Offer.ProposalID)
	if c == nil {
		return State{}, nil, Result{}, ErrNativeSourceFrameUnavailable
	}
	outcome := c.liveOffer(state, sender)
	if outcome == nil {
		return State{}, nil, Result{}, ErrNativeSourceFrameUnavailable
	}
	if outcome.Stage == diplomaticReceiverRejected && r.NativeFairMotivationsVersion == rules.NativeFairMotivationsVersion {
		program, err := r.NativeController.Program()
		if err != nil {
			return State{}, nil, Result{}, err
		}
		reaction := NativeSourceProposalResponseTask{ReceiverID: sender}
		if nativeFairNegotiationReply(state, outcome, &reaction, program) && reaction.Action == CommandThreatenAgreement {
			return finalizeApply(state, command, event, payload, nil, sources)
		}
	}
	if outcome.Stage == diplomaticAwaitSender || outcome.Stage == diplomaticThreatPending {
		return finalizeApply(state, command, event, payload, nil, sources)
	}
	changed := nativeChangedNegotiationTerminal(outcome, state.Phase.Turn)
	accepted := nativeOfferAccepted(outcome, c.PeerID, state.Phase.Turn) || changed && *outcome.ResponseAccept
	if accepted {
		if !nativeOfferEffectMatches(state, n, *c) {
			return State{}, nil, Result{}, fmt.Errorf("ordinary acceptance did not produce the admitted source terms")
		}
		age := nativeSourceAcceptedRecipeAge(nativeDiplomaticParticipantFor(&state, sender).SourceOfferHistory, c.PeerID, c.Offer.terms(), int64(n.Callback.PlayerRound))
		if age == nil {
			return State{}, nil, Result{}, ErrNativeSourceFrameUnavailable
		}
		if err := logNativeNegotiatedRegard(ctx, &state, outcome.Proposal, n.Callback.PlayerRound, *age, r); err != nil {
			return State{}, nil, Result{}, err
		}
	} else if !changed && (!nativeReceiverRejected(outcome, c.PeerID) || (c.Offer.terms() == nativeEndEmbargoTerms && !nativeDiplomaticEmbargo(state, c.PeerID, sender))) {
		return State{}, nil, Result{}, ErrNativeSourceFrameUnavailable
	}
	// Enqueue the actual response callbacks on the sender's TAIL. The
	// off-turn receiver body neither selects the actor nor runs a new Begin.
	s := nativeSourceResolutionSession{state: &state, runtime: r, ctx: ctx, purpose: nativeParticipantExecute, actor: sender, processing: true}
	if changed && !accepted {
		if err := logSourceOfferRejection(ctx, &state, sender, c.PeerID, n.Callback.PlayerRound, c.Offer.terms(), r); err != nil {
			return State{}, nil, Result{}, err
		}
	}
	if accepted || changed {
		err = s.enqueueNativeProposalContinuation(c)
	} else {
		serial := state.NativeSourceTurn.Events.NextSerial
		c.Offer.Rejection = &NativeOfferRejection{ToggleSerial: serial, RejectSerial: serial + 1}
		err = s.insertBatch(nativeSourceTail, []NativeSourceEvent{s.nativeOfferEvent(c, NativeSourceEventToggleInitiative), s.nativeOfferEvent(c, NativeSourceEventProposalRejected)})
	}
	if err != nil {
		return State{}, nil, Result{}, err
	}
	if err := s.drainNativeProposalNotifications(); err != nil {
		return State{}, nil, Result{}, err
	}
	return finalizeApply(state, command, event, payload, nil, sources)
}

func (s *nativeSourceResolutionSession) nativeOfferEvent(c *NativeNegotiationCycle, kind NativeSourceEventKind) NativeSourceEvent {
	return NativeSourceEvent{Kind: kind, Actor: s.actor, SubjectID: c.PeerID, NegotiationIndex: copyMapValue(&c.Index)}
}

func (s *nativeSourceResolutionSession) enqueueNativeProposalContinuation(c *NativeNegotiationCycle) error {
	c.Offer.ContinueSerial = s.state.NativeSourceTurn.Events.NextSerial
	return s.insert(nativeSourceTail, s.nativeOfferEvent(c, NativeSourceEventContinueDiplomacy))
}
