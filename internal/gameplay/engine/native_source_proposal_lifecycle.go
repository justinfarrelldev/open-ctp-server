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

func nativeProposalCycle(s State, actor string) (*NativeSourceNegotiations, *NativeNegotiationCycle) {
	row := nativeDiplomaticParticipantFor(&s, actor)
	if row == nil || row.Negotiations == nil || row.Negotiations.Traversal == nil {
		return nil, nil
	}
	n := row.Negotiations
	if n.OutstandingProposals != 1 {
		return n, nil
	}
	var pending *NativeNegotiationCycle
	for i := range n.Traversal.Cycles {
		c := &n.Traversal.Cycles[i]
		if c.ReactionResult != nil && (c.Offer == nil || c.Offer.Continued != nil) {
			continue
		}
		if pending != nil {
			return n, nil // inconsistent single outstanding cycle
		}
		pending = c
	}
	return n, pending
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
	n, c := nativeProposalCycle(s, e.Actor)
	if c == nil || c.Offer == nil || c.PeerID != e.SubjectID || e.NegotiationIndex == nil || *e.NegotiationIndex != c.Index || n.Callback.FrameTurn != e.Turn || n.Callback.PlayerRound != e.PlayerRound {
		return ErrNativeSourceFrameUnavailable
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
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}

func nativeIssuedNegotiation(s State, actor, receiver, id string) *DiplomaticNegotiation {
	if s.DiplomaticProtocol == nil {
		return nil
	}
	from, err := nativeProtocolParty(s, actor)
	if err != nil || from.Controller != ControllerAI {
		return nil
	}
	to, err := nativeProtocolParty(s, receiver)
	if err != nil || to.Controller != ControllerHuman {
		return nil
	}
	expected, err := NativeDiplomaticProposalID(*from.NativeIndex, *to.NativeIndex, 1)
	if err != nil || expected != id {
		return nil
	}
	d := nativeDirection(s.DiplomaticProtocol, actor, receiver, false)
	if d == nil || d.Generation != 1 || d.Latest == nil || len(d.ActiveThreats) != 0 {
		return nil
	}
	p := d.Latest.Proposal
	if p.ID != id || p.ProtocolGeneration != 1 || p.FromPlayerID != actor || p.ToPlayerID != receiver || p.Kind != "request-end-embargo" || p.Argument != nil || p.AdvanceID != "" || p.InitialSecond != nil || p.Counter != nil || p.Threat != nil {
		return nil
	}
	return d.Latest
}

func validateNativeNegotiationOffer(s State, n *NativeSourceNegotiations, c NativeNegotiationCycle, generation uint64, live map[uint64]bool, r *rules.RuntimeRules) error {
	o := c.Offer
	p := s.NativeSourceTurn.Events
	if o == nil || !nativeHumanProposalNotificationsSupported(r) || o.ReadySerial <= c.ReactionSerial || o.ShownSerial != o.ReadySerial+1 || o.ShownSerial >= p.NextSerial || o.Shown && !o.Ready || live[o.ReadySerial] == o.Ready || live[o.ShownSerial] == o.Shown {
		return fmt.Errorf("invalid source proposal notification history")
	}
	for _, e := range appendLiveProposalEvents(p) {
		if e.Serial != o.ReadySerial && e.Serial != o.ShownSerial && e.Serial != o.ContinueSerial && (o.Rejection == nil || e.Serial != o.Rejection.ToggleSerial && e.Serial != o.Rejection.RejectSerial) {
			continue
		}
		want := NativeSourceEventContinueDiplomacy
		if e.Serial == o.ReadySerial {
			want = NativeSourceEventProposalReady
		} else if e.Serial == o.ShownSerial {
			want = NativeSourceEventProposalShown
		} else if o.Rejection != nil && e.Serial == o.Rejection.ToggleSerial {
			want = NativeSourceEventToggleInitiative
		} else if o.Rejection != nil && e.Serial == o.Rejection.RejectSerial {
			want = NativeSourceEventProposalRejected
		}
		if e.Kind != want || e.Actor != n.Callback.Actor || e.SubjectID != c.PeerID || e.NegotiationIndex == nil || *e.NegotiationIndex != c.Index || e.PlayerRound != n.Callback.PlayerRound || e.Turn != n.Callback.FrameTurn {
			return fmt.Errorf("rebound source proposal lifecycle event")
		}
	}
	negotiation := nativeIssuedNegotiation(s, n.Callback.Actor, c.PeerID, o.ProposalID)
	if negotiation == nil || negotiation.Proposal.CreatedTurn != n.Callback.FrameTurn {
		return fmt.Errorf("source offer lost its ordinary proposal")
	}
	previousSerial := o.ShownSerial
	if rejection := o.Rejection; rejection != nil {
		if !o.Shown || rejection.ToggleSerial != o.ShownSerial+1 || rejection.RejectSerial != rejection.ToggleSerial+1 || rejection.RejectSerial >= p.NextSerial || live[rejection.ToggleSerial] == rejection.Toggled {
			return fmt.Errorf("invalid source rejection chronology")
		}
		if rejection.Closed == nil {
			if o.ContinueSerial != 0 || o.Continued != nil || !live[rejection.RejectSerial] || !nativeReceiverRejected(negotiation, c.PeerID) || !nativeDiplomaticEmbargo(s, c.PeerID, n.Callback.Actor) {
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
		if o.Continued != nil || negotiation.Stage != diplomaticAwaitReceiver || o.Shown && (p.Current != nil || len(p.Queue) != 0 || p.SelectedActor != n.Callback.Actor) {
			return fmt.Errorf("invalid pending source offer")
		}
		return nil
	}
	if !o.Shown || o.ContinueSerial != previousSerial+1 || o.ContinueSerial >= p.NextSerial || !nativeOfferTerminal(negotiation, n, c) {
		return fmt.Errorf("source continuation lacks actual terminal outcome")
	}
	if post := o.Continued; post != nil {
		want := *c.ReactionResult
		want.EventKind, want.Callback, want.CallbackOrdinal = NativeSourceEventContinueDiplomacy, NativeSourceCallbackKind(NativeSourceEventContinueDiplomacy), 0
		want.EventSerial, want.FrameGeneration = o.ContinueSerial, post.FrameGeneration
		if *post != want || live[post.EventSerial] || post.FrameGeneration <= generation || post.FrameGeneration > s.NativeSourceTurn.Generation {
			return fmt.Errorf("unbound source continuation receipt")
		}
	} else if !live[o.ContinueSerial] || !nativeOfferEffectMatches(s, n, c) {
		return fmt.Errorf("terminal outcome lost its effect or queued continuation")
	}
	return nil
}

// The one supported first offer's result survives the next Begin cache reset.
// It supplies the source timeout only; it never grants execution authority.
func validateNativeEndEmbargoOutcome(s State, row NativeDiplomaticParticipant, cursor *NativeParticipantCursor, r *rules.RuntimeRules) error {
	ref := row.EndEmbargoOutcome
	if ref == nil {
		return validateNoEndEmbargoOutcome(s, row, r)
	}
	if r == nil || r.NativeFairMotivationsVersion != rules.NativeFairMotivationsVersion || cursor.SourceRound == nil || s.NativeSourceTurn == nil || s.NativeSourceTurn.Events == nil || ref.Callback != NativeSourceCallbackKind(NativeSourceEventContinueDiplomacy) || ref.EventKind != NativeSourceEventContinueDiplomacy || ref.CallbackOrdinal != 0 || ref.MatchCycle != 0 || ref.FrameStage != NativeSourceStageCallback || ref.Actor != row.PlayerID || ref.EventActor != row.PlayerID || ref.SubjectID == "" || ref.NativeIdentityHash != cursor.NativeIdentityHash || ref.RulesHash != s.Rules.ContentHash || ref.ProgramHash != s.NativeDiplomacy.CatalogHash || ref.Version != rules.NativeSourceEventsVersion || ref.PlayerRound < 1 || ref.PlayerRound > *cursor.SourceRound || ref.FrameTurn < cursor.Genesis.Turn || ref.FrameTurn > s.Phase.Turn || ref.ParticipantInvocation == 0 || ref.ParticipantInvocation > cursor.Invocation || ref.FrameGeneration == 0 || ref.FrameGeneration > s.NativeSourceTurn.Generation || ref.EventSerial == 0 || ref.EventSerial >= s.NativeSourceTurn.Events.NextSerial {
		return fmt.Errorf("unbound end-embargo outcome history")
	}
	for _, event := range appendLiveProposalEvents(s.NativeSourceTurn.Events) {
		if event.Serial == ref.EventSerial {
			return fmt.Errorf("end-embargo outcome event is still live")
		}
	}
	if s.DiplomaticProtocol == nil {
		return ErrNativeSourceFrameUnavailable
	}
	d := nativeDirection(s.DiplomaticProtocol, ref.Actor, ref.SubjectID, false)
	if d == nil || d.Latest == nil {
		return ErrNativeSourceFrameUnavailable
	}
	offer := nativeIssuedNegotiation(s, ref.Actor, ref.SubjectID, d.Latest.Proposal.ID)
	if offer == nil || offer.Proposal.CreatedTurn != ref.FrameTurn || !(nativeOfferAccepted(offer, ref.SubjectID, ref.FrameTurn) || nativeSenderRejected(offer, ref.Actor, ref.FrameTurn)) {
		return fmt.Errorf("end-embargo history lost terminal protocol result")
	}
	if n := row.Negotiations; n != nil && n.Callback.ParticipantInvocation == ref.ParticipantInvocation {
		match := nativeProposalCycleByOffer(n, offer.Proposal.ID)
		if match == nil || match.Offer.Continued == nil || *match.Offer.Continued != *ref {
			return fmt.Errorf("end-embargo history differs from live traversal")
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
		n := nativeIssuedNegotiation(s, row.PlayerID, dir.ToPlayerID, dir.Latest.Proposal.ID)
		if n == nil || !nativeSenderRejected(n, row.PlayerID, n.Proposal.CreatedTurn) {
			continue
		}
		// After the sender's ordinary close, the only valid interval before
		// publication of the durable receipt is a live awaiting Continue.
		walk, c := nativeProposalCycle(s, row.PlayerID)
		if c == nil || walk.OutstandingProposals != 1 || c.Offer == nil || c.Offer.ProposalID != n.Proposal.ID || c.Offer.Rejection == nil || c.Offer.Rejection.Closed == nil || c.Offer.ContinueSerial == 0 || c.Offer.Continued != nil {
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
	return nativeOfferAccepted(negotiation, c.PeerID, n.Callback.FrameTurn)
}

func nativeOfferEffectMatches(s State, n *NativeSourceNegotiations, c NativeNegotiationCycle) bool {
	if c.Offer.Rejection != nil {
		return nativeDiplomaticEmbargo(s, c.PeerID, n.Callback.Actor)
	}
	return nativeEndEmbargoEffectPresent(s, n.Callback.Actor, c.PeerID)
}

// A consumed, one-shot end-embargo effect leaves no bilateral commitment
// or unfinished source protocol reader. Only that completed incoming history
// can share the contacted-human idle proof; unrelated terminal terms cannot.
func nativeSourceCompletedOfferTo(s State, receiver string, direction DiplomaticDirection) bool {
	if direction.ToPlayerID != receiver || direction.Latest == nil || len(direction.ActiveThreats) != 0 {
		return false
	}
	proposal := direction.Latest.Proposal
	closed := nativeIssuedNegotiation(s, direction.FromPlayerID, receiver, proposal.ID)
	if proposal.CreatedTurn >= s.Phase.Turn || !(nativeOfferAccepted(closed, receiver, proposal.CreatedTurn) || nativeSenderRejected(closed, direction.FromPlayerID, proposal.CreatedTurn)) {
		return false
	}
	// While present, the original traversal must be finished. Once a later
	// Begin retires it, the terminal ordinary outcome remains non-actionable.
	n, _ := nativeProposalCycle(s, direction.FromPlayerID)
	if n == nil || n.Callback.FrameTurn > proposal.CreatedTurn {
		return true
	}
	c := nativeProposalCycleByOffer(n, proposal.ID)
	return c != nil && c.PeerID == receiver && c.Offer.Continued != nil && n.Traversal.Complete && n.Traversal.Released != nil
}

// NativeSourceProposalWaiting is owner-scoped planner data. It cannot admit
// a response or stand in for a source callback.
func NativeSourceProposalWaiting(s State, actor string) bool {
	h := s.NativeSourceTurn
	if h == nil || h.Events == nil || h.Events.SelectedActor != actor || h.Stage != NativeSourceStageDispatch || h.Events.Current != nil || len(h.Events.Queue) != 0 || h.Events.Pause != "" {
		return false
	}
	n, c := nativeProposalCycle(s, actor)
	if c == nil || n.OutstandingProposals != 1 || c.Offer == nil || !c.Offer.Shown || c.Offer.ContinueSerial != 0 {
		return false
	}
	wait := nativeIssuedNegotiation(s, actor, c.PeerID, c.Offer.ProposalID)
	return wait != nil && wait.Stage == diplomaticAwaitReceiver
}

// The only off-turn exception: the authenticated receiver of an exact, visible
// source offer may answer it while the source sender's turn is suspended.
// Ordinary service membership, revision/receipt checks and engine validation
// remain independent of this narrow timing decision.
func AllowsNativeSourceProposalResponse(s State, actor, kind string, raw json.RawMessage) bool {
	if kind != CommandRespondAgreement || s.Terminal.Ended || s.NativeSourcePreflight || s.Phase.Mode != turns.ModeSequential || s.Phase.ResolutionLocked || s.NativeSourceTurn == nil || s.NativeSourceTurn.Events == nil || s.NativeSourceTurn.Stage != NativeSourceStageDispatch {
		return false
	}
	p := s.NativeSourceTurn.Events
	if p.Current != nil || p.Pause != "" || len(p.Queue) != 0 || s.Phase.ActivePlayerIndex < 0 || s.Phase.ActivePlayerIndex >= len(s.Phase.ActivePlayerOrder) || s.Phase.ActivePlayerOrder[s.Phase.ActivePlayerIndex] != p.SelectedActor {
		return false
	}
	n, c := nativeProposalCycle(s, p.SelectedActor)
	if c == nil || n.OutstandingProposals != 1 || c.PeerID != actor || c.Offer == nil || !c.Offer.Shown || c.Offer.ContinueSerial != 0 {
		return false
	}
	var response respondAgreementPayload
	if err := decodeDiplomaticRequiredObject(raw, map[string]any{"proposal_id": &response.ProposalID, "accept": &response.Accept}); err != nil || response.ProposalID != c.Offer.ProposalID {
		return false
	}
	offer := nativeIssuedNegotiation(s, p.SelectedActor, actor, response.ProposalID)
	return offer != nil && offer.Stage == diplomaticAwaitReceiver && offer.Proposal.CreatedTurn == s.Phase.Turn && nativeDiplomaticEmbargo(s, actor, p.SelectedActor)
}

func finishNativeSourceProposalBody(state *State, admitted *NativeParticipantProgressAdmission, eventType string, sources Sources) error {
	scope := admitted.origin.scope
	if eventType != EventAgreementProposed || scope.Command.Type != CommandProposeAgreement || scope.SourceCallback == nil || sources.nativeSourceSession == nil || sources.context == nil {
		return ErrNativeSourceFrameUnavailable
	}
	var payload proposeAgreementPayload
	if err := json.Unmarshal(scope.Command.Payload, &payload); err != nil {
		return err
	}
	ref := *scope.SourceCallback
	s := *sources.nativeSourceSession
	s.state, s.processing = state, true
	if err := ValidateNativeSourceCallbackReference(*state, ref, NativeSourceCallbackNewProposal, s.actor); err != nil {
		return err
	}
	n, c := nativeProposalCycle(*state, s.actor)
	offer := nativeIssuedNegotiation(*state, s.actor, ref.SubjectID, payload.ProposalID)
	if c == nil || n.OutstandingProposals != 1 || c.ReactionSerial != ref.EventSerial || c.PeerID != ref.SubjectID || c.Offer != nil || offer == nil || offer.Stage != diplomaticAwaitReceiver {
		return ErrNativeSourceFrameUnavailable
	}
	serial := state.NativeSourceTurn.Events.NextSerial
	c.Offer = &NativeNegotiationOffer{ProposalID: payload.ProposalID, ReadySerial: serial, ShownSerial: serial + 1}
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
	// StartMove may have appended the real governor finish before the
	// proposal notifications. Drain it in order, not ahead of Reaction.
	for len(state.NativeSourceTurn.Events.Queue) != 0 {
		if err := beginNativeSourceEvent(state, &s); err != nil {
			return err
		}
		current := state.NativeSourceTurn.Events.Current
		switch current.Kind {
		case NativeSourceEventAIFinishBegin:
			if current.Serial >= serial {
				return ErrNativeSourceFrameUnavailable
			}
			if err := s.runGovernorFinishEvent(); err != nil {
				return err
			}
		case NativeSourceEventProposalReady, NativeSourceEventProposalShown:
			if err := s.runNativeProposalLifecycleEvent(); err != nil {
				return err
			}
		default:
			return ErrNativeSourceFrameUnavailable
		}
	}
	return nil
}

func (s *nativeSourceResolutionSession) runNativeProposalLifecycleEvent() error {
	current := s.state.NativeSourceTurn.Events.Current
	n, c := nativeProposalCycle(*s.state, s.actor)
	if !s.processing || current == nil || n == nil || n.OutstandingProposals != 1 || c.Offer == nil || c.PeerID != current.SubjectID || current.NegotiationIndex == nil || *current.NegotiationIndex != c.Index || current.Actor != s.actor {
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
		if !o.Shown || o.Rejection == nil || o.Rejection.Toggled || o.Rejection.ToggleSerial != current.Serial || !nativeReceiverRejected(nativeIssuedNegotiation(*s.state, s.actor, c.PeerID, o.ProposalID), c.PeerID) {
			return ErrNativeSourceFrameUnavailable
		}
		o.Rejection.Toggled = true
	case NativeSourceEventContinueDiplomacy:
		if !o.Shown || o.ContinueSerial != current.Serial || o.Continued != nil || !nativeOfferTerminal(nativeIssuedNegotiation(*s.state, s.actor, c.PeerID, o.ProposalID), n, *c) || !nativeOfferEffectMatches(*s.state, n, *c) {
			return ErrNativeSourceFrameUnavailable
		}
		o.Continued = &ref
		row := nativeDiplomaticParticipantFor(s.state, s.actor)
		if row.EndEmbargoOutcome != nil {
			return ErrNativeSourceFrameUnavailable
		}
		row.EndEmbargoOutcome = &ref
		n.OutstandingProposals--
		if o.Rejection != nil {
			// ContinueDiplomacy advances the stored iterator but does not
			// call ChooseNewProposal after the receiver's real REJECT.
			peer, known := playerByIDValue(*s.state, c.PeerID)
			if !known || peer.NativeIndex == nil || *peer.NativeIndex < 1 || *peer.NativeIndex >= rules.OriginalMaxPlayers || n.OutstandingProposals != 0 {
				return ErrNativeSourceFrameUnavailable
			}
			next := c.Index + 1
			row.BeginCaches.LastMotivation[*peer.NativeIndex] = nil
			if int(next) < len(row.BeginCaches.Motivations) {
				row.BeginCaches.LastMotivation[*peer.NativeIndex] = &next
			}
			n.Traversal.Complete = true
			s.state.NativeSourceTurn.Director.Queue = append(s.state.NativeSourceTurn.Director.Queue, NativeSourceBeginSchedulerAction{Actor: s.actor, Cause: ref})
		} else if err := s.chooseNativeProposal(c.PeerID, c.Index+1); err != nil {
			return err
		}
	default:
		return ErrNativeSourceFrameUnavailable
	}
	return s.finishCurrentSourceEvent()
}

func applyNativeSourceProposalResponse(ctx context.Context, state State, command Command, r *rules.RuntimeRules, sources Sources) (State, []Event, Result, error) {
	if command.AI != nil || !AllowsNativeSourceProposalResponse(state, command.ActorPlayerID, command.Type, command.Payload) {
		return State{}, nil, Result{}, ErrNativeSourceFrameUnavailable
	}
	sender := state.NativeSourceTurn.Events.SelectedActor
	n, c := nativeProposalCycle(state, sender)
	event, payload, err := applyNativeDiplomacyCommand(&state, command)
	if err != nil {
		return State{}, nil, Result{}, err
	}
	if event != EventAgreementResponded {
		return State{}, nil, Result{}, ErrNativeSourceFrameUnavailable
	}
	outcome := nativeIssuedNegotiation(state, sender, c.PeerID, c.Offer.ProposalID)
	accepted := nativeOfferAccepted(outcome, c.PeerID, state.Phase.Turn)
	if accepted {
		if !nativeEndEmbargoEffectPresent(state, sender, c.PeerID) {
			return State{}, nil, Result{}, fmt.Errorf("ordinary acceptance did not end the embargo")
		}
		if err := logSourceEndEmbargoRegard(ctx, &state, sender, c.PeerID, n.Callback.PlayerRound, r); err != nil {
			return State{}, nil, Result{}, err
		}
	} else if !nativeReceiverRejected(outcome, c.PeerID) || !nativeDiplomaticEmbargo(state, c.PeerID, sender) {
		return State{}, nil, Result{}, ErrNativeSourceFrameUnavailable
	}
	// Enqueue only. The authenticated receiver does not own the suspended AI
	// dispatcher or its locked policy factory. The next sender read/execute
	// consumes the same TAIL under its own session and original-work CAS.
	s := nativeSourceResolutionSession{state: &state, runtime: r, ctx: ctx, purpose: nativeParticipantExecute, actor: sender, processing: true}
	if accepted {
		err = s.enqueueNativeProposalContinuation(c)
	} else {
		serial := state.NativeSourceTurn.Events.NextSerial
		c.Offer.Rejection = &NativeOfferRejection{ToggleSerial: serial, RejectSerial: serial + 1}
		err = s.insertBatch(nativeSourceTail, []NativeSourceEvent{s.nativeOfferEvent(c, NativeSourceEventToggleInitiative), s.nativeOfferEvent(c, NativeSourceEventProposalRejected)})
	}
	if err != nil {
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
