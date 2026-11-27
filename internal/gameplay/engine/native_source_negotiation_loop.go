package engine

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sort"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const (
	NativeSourceEventFearMotivation     NativeSourceEventKind = "fear-motivation"
	NativeSourceEventDesireMotivation   NativeSourceEventKind = "desire-motivation"
	NativeSourceEventReactionMotivation NativeSourceEventKind = "reaction-motivation"
)

// Traversal is produced history, not callback or ordinary-body authority. Each
// eligible peer has one outstanding cycle, including the extra end reaction.
type NativeNegotiationTraversal struct {
	ReleasePrimary *NativeSourceCallbackReference `json:"release_primary,omitempty"`
	Motivation     NativeSourceCallbackReference  `json:"motivation"`
	Visits         []NativeNegotiationVisit       `json:"visits"`
	Cycles         []NativeNegotiationCycle       `json:"cycles"`
	Complete       bool                           `json:"complete"`
	Released       *NativeSourceCallbackReference `json:"released,omitempty"`
}
type NativeNegotiationVisit struct {
	PeerID      string `json:"peer_id"`
	NativeIndex int    `json:"native_index"`
	Eligible    bool   `json:"eligible"`
}
type NativeNegotiationCycle struct {
	PeerID           string                         `json:"peer_id"`
	Index            uint32                         `json:"index"`
	MotivationSerial uint64                         `json:"motivation_serial,omitempty"`
	ReactionSerial   uint64                         `json:"reaction_serial"`
	MotivationResult *NativeSourceCallbackReference `json:"motivation_result,omitempty"`
	ReactionResult   *NativeSourceCallbackReference `json:"reaction_result,omitempty"`
	Offer            *NativeNegotiationOffer        `json:"offer,omitempty"`
}

func (v *NativeNegotiationTraversal) UnmarshalJSON(raw []byte) error {
	type plain NativeNegotiationTraversal
	var n plain
	if err := decodeNativeGenesisObject(raw, &n); err != nil {
		return err
	}
	*v = NativeNegotiationTraversal(n)
	return nil
}
func (v *NativeNegotiationVisit) UnmarshalJSON(raw []byte) error {
	type plain NativeNegotiationVisit
	var n plain
	if err := decodeNativeGenesisObject(raw, &n); err != nil {
		return err
	}
	*v = NativeNegotiationVisit(n)
	return nil
}
func (v *NativeNegotiationCycle) UnmarshalJSON(raw []byte) error {
	type plain NativeNegotiationCycle
	var n plain
	if err := decodeNativeGenesisObject(raw, &n); err != nil {
		return err
	}
	*v = NativeNegotiationCycle(n)
	return nil
}
func cloneNativeNegotiations(n *NativeSourceNegotiations) *NativeSourceNegotiations {
	if n == nil {
		return nil
	}
	v := *n
	if n.Traversal != nil {
		t := *n.Traversal
		t.Visits = append([]NativeNegotiationVisit{}, t.Visits...)
		t.Cycles = append([]NativeNegotiationCycle{}, t.Cycles...)
		t.Released = copyMapValue(t.Released)
		t.ReleasePrimary = copyMapValue(t.ReleasePrimary)
		for i := range t.Cycles {
			t.Cycles[i].MotivationResult = copyMapValue(t.Cycles[i].MotivationResult)
			t.Cycles[i].ReactionResult = copyMapValue(t.Cycles[i].ReactionResult)
			if offer := t.Cycles[i].Offer; offer != nil {
				owned := *offer
				owned.Terms = copyMapValue(offer.Terms)
				owned.Continued = copyMapValue(offer.Continued)
				if offer.Rejection != nil {
					rejection := *offer.Rejection
					rejection.Closed = copyMapValue(rejection.Closed)
					owned.Rejection = &rejection
				}
				t.Cycles[i].Offer = &owned
			}
		}
		v.Traversal = &t
	}
	return &v
}
func nativeNegotiationCallbacks(kind NativeSourceEventKind, admitted ...*rules.RuntimeRules) []NativeSourceCallbackKind {
	pre, primary, err := diplomacy.OriginalProposalCallbackOrder(diplomacy.OriginalProposalEvent(kind))
	if err != nil {
		return nil
	}
	if len(admitted) != 1 {
		return nil
	}
	scripts, err := nativeNegotiationScriptCallbacks(admitted[0], kind)
	if err != nil {
		return nil
	}
	out := make([]NativeSourceCallbackKind, 0, len(scripts)+len(pre)+1)
	out = append(out, scripts...)
	for _, p := range pre {
		out = append(out, NativeSourceCallbackKind(p))
	}
	if primary != "" {
		out = append(out, NativeSourceCallbackKind(primary))
	}
	return out
}
func nativeNegotiationEvent(kind NativeSourceEventKind) bool {
	return kind == NativeSourceEventFearMotivation || kind == NativeSourceEventDesireMotivation || kind == NativeSourceEventReactionMotivation
}
func nativeMotivationEvent(kind diplomacy.DiplomaticMotivationKind) NativeSourceEventKind {
	switch kind {
	case diplomacy.MotivationFearCityDefense, diplomacy.MotivationFearPiracy, diplomacy.MotivationFearScienceRank, diplomacy.MotivationFearMilitaryRank, diplomacy.MotivationFearTradeRank, diplomacy.MotivationFearPollution:
		return NativeSourceEventFearMotivation
	default:
		return NativeSourceEventDesireMotivation
	}
}

// Only the explicit fair native profile can use the initial-contact traversal.
// The existing closed human, noncontact and civilization-zero paths go first.
func nativeSourceNegotiationRoute(ctx context.Context, s State, actor string, r *rules.RuntimeRules) (bool, error) {
	if err := nativeSourceClosedNegotiations(ctx, s, actor, r); err != nil {
		if r == nil || r.NativeFairMotivationsVersion != rules.NativeFairMotivationsVersion {
			return false, err
		}
		p, known := playerByIDValue(s, actor)
		if !known || p.Controller != ControllerAI || p.NativeIndex == nil || *p.NativeIndex == 0 {
			return false, err
		}
		civilization, indexErr := nativeNegotiationCivilizationIndex(s, actor, r)
		if indexErr != nil {
			return false, indexErr
		}
		if civilization == 0 {
			return false, err
		}
		if s.NativeSourceTurn == nil || s.NativeSourceTurn.Director == nil || s.NativeSourceTurn.Director.Held != nil || len(s.NativeSourceTurn.Director.Queue) != 0 {
			return false, err
		}
		if guard := validateNativeSourceDirector(s, r); guard != nil {
			return false, guard
		}
		_, guard := nativePositiveNegotiationVisits(ctx, s, actor, r)
		return guard == nil, guard
	}
	return false, nil
}

func nativePositiveNegotiationVisits(ctx context.Context, s State, actor string, r *rules.RuntimeRules) ([]NativeNegotiationVisit, error) {
	if ctx == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.NativeSourceTurn == nil || s.NativeSourceTurn.HostContext == nil || s.NativeSourceTurn.Director == nil || r.NativeFairMotivationsVersion != rules.NativeFairMotivationsVersion {
		return nil, fmt.Errorf("positive negotiation required source inputs: %w", ErrNativeSourceTurnCallbacksUnavailable)
	}
	if err := validateNativeSourceHostContext(s, r); err != nil {
		return nil, err
	}
	row := nativeDiplomaticParticipantFor(&s, actor)
	cursor, err := nativeParticipantCursorFor(s, actor, r)
	if err != nil {
		return nil, err
	}
	if row == nil || row.BeginCaches == nil || row.BeginCaches.MotivationEvaluation == nil || row.Greetings == nil || cursor == nil || cursor.SourceRound == nil || row.PolicyCandidates == nil || row.PolicyCandidates.LastStrategicSelection == nil {
		return nil, fmt.Errorf("positive negotiation missing current participant caches: %w", ErrNativeSourceTurnCallbacksUnavailable)
	}
	e := row.BeginCaches.MotivationEvaluation
	if e.PolicyVersion != r.NativeFairMotivationsVersion || e.Callback.ParticipantInvocation != cursor.Invocation || e.Callback.PlayerRound != *cursor.SourceRound || e.Callback.FrameTurn != s.Phase.Turn {
		return nil, fmt.Errorf("positive negotiation unresolved enabled motives %v / current invocation: %w", e.Unavailable, ErrNativeSourceTurnCallbacksUnavailable)
	}
	if err := validateNativeMotivationEvaluation(s, *row, r, cursor); err != nil {
		return nil, err
	}
	if err := validateNativeDiplomaticGreetings(s, *row); err != nil {
		return nil, err
	}
	for _, name := range []string{"StartNegotiations"} {
		if !nativeSourcePlayerScriptsExclude(r, name) {
			return nil, fmt.Errorf("positive negotiation script hook %s: %w", name, ErrNativeSourceTurnCallbacksUnavailable)
		}
	}
	for _, kind := range []NativeSourceEventKind{NativeSourceEventFearMotivation, NativeSourceEventDesireMotivation, NativeSourceEventReactionMotivation} {
		if len(nativeNegotiationCallbacks(kind, r)) == 0 {
			return nil, fmt.Errorf("positive negotiation recipe registrations %s: %w", kind, ErrNativeSourceTurnCallbacksUnavailable)
		}
	}
	visits, err := nativeNegotiationVisitCohort(ctx, s, row, *cursor.SourceRound, r)
	if err != nil {
		return nil, err
	}
	return visits, nil
}

// This initial-contact route admits the birth cohort only. Completed visits
// remain meaningful after an ordinary action makes live contact unknown.
func nativeNegotiationBirthVisits(s State, actor string, round int32, r *rules.RuntimeRules) ([]NativeNegotiationVisit, error) {
	if s.NativeDiplomacy == nil || s.NativeDiplomacy.GreetingBirth == nil {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	replayed, err := replayNativeGreetingBirth(s, r)
	if err != nil {
		return nil, err
	}
	row := nativeDiplomaticParticipantFor(&State{NativeDiplomacy: replayed}, actor)
	if row == nil || row.Greetings == nil {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	out := make([]NativeNegotiationVisit, 0, len(row.Greetings.Peers))
	for _, p := range s.NativeDiplomacy.GreetingBirth.Participants {
		if p.NativeIndex == 0 || p.PlayerID == actor {
			continue
		}
		for _, g := range row.Greetings.Peers {
			if g.PlayerID == p.PlayerID {
				out = append(out, NativeNegotiationVisit{PeerID: p.PlayerID, NativeIndex: p.NativeIndex, Eligible: g.Stamp != nil && g.Stamp.SelectedRound <= round})
				break
			}
		}
	}
	return out, nil
}

// Joined proposal effects do not change contact or greeting eligibility.
// A later Begin retires the traversal before replacing its motivation producer.
func nativeNegotiationVisitCohort(ctx context.Context, s State, row *NativeDiplomaticParticipant, round int32, r *rules.RuntimeRules) ([]NativeNegotiationVisit, error) {
	if row.Greetings == nil {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	actor := row.PlayerID
	cohort, err := nativeDiplomaticParticipantCohort(s, r)
	if err != nil {
		return nil, err
	}
	visits := []NativeNegotiationVisit{}
	for _, p := range cohort {
		if p.Lifecycle != PlayerActive {
			continue
		}
		if p.ID == actor || *p.NativeIndex == 0 {
			continue
		}
		contact := nativeProposalOrdinaryContact(s, actor, p.ID, s.Phase.Turn)
		if !contact {
			contact, err = nativeSourceHasContactWith(ctx, s, actor, p.ID, r)
		}
		if err != nil {
			return nil, err
		}
		greeted := false
		found := false
		for _, g := range row.Greetings.Peers {
			if g.PlayerID == p.ID {
				found = true
				greeted = g.Stamp != nil && g.Stamp.SelectedRound <= round
			}
		}
		if !found {
			return nil, ErrNativeSourceTurnCallbacksUnavailable
		}
		visits = append(visits, NativeNegotiationVisit{PeerID: p.ID, NativeIndex: *p.NativeIndex, Eligible: contact && (greeted || nativeProposalOrdinaryContact(s, actor, p.ID, s.Phase.Turn))})
	}
	return visits, nil
}

// Supplies only current OWN policy/incursion/income and bilateral protocol facts.
// Unjoined recipe inputs stay unknown. No foreign treasury, arsenal or rank is read.
func nativeNegotiationAssessment(ctx context.Context, s State, event NativeSourceEvent, r *rules.RuntimeRules) (diplomacy.OriginalProposalAssessment, error) {
	var zero diplomacy.OriginalProposalAssessment
	row := nativeDiplomaticParticipantFor(&s, event.Actor)
	if row == nil || row.BeginCaches == nil || event.NegotiationIndex == nil {
		return zero, ErrNativeSourceFrameUnavailable
	}
	peer := diplomacy.ParticipantPeerFor(&row.Core, event.SubjectID)
	if peer == nil {
		return zero, ErrNativeSourceTurnCallbacksUnavailable
	}
	program, err := r.NativeController.Program()
	if err != nil {
		return zero, err
	}
	nation := nationForID(&s, row.NationID)
	if nation == nil || nation.NativeIdentity == nil || nation.NativeEconomy == nil || nation.NativeEconomy.GoldStats == nil {
		return zero, ErrNativeSourceTurnCallbacksUnavailable
	}
	if err := validateNativeGoldStats(s, *nation, r); err != nil {
		return zero, err
	}
	record, known := program.Record("Personality", nation.NativeIdentity.PersonalityID)
	if !known {
		return zero, ErrNativeSourceFrameUnavailable
	}
	has := func(k, v string) bool {
		for _, x := range record.Record.Values(k) {
			if x == v {
				return true
			}
		}
		return false
	}
	traits := diplomacy.DiplomaticPersonality{Aggressive: has("Conquest", "Agressive"), Military: has("Discovery", "Military")}
	income := int64(nation.NativeEconomy.GoldStats.IncomeThisTurn)
	facts := diplomacy.OriginalProposalAvailabilityFacts{Personality: &traits, Income: &income, WarDesire: peer.WarDesire}
	if err := validateDiplomaticProtocol(s); err != nil {
		return zero, err
	}
	d := nativeDirection(s.DiplomaticProtocol, event.SubjectID, event.Actor, false)
	facts.ReceiverEmbargo = diplomacy.DiplomaticKnown(d != nil && d.Embargo)
	if peer.LastIncursion != nil {
		cursor, err := nativeParticipantCursorFor(s, event.Actor, r)
		if err != nil {
			return zero, err
		}
		facts.BorderIncursion = diplomacy.DiplomaticKnown(*peer.LastIncursion == int64(*cursor.SourceRound))
	}
	atWar := playersAtWar(s, event.Actor, event.SubjectID)
	facts.AtWar = diplomacy.DiplomaticKnown(atWar)
	// RequestCity checks the owner's PUBLIC total, not the effective value.
	// Outside actual war the treaty clamps can only raise regard. At or above
	// coldwar the source returns before any inaccessible receiver census.
	if peer.RegardComplete && !atWar {
		public := nativeSourcePeacefulPublicRegard(s, event.Actor, event.SubjectID, peer.Regard.Total)
		facts.PublicAtLeastColdwar = diplomacy.DiplomaticKnown(public >= diplomacy.DiplomaticColdwarRegard)
	}
	// Other regard/priority/embassy consumers remain unavailable, not guessed false.
	kind := diplomacy.DiplomaticMotivationKind("")
	if event.Kind != NativeSourceEventReactionMotivation {
		if int(*event.NegotiationIndex) >= len(row.BeginCaches.Motivations) {
			return zero, ErrNativeSourceFrameUnavailable
		}
		kind = row.BeginCaches.Motivations[*event.NegotiationIndex].Kind
	}
	if kind == diplomacy.MotivationFearScienceRank && r.NativeDiplomaticTermsVersion == rules.NativeDiplomaticTermsVersion {
		if err := populateNativeScienceFearVetoes(ctx, s, row.PlayerID, *peer, r, program, &facts); err != nil {
			return zero, err
		}
	}
	if kind == diplomacy.MotivationDesireMakeFriend {
		if err := populateNativeMapExchangeFacts(ctx, s, event.Actor, *peer, r, program, &facts); err != nil {
			return zero, err
		}
		if facts.MapExchange != nil {
			if err := populateNativePeaceFacts(s, *row, *peer, &facts); err != nil {
				return zero, err
			}
		}
	}
	if kind == diplomacy.MotivationDesireGold && r.NativeDiplomaticTermsVersion == rules.NativeDiplomaticTermsVersion {
		if err := populateNativeEndEmbargoFacts(s, event.Actor, event.SubjectID, peer.PolicyID, program, &facts); err != nil {
			return zero, err
		}
	}
	return diplomacy.AssessOriginalProposalCandidates(ctx, diplomacy.OriginalProposalEvent(event.Kind), kind, facts)
}

// A FearScience visitation can retain the valid owned enemy-count motive
// without reading receiver research, global ranks or hidden weapon counts.
// These gates rule out candidate effects; they do not invent any operands.
func populateNativeScienceFearVetoes(ctx context.Context, s State, actor string, peer diplomacy.ParticipantPeer, r *rules.RuntimeRules, program *rules.OriginalAIProgram, facts *diplomacy.OriginalProposalAvailabilityFacts) error {
	peace := NativeDiplomaticPactActive(s, actor, peer.PlayerID, "peace")
	regard := retail.EffectiveRegardFacts{Peace: &peace, DesireWar: peer.WarDesire}
	if facts.AtWar.Known && !facts.AtWar.Estimated {
		regard.War = &facts.AtWar.Value
	}
	if peer.RegardComplete {
		regard.Regard = &peer.Regard.Effective
	}
	var err error
	facts.EffectiveColdwar, err = retail.TestEffectiveRegard(ctx, diplomacy.DiplomaticColdwarRegard, regard)
	if err != nil {
		return err
	}
	facts.EffectiveNeutral, err = retail.TestEffectiveRegard(ctx, diplomacy.DiplomaticNeutralRegard, regard)
	if err != nil {
		return err
	}
	embassy, err := nativeSourceHasEmbassyWith(ctx, s, actor, peer.PlayerID, r)
	if errors.Is(err, errNativeWonderEffectUnavailable) {
		return nil
	}
	if err != nil {
		return err
	}
	facts.HasEmbassy = diplomacy.DiplomaticKnown(embassy)
	if !embassy {
		const request = "PROPOSAL_REQUEST_GIVE_ADVANCE"
		policy, err := program.Diplomacy(peer.PolicyID)
		if err != nil {
			return err
		}
		_, bound := nativeSourceProposalElement(program, policy, request)
		if definition, known := program.Record("DiplomacyProposal", request); bound && known && len(definition.Record.FieldsByKey("HasEmbassy")) == 1 {
			invalid := int64(-1) // InvalidNewProposal before a candidate can win.
			facts.SendPriorities = map[string]*int64{request: &invalid}
		}
	}
	return nil
}

func (s *nativeSourceResolutionSession) chooseNativeProposal(peer string, index uint32) error {
	row := nativeDiplomaticParticipantFor(s.state, s.actor)
	n := row.Negotiations
	t := n.Traversal
	cycle := NativeNegotiationCycle{PeerID: peer, Index: index}
	events := []NativeSourceEvent{}
	if int(index) < len(row.BeginCaches.Motivations) {
		kind := nativeMotivationEvent(row.BeginCaches.Motivations[index].Kind)
		cycle.MotivationSerial = s.state.NativeSourceTurn.Events.NextSerial
		events = append(events, NativeSourceEvent{Kind: kind, Actor: s.actor, SubjectID: peer, NegotiationIndex: copyMapValue(&index)})
	}
	cycle.ReactionSerial = s.state.NativeSourceTurn.Events.NextSerial + uint64(len(events))
	events = append(events, NativeSourceEvent{Kind: NativeSourceEventReactionMotivation, Actor: s.actor, SubjectID: peer, NegotiationIndex: copyMapValue(&index)})
	for _, v := range t.Visits {
		if v.PeerID == peer {
			if int(index) < len(row.BeginCaches.Motivations) {
				row.BeginCaches.LastMotivation[v.NativeIndex] = copyMapValue(&index)
			} else {
				row.BeginCaches.LastMotivation[v.NativeIndex] = nil
			}
			row.BeginCaches.MyLastNewProposal[v.NativeIndex] = nil
		}
	}
	t.Cycles = append(t.Cycles, cycle)
	n.OutstandingProposals++
	return s.insertBatch(nativeSourceTail, events)
}
func (s *nativeSourceResolutionSession) runPositiveNegotiationsEvent() error {
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing {
		return ErrNativeSourceFrameUnavailable
	}
	visits, err := nativePositiveNegotiationVisits(s.ctx, *s.state, s.actor, s.runtime)
	if err != nil {
		return err
	}
	ref, err := CurrentNativeSourceCallbackReference(*s.state, s.actor, NativeSourceCallbackStartNegotiations)
	if err != nil {
		return err
	}
	if len(s.state.NativeSourceTurn.Director.Queue) != 0 || s.state.NativeSourceTurn.Director.Held != nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	trial, err := s.cloneTrial()
	if err != nil {
		return err
	}
	row := nativeDiplomaticParticipantFor(trial.state, s.actor)
	row.Negotiations = &NativeSourceNegotiations{Callback: ref, Traversal: &NativeNegotiationTraversal{Motivation: row.BeginCaches.MotivationEvaluation.Callback, Visits: visits, Cycles: []NativeNegotiationCycle{}}}
	for _, v := range visits {
		if v.Eligible {
			if err := trial.chooseNativeProposal(v.PeerID, 0); err != nil {
				return err
			}
		} else {
			row.BeginCaches.LastMotivation[v.NativeIndex] = nil
		}
	}
	if row.Negotiations.OutstandingProposals == 0 {
		row.Negotiations.Traversal.Complete = true
		trial.state.NativeSourceTurn.Director.Queue = append(trial.state.NativeSourceTurn.Director.Queue, NativeSourceBeginSchedulerAction{Actor: s.actor, Cause: ref})
	}
	if err := trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err := validateNativeDiplomaticParticipants(*trial.state); err != nil {
		return err
	}
	if err := s.check(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}

// The dispatcher must arbitrate Reaction before calling this no-body path.
func (s *nativeSourceResolutionSession) finishNativeNegotiationEvent() error {
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing {
		return ErrNativeSourceFrameUnavailable
	}
	current := s.state.NativeSourceTurn.Events.Current
	if current == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if err := validateNativeNegotiationEvent(*s.state, *current); err != nil {
		return err
	}
	trial, err := s.cloneTrial()
	if err != nil {
		return err
	}
	callbacks := nativeNegotiationCallbacks(current.Kind, s.runtime)
	for _, callback := range callbacks[current.CallbackOrdinal+1:] {
		if err := trial.pollContext(); err != nil {
			return err
		}
		if err := enterNativeSourceCallback(trial.state, callback); err != nil {
			return err
		}
	}
	ref, err := CurrentNativeSourceCallbackReference(*trial.state, s.actor, callbacks[len(callbacks)-1])
	if err != nil {
		return err
	}
	row := nativeDiplomaticParticipantFor(trial.state, s.actor)
	n := row.Negotiations
	cycle := n.cycleForEvent(*current)
	if cycle == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if current.Kind != NativeSourceEventReactionMotivation {
		cycle.MotivationResult = &ref
	} else {
		cycle.ReactionResult = &ref
		n.OutstandingProposals--
		// ContinueDiplomacy advances the final valid iterator to end, then still
		// ChooseNewProposal(end). Only that EXTRA reaction terminates the peer.
		if int(cycle.Index) < len(row.BeginCaches.Motivations) {
			if err := trial.chooseNativeProposal(cycle.PeerID, cycle.Index+1); err != nil {
				return err
			}
		} else {
			trial.finishNativeNegotiationTraversal(n, ref)
		}
	}
	if err := trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err := validateNativeDiplomaticParticipants(*trial.state); err != nil {
		return err
	}
	if err := s.check(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}

func (s *nativeSourceResolutionSession) finishNativeNegotiationTraversal(n *NativeSourceNegotiations, cause NativeSourceCallbackReference) {
	if n.OutstandingProposals == 0 {
		n.Traversal.Complete = true
		director := s.state.NativeSourceTurn.Director
		director.Queue = append(director.Queue, NativeSourceBeginSchedulerAction{Actor: s.actor, Cause: cause})
	}
}

func validateNativeNegotiationEvent(s State, event NativeSourceEvent) error {
	row := nativeDiplomaticParticipantFor(&s, event.Actor)
	n := nativeNegotiationsFor(s, event.Actor)
	c := n.cycleForEvent(event)
	if c == nil || n.OutstandingProposals < 1 || row.BeginCaches == nil || c.ReactionResult != nil || int(c.Index) > len(row.BeginCaches.Motivations) {
		return ErrNativeSourceFrameUnavailable
	}
	if event.Kind == NativeSourceEventReactionMotivation && c.ReactionSerial == event.Serial && ((int(c.Index) == len(row.BeginCaches.Motivations) && c.MotivationSerial == 0) || c.MotivationResult != nil && int(c.Index) < len(row.BeginCaches.Motivations)) {
		return nil
	}
	if c.MotivationSerial == event.Serial && c.MotivationResult == nil && int(c.Index) < len(row.BeginCaches.Motivations) && event.Kind == nativeMotivationEvent(row.BeginCaches.Motivations[c.Index].Kind) {
		return nil
	}
	return fmt.Errorf("negotiation event lost actual cycle")
}

func (read *participantValidationRead) validateNativeNegotiationTraversal(row NativeDiplomaticParticipant) error {
	s, r := *read.state, read.runtime
	n := row.Negotiations
	t := n.Traversal
	caches := row.BeginCaches
	if r == nil || r.NativeFairMotivationsVersion != rules.NativeFairMotivationsVersion || n.Callback.EventKind != NativeSourceEventStartNegotiations || n.Callback.Callback != NativeSourceCallbackStartNegotiations || t == nil || caches == nil || caches.MotivationEvaluation == nil || caches.MotivationEvaluation.PolicyVersion != r.NativeFairMotivationsVersion || t.Visits == nil || t.Cycles == nil || len(t.Visits) > 31 || len(t.Cycles) > 31*(len(caches.Motivations)+1) || !reflect.DeepEqual(t.Motivation, caches.MotivationEvaluation.Callback) {
		return fmt.Errorf("invalid negotiation traversal producer")
	}
	if t.ReleasePrimary != nil && r.NativeActorEventsVersion != rules.NativeActorEventsVersion {
		return fmt.Errorf("negotiation PRIMARY archive outside retained-event profile")
	}
	if err := read.validateNativeNegotiationReference(n.Callback, row.PlayerID); err != nil {
		return err
	}
	var visits []NativeNegotiationVisit
	var err error
	if t.Complete {
		visits, err = nativeNegotiationBirthVisits(s, row.PlayerID, n.Callback.PlayerRound, r)
	} else {
		visits, err = nativeNegotiationVisitCohort(context.Background(), s, &row, n.Callback.PlayerRound, r)
	}
	if t.Complete && (err != nil || !reflect.DeepEqual(visits, t.Visits)) {
		// Later contacts are dated by the ordinary bilateral relation, not
		// inferred from a foreign roster or backdated into an older traversal.
		visits, err = nativeNegotiationVisitCohort(context.Background(), s, &row, n.Callback.PlayerRound, r)
		for i, v := range visits {
			if v.Eligible && !nativeProposalOrdinaryContact(s, row.PlayerID, v.PeerID, n.Callback.FrameTurn) {
				for _, g := range row.Greetings.Peers {
					if g.PlayerID == v.PeerID && g.Stamp == nil {
						visits[i].Eligible = false
					}
				}
			}
		}
	}
	if err != nil || !reflect.DeepEqual(visits, t.Visits) {
		return fmt.Errorf("negotiation history lost actual visited cohort")
	}
	if n.Callback.ParticipantInvocation != t.Motivation.ParticipantInvocation || n.Callback.PlayerRound != t.Motivation.PlayerRound || n.Callback.FrameTurn != t.Motivation.FrameTurn || n.Callback.FrameGeneration <= t.Motivation.FrameGeneration || n.Callback.EventSerial <= t.Motivation.EventSerial {
		return fmt.Errorf("negotiation history does not follow its motivation producer")
	}
	frontier := s.NativeSourceTurn.Events
	cursor, err := read.cursor(row.PlayerID)
	if err != nil || cursor == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if cursor.Invocation != n.Callback.ParticipantInvocation {
		current := frontier.Current
		resetOrdinal, _ := nativeSourceCallbackOrdinal(NativeSourceEventBeginTurn, NativeSourceCallbackDiplomatPreparePolicies)
		if !t.Complete || t.Released == nil || cursor.Invocation-1 != n.Callback.ParticipantInvocation || current == nil || current.Kind != NativeSourceEventBeginTurn || current.Actor != row.PlayerID || current.CallbackOrdinal > resetOrdinal {
			return fmt.Errorf("completed negotiation was not retired by the next Begin")
		}
	}
	live, firstLive, err := nativeNegotiationTailFrontier(frontier, row.PlayerID)
	if err != nil {
		return err
	}
	if live[n.Callback.EventSerial] || live[t.Motivation.EventSerial] {
		return fmt.Errorf("negotiation producer is still live")
	}
	if err := validateNativeNegotiationCycles(s, row, r, live, firstLive); err != nil {
		return err
	}
	return validateNativeNegotiationRelease(s, n, live)
}

// A TAIL cannot overtake any older event still in the actual frontier.
// AfterCurrent can place a newer serial between TAILs; do not sort the queue.
func nativeNegotiationTailFrontier(frontier *NativeSourceEventFrontier, actor string) (map[uint64]bool, uint64, error) {
	live := make(map[uint64]bool, len(frontier.Queue)+1)
	firstLive, lastTail := frontier.NextSerial, uint64(0)
	for _, e := range appendLiveProposalEvents(frontier) {
		if e.Serial < lastTail {
			return nil, 0, fmt.Errorf("negotiation child overtook an older event")
		}
		live[e.Serial] = true
		firstLive = min(firstLive, e.Serial)
		if e.Actor == actor && (nativeNegotiationEvent(e.Kind) || nativeProposalLifecycleEvent(e.Kind)) {
			lastTail = e.Serial
		}
	}
	return live, firstLive, nil
}

type nativeNegotiationTailBirth struct {
	first, producer uint64
}

type nativeNegotiationAdvance struct {
	peer       string
	index      uint32
	completion uint64
}

func validateNativeNegotiationCycles(s State, row NativeDiplomaticParticipant, r *rules.RuntimeRules, live map[uint64]bool, firstLive uint64) error {
	n, caches := row.Negotiations, row.BeginCaches
	t, frontier := n.Traversal, s.NativeSourceTurn.Events
	eligible := make([]NativeNegotiationVisit, 0, len(t.Visits))
	slots := map[string]int{}
	for _, v := range t.Visits {
		if v.Eligible {
			eligible = append(eligible, v)
			slots[v.PeerID] = v.NativeIndex
		}
	}
	if len(t.Cycles) < len(eligible) {
		return fmt.Errorf("negotiation history lost its initial cycle wave")
	}

	seen := map[uint64]bool{}
	pendingEvents := map[uint64]NativeSourceEvent{}
	paired := map[uint64]uint64{}
	var births []nativeNegotiationTailBirth
	var advances []nativeNegotiationAdvance
	var results []*NativeSourceCallbackReference
	var pending int32
	var waiting int
	var unansweredShown, lastConsumedTail uint64
	var expected [rules.OriginalMaxPlayers]*uint32
	lastCycleSerial := n.Callback.EventSerial
	for i, c := range t.Cycles {
		slot, ok := slots[c.PeerID]
		end := int(c.Index) == len(caches.Motivations)
		if !ok || int(c.Index) > len(caches.Motivations) || c.ReactionSerial <= lastCycleSerial || (i < len(eligible) && (c.PeerID != eligible[i].PeerID || c.Index != 0)) {
			return fmt.Errorf("invalid negotiation cycle order/birth")
		}
		first := c.ReactionSerial
		if !end {
			if c.MotivationSerial <= lastCycleSerial || c.MotivationSerial+1 != c.ReactionSerial {
				return fmt.Errorf("negotiation motivation lost its paired Reaction")
			}
			first = c.MotivationSerial
		} else if c.MotivationSerial != 0 || c.MotivationResult != nil {
			return fmt.Errorf("end iterator fabricated motivation")
		}
		if i < len(eligible) {
			births = append(births, nativeNegotiationTailBirth{first, n.Callback.EventSerial})
		}
		lastCycleSerial = c.ReactionSerial

		worked := func(serial uint64, kind NativeSourceEventKind, consumed bool) error {
			if serial <= n.Callback.EventSerial || serial >= frontier.NextSerial || seen[serial] || live[serial] == consumed || consumed && serial >= firstLive {
				return fmt.Errorf("negotiation TAIL lost, duplicated, or out of order")
			}
			seen[serial] = true
			if consumed {
				lastConsumedTail = max(lastConsumedTail, serial)
			} else {
				pendingEvents[serial] = NativeSourceEvent{Kind: kind, Actor: row.PlayerID, SubjectID: c.PeerID, NegotiationIndex: copyMapValue(&c.Index), Turn: n.Callback.FrameTurn, PlayerRound: n.Callback.PlayerRound}
			}
			return nil
		}
		check := func(ref *NativeSourceCallbackReference, serial uint64, kind NativeSourceEventKind) error {
			if err := worked(serial, kind, ref != nil); err != nil {
				return err
			}
			if ref == nil {
				return nil // the live event's full binding is checked by the frontier
			}
			callbacks := nativeNegotiationCallbacks(kind, r)
			want := n.Callback
			want.EventSerial, want.EventKind, want.SubjectID, want.FrameGeneration = serial, kind, c.PeerID, ref.FrameGeneration
			if len(callbacks) == 0 {
				return ErrNativeSourceFrameUnavailable
			}
			want.Callback, want.CallbackOrdinal = callbacks[len(callbacks)-1], len(callbacks)-1
			if *ref != want {
				return fmt.Errorf("unbound negotiation result callback")
			}
			results = append(results, ref)
			return nil
		}
		if !end {
			paired[c.ReactionSerial] = c.MotivationSerial
			if err := check(c.MotivationResult, c.MotivationSerial, nativeMotivationEvent(caches.Motivations[c.Index].Kind)); err != nil {
				return err
			}
		}
		if err := check(c.ReactionResult, c.ReactionSerial, NativeSourceEventReactionMotivation); err != nil {
			return err
		}

		completion := c.ReactionResult
		rejected := false
		if o := c.Offer; o != nil {
			if (!end && c.MotivationResult == nil) || c.ReactionResult == nil || !o.terms().valid() {
				return fmt.Errorf("unsupported source offer cycle")
			}
			var motivation diplomacy.DiplomaticMotivationKind
			if !end {
				motivation = caches.Motivations[c.Index].Kind
			}
			if !nativeFairOfferMotivation(o.terms().Kind, motivation) {
				return fmt.Errorf("source offer differs from its producing motivation")
			}
			if err := validateNativeNegotiationOffer(s, n, c, c.ReactionResult.FrameGeneration, live, r); err != nil {
				return err
			}
			if err := validateNativeOfferCycleLineage(row, n, c); err != nil {
				return err
			}
			if err := worked(o.ReadySerial, NativeSourceEventProposalReady, o.Ready); err != nil {
				return err
			}
			if err := worked(o.ShownSerial, NativeSourceEventProposalShown, o.Shown); err != nil {
				return err
			}
			paired[o.ShownSerial] = o.ReadySerial
			births = append(births, nativeNegotiationTailBirth{o.ReadySerial, c.ReactionSerial})
			reply := o.ShownSerial
			if rejection := o.Rejection; rejection != nil {
				if err := worked(rejection.ToggleSerial, NativeSourceEventToggleInitiative, rejection.Toggled); err != nil {
					return err
				}
				if err := worked(rejection.RejectSerial, NativeSourceEventProposalRejected, rejection.Closed != nil); err != nil {
					return err
				}
				paired[rejection.RejectSerial] = rejection.ToggleSerial
				births = append(births, nativeNegotiationTailBirth{rejection.ToggleSerial, o.ShownSerial})
				reply = rejection.RejectSerial
				if rejection.Closed != nil {
					results = append(results, rejection.Closed)
				}
				rejected = true
			}
			if o.ContinueSerial != 0 {
				if err := worked(o.ContinueSerial, NativeSourceEventContinueDiplomacy, o.Continued != nil); err != nil {
					return err
				}
				births = append(births, nativeNegotiationTailBirth{o.ContinueSerial, reply})
			}
			if o.Continued != nil {
				if receipt := nativeSourceReceiptFor(row, o.ProposalID); receipt != nil {
					rejected = receipt.Stage == diplomaticSenderRejected || receipt.Stage == diplomaticThreatRejected
				}
				results = append(results, o.Continued)
			}
			if c.awaitingSourceResponse() {
				waiting++
				unansweredShown = o.ShownSerial
			}
			completion = o.Continued
		}
		expected[slot] = nil
		if completion == nil {
			pending++
			if !end {
				expected[slot] = copyMapValue(&c.Index)
			}
		} else if !end {
			next := c.Index + 1
			if int(next) < len(caches.Motivations) {
				expected[slot] = &next
			}
			if !rejected {
				advances = append(advances, nativeNegotiationAdvance{c.PeerID, next, completion.EventSerial})
			}
		}
	}

	// Continue appends precisely one successor for each nonterminal peer in
	// callback order, not slot order. A rejected peer contributes none.
	sort.Slice(advances, func(i, j int) bool { return advances[i].completion < advances[j].completion })
	successors := t.Cycles[len(eligible):]
	if len(successors) != len(advances) {
		return fmt.Errorf("negotiation history lost or invented a peer successor")
	}
	for i, c := range successors {
		a := advances[i]
		first := c.MotivationSerial
		if first == 0 {
			first = c.ReactionSerial
		}
		if a.peer != c.PeerID || a.index != c.Index || a.completion >= first {
			return fmt.Errorf("negotiation successor is not the producer's actual TAIL")
		}
		births = append(births, nativeNegotiationTailBirth{first, a.completion})
	}
	sort.Slice(births, func(i, j int) bool { return births[i].first < births[j].first })
	priorProducer := n.Callback.EventSerial
	for _, b := range births {
		if b.producer < priorProducer {
			return fmt.Errorf("negotiation TAIL insertions are out of source call order")
		}
		priorProducer = b.producer
	}
	sort.Slice(results, func(i, j int) bool { return results[i].EventSerial < results[j].EventSerial })
	lastGeneration := n.Callback.FrameGeneration
	for _, ref := range results {
		if ref.FrameGeneration <= lastGeneration || ref.FrameGeneration > s.NativeSourceTurn.Generation {
			return fmt.Errorf("negotiation callbacks are out of source execution order")
		}
		lastGeneration = ref.FrameGeneration
	}
	var previous uint64
	for _, e := range appendLiveProposalEvents(frontier) {
		// These paired first callbacks do not enqueue children. In particular,
		// Reaction must see the same proposal inputs as its paired Motivation.
		if prior := paired[e.Serial]; prior != 0 && (live[prior] && previous != prior || !live[prior] && previous != 0) {
			return fmt.Errorf("paired negotiation TAILs were split by another event")
		}
		previous = e.Serial
		if want, ok := pendingEvents[e.Serial]; ok {
			if e.Kind != want.Kind || e.Actor != want.Actor || e.SubjectID != want.SubjectID || e.NegotiationIndex == nil || *e.NegotiationIndex != *want.NegotiationIndex || e.Turn != want.Turn || e.PlayerRound != want.PlayerRound || e.MatchCycle != 0 {
				return fmt.Errorf("pending negotiation child lost its exact event binding")
			}
		} else if e.Actor == row.PlayerID && (nativeNegotiationEvent(e.Kind) || nativeProposalLifecycleEvent(e.Kind)) {
			return fmt.Errorf("negotiation frontier has an unbound child")
		}
	}
	if waiting == 1 && lastConsumedTail != unansweredShown {
		return fmt.Errorf("negotiation TAIL crossed an unanswered Shown callback")
	}
	if waiting > 1 || pending != n.OutstandingProposals || t.Complete != (pending == 0) || !reflect.DeepEqual(caches.LastMotivation, expected) {
		return fmt.Errorf("negotiation outstanding/iterator conservation failed")
	}
	return nil
}

func nativeNegotiationReleaseSlot(s State, actor string) (*NativeSourceSchedulerSlot, error) {
	p, known := playerByIDValue(s, actor)
	scheduler := s.NativeSourceTurn.Scheduler
	if !known || p.NativeIndex == nil || scheduler == nil || *p.NativeIndex < 0 || *p.NativeIndex >= len(scheduler.Slots) {
		return nil, fmt.Errorf("negotiation release lost scheduler")
	}
	return &scheduler.Slots[*p.NativeIndex], nil
}

// A terminal traversal owns one Director action from queue through release.
// The remembered POST is history, not a second dispatch authority.
func validateNativeNegotiationRelease(s State, n *NativeSourceNegotiations, live map[uint64]bool) error {
	t := n.Traversal
	d := s.NativeSourceTurn.Director
	if d == nil {
		return fmt.Errorf("negotiation history lost its Director")
	}
	cause := n.Callback
	if t.Complete {
		var known bool
		cause, known = nativeCompletedNegotiationCause(n)
		if !known {
			return fmt.Errorf("completed negotiation lacks terminal Director cause")
		}
	}
	actions := 0
	for _, a := range d.Queue {
		if a.Actor == cause.Actor {
			actions++
			if a.Cause != cause {
				return fmt.Errorf("rebound negotiation release cause")
			}
		}
	}
	if d.Held != nil && d.Held.Actor == cause.Actor {
		actions++
		if d.Held.Cause != cause || d.Held.SchedulerEventSerial <= cause.EventSerial {
			return fmt.Errorf("rebound held negotiation release")
		}
	}
	if t.ReleasePrimary != nil && t.Released == nil {
		return fmt.Errorf("orphan negotiation release PRIMARY")
	}
	if post := t.Released; post != nil {
		actions++
		ordinal, ok := nativeSourceCallbackOrdinal(NativeSourceEventBeginScheduler, NativeSourceCallbackDirectorReleaseScheduler)
		if !ok || post.CallbackOrdinal != ordinal || post.EventKind != NativeSourceEventBeginScheduler || post.Callback != NativeSourceCallbackDirectorReleaseScheduler || post.Version != cause.Version || post.FrameStage != NativeSourceStageCallback || post.SubjectID != "" || post.MatchCycle != 0 || post.Actor != cause.Actor || post.EventActor != cause.Actor || post.RulesHash != cause.RulesHash || post.ProgramHash != cause.ProgramHash || post.NativeIdentityHash != cause.NativeIdentityHash || post.ParticipantInvocation != cause.ParticipantInvocation || post.PlayerRound != cause.PlayerRound || post.FrameTurn != cause.FrameTurn || post.FrameGeneration <= cause.FrameGeneration || post.FrameGeneration > s.NativeSourceTurn.Generation || post.EventSerial <= cause.EventSerial || post.EventSerial >= s.NativeSourceTurn.Events.NextSerial || live[post.EventSerial] {
			return fmt.Errorf("unbound negotiation release reference")
		}
		slot, err := nativeNegotiationReleaseSlot(s, cause.Actor)
		if err != nil {
			return err
		}
		work := slot.Work
		// Live work is authoritative until game over. Terminal cleanup retires
		// that work; the POST writer retained its actual PRIMARY, not a new grant.
		primary := t.ReleasePrimary
		if work != nil {
			if primary != nil && (work.LastGoalChanges == nil || *primary != *work.LastGoalChanges) {
				return fmt.Errorf("negotiation PRIMARY differs from scheduler")
			}
			primary = work.LastGoalChanges
		} else if !s.Terminal.Ended {
			return fmt.Errorf("negotiation release lost live scheduler work")
		}
		expected := *post
		expected.Callback = NativeSourceCallbackBeginScheduler
		expected.CallbackOrdinal, _ = nativeSourceCallbackOrdinal(expected.EventKind, expected.Callback)
		expected.FrameGeneration--
		if primary == nil || *primary != expected || primary.FrameGeneration <= cause.FrameGeneration {
			return fmt.Errorf("negotiation release has no prior scheduler PRIMARY")
		}
	}
	if !t.Complete && actions != 0 || t.Complete && actions != 1 {
		return fmt.Errorf("negotiation traversal must release exactly once")
	}
	return nil
}

// Diplomat::AtWarCount4326 is the OWN agreement matrix, not observer Map data.
// Source0 has no ordinary declaration agreements; permanent hostility is not one.
func nativeSourceOwnAtWarCount(ctx context.Context, s State, actor string, r *rules.RuntimeRules) (int64, error) {
	if ctx == nil {
		return 0, ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if s.DiplomaticProtocol == nil {
		return 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	if err := validateDiplomaticProtocol(s); err != nil {
		return 0, err
	}
	cohort, err := nativeDiplomaticParticipantCohort(s)
	if err != nil {
		return 0, err
	}
	owner, known := playerByIDValue(s, actor)
	if !known || owner.NativeIndex == nil {
		return 0, ErrNativeSourceFrameUnavailable
	}
	count := int64(0)
	for _, p := range cohort {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		if p.Lifecycle != PlayerActive {
			continue
		}
		if *owner.NativeIndex > 0 && p.ID != actor && *p.NativeIndex > 0 && playersAtWar(s, actor, p.ID) {
			count++
		}
	}
	return count, nil
}

func nativeProposalOrdinaryContact(s State, actor, peer string, turn int) bool {
	rel := relationForPlayers(s, actor, peer)
	return rel != nil && rel.Contact && rel.EstablishedAt > 0 && rel.EstablishedAt <= turn
}

func nativeFairDiplomaticContact(ctx context.Context, s State, actor, peer string, r *rules.RuntimeRules) (bool, error) {
	if r != nil && r.NativeFairMotivationsVersion == rules.NativeFairMotivationsVersion && nativeProposalOrdinaryContact(s, actor, peer, s.Phase.Turn) {
		return true, ctx.Err()
	}
	return nativeSourceHasContactWith(ctx, s, actor, peer, r)
}
