package engine

import (
	"context"
	"errors"
	"fmt"
	"reflect"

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
	Motivation NativeSourceCallbackReference  `json:"motivation"`
	Visits     []NativeNegotiationVisit       `json:"visits"`
	Cycles     []NativeNegotiationCycle       `json:"cycles"`
	Complete   bool                           `json:"complete"`
	Released   *NativeSourceCallbackReference `json:"released,omitempty"`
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
		for i := range t.Cycles {
			t.Cycles[i].MotivationResult = copyMapValue(t.Cycles[i].MotivationResult)
			t.Cycles[i].ReactionResult = copyMapValue(t.Cycles[i].ReactionResult)
			if offer := t.Cycles[i].Offer; offer != nil {
				owned := *offer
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
	if e.PolicyVersion != r.NativeFairMotivationsVersion || len(e.Unavailable) != 0 || e.Callback.ParticipantInvocation != cursor.Invocation || e.Callback.PlayerRound != *cursor.SourceRound || e.Callback.FrameTurn != s.Phase.Turn {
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
	birth, err := nativeNegotiationBirthVisits(s, row.PlayerID, *cursor.SourceRound, r)
	if err != nil || !reflect.DeepEqual(visits, birth) {
		return nil, fmt.Errorf("live negotiation visits no longer match the supported birth cohort: %w", ErrNativeSourceTurnCallbacksUnavailable)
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

// These facts are stable during the supported no-proposal traversal. A later
// Begin retires this compartment before replacing its motivation producer.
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
			return nil, ErrNativeSourceTurnCallbacksUnavailable
		}
		if p.ID == actor || *p.NativeIndex == 0 {
			continue
		}
		contact, err := nativeSourceHasContactWith(ctx, s, actor, p.ID, r)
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
		visits = append(visits, NativeNegotiationVisit{PeerID: p.ID, NativeIndex: *p.NativeIndex, Eligible: contact && greeted})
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
func (s *nativeSourceResolutionSession) runNegotiationMotivationEvent() error {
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
	if err := validateNativeNegotiationEvent(*s.state, *current, s.runtime); err != nil {
		return err
	}
	assessment, err := nativeNegotiationAssessment(s.ctx, *s.state, *current, s.runtime)
	if err != nil {
		return err
	}
	winner, complete := diplomacy.ChooseOriginalProposalCandidate(assessment)
	if !complete || winner != nil && (current.Kind == NativeSourceEventReactionMotivation || !nativeSourceProposalTransportSupports(winner)) {
		return fmt.Errorf("applicable source proposal recipe unavailable: %w", ErrNativeSourceTurnCallbacksUnavailable)
	}
	trial, err := s.cloneTrial()
	if err != nil {
		return err
	}
	callbacks := nativeNegotiationCallbacks(current.Kind, s.runtime)
	for _, callback := range callbacks[1:] {
		if err := trial.ctx.Err(); err != nil {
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
	var cycle *NativeNegotiationCycle
	for i := range n.Traversal.Cycles {
		if n.Traversal.Cycles[i].ReactionSerial == current.Serial || n.Traversal.Cycles[i].MotivationSerial == current.Serial {
			cycle = &n.Traversal.Cycles[i]
		}
	}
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
		} else if n.OutstandingProposals == 0 {
			n.Traversal.Complete = true
			trial.state.NativeSourceTurn.Director.Queue = append(trial.state.NativeSourceTurn.Director.Queue, NativeSourceBeginSchedulerAction{Actor: s.actor, Cause: ref})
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

func validateNativeNegotiationEvent(s State, event NativeSourceEvent, r *rules.RuntimeRules) error {
	row := nativeDiplomaticParticipantFor(&s, event.Actor)
	if row == nil || row.Negotiations == nil || row.Negotiations.Traversal == nil || event.NegotiationIndex == nil {
		return ErrNativeSourceFrameUnavailable
	}
	for _, c := range row.Negotiations.Traversal.Cycles {
		if c.PeerID != event.SubjectID || c.Index != *event.NegotiationIndex {
			continue
		}
		if event.Kind == NativeSourceEventReactionMotivation && c.ReactionSerial == event.Serial && c.ReactionResult == nil && (c.MotivationSerial == 0 || c.MotivationResult != nil) {
			return nil
		}
		if event.Kind != NativeSourceEventReactionMotivation && c.MotivationSerial == event.Serial && c.MotivationResult == nil && int(c.Index) < len(row.BeginCaches.Motivations) && event.Kind == nativeMotivationEvent(row.BeginCaches.Motivations[c.Index].Kind) {
			return nil
		}
	}
	return fmt.Errorf("negotiation event lost actual cycle")
}

func validateNativeNegotiationTraversal(s State, row NativeDiplomaticParticipant, r *rules.RuntimeRules) error {
	n := row.Negotiations
	t := n.Traversal
	caches := row.BeginCaches
	if r == nil || r.NativeFairMotivationsVersion != rules.NativeFairMotivationsVersion || n.Callback.EventKind != NativeSourceEventStartNegotiations || n.Callback.Callback != NativeSourceCallbackStartNegotiations || t == nil || caches == nil || caches.MotivationEvaluation == nil || caches.MotivationEvaluation.PolicyVersion != r.NativeFairMotivationsVersion || t.Visits == nil || t.Cycles == nil || len(t.Visits) > 31 || len(t.Cycles) > 31*(len(caches.Motivations)+1) || !reflect.DeepEqual(t.Motivation, caches.MotivationEvaluation.Callback) || len(caches.MotivationEvaluation.Unavailable) != 0 {
		return fmt.Errorf("invalid negotiation traversal producer")
	}
	if err := validateNativeNegotiationReference(s, n.Callback, row.PlayerID, r); err != nil {
		return err
	}
	var visits []NativeNegotiationVisit
	var err error
	if t.Complete {
		visits, err = nativeNegotiationBirthVisits(s, row.PlayerID, n.Callback.PlayerRound, r)
	} else {
		visits, err = nativeNegotiationVisitCohort(context.Background(), s, &row, n.Callback.PlayerRound, r)
	}
	if err != nil || !reflect.DeepEqual(visits, t.Visits) {
		return fmt.Errorf("negotiation history lost actual visited cohort")
	}
	if n.Callback.ParticipantInvocation != t.Motivation.ParticipantInvocation || n.Callback.PlayerRound != t.Motivation.PlayerRound || n.Callback.FrameTurn != t.Motivation.FrameTurn || n.Callback.FrameGeneration <= t.Motivation.FrameGeneration || n.Callback.EventSerial <= t.Motivation.EventSerial {
		return fmt.Errorf("negotiation history does not follow its motivation producer")
	}
	frontier := s.NativeSourceTurn.Events
	cursor, err := nativeParticipantCursorFor(s, row.PlayerID, r)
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
	children := make([]NativeSourceEvent, 0)
	live := make(map[uint64]bool, len(frontier.Queue)+1)
	var lastTail uint64
	read := func(e NativeSourceEvent) error {
		live[e.Serial] = true
		// Validate order relative to each negotiation TAIL, not a global
		// serial sort: newer AfterCurrent work may still enter ahead of it.
		if e.Serial < lastTail {
			return fmt.Errorf("negotiation child overtook an older event")
		}
		if e.Actor == row.PlayerID {
			if nativeNegotiationEvent(e.Kind) {
				children = append(children, e)
				lastTail = e.Serial
			} else if nativeProposalLifecycleEvent(e.Kind) {
				lastTail = e.Serial
			}
		}
		return nil
	}
	if e := frontier.Current; e != nil {
		if err := read(*e); err != nil {
			return err
		}
	}
	for _, e := range frontier.Queue {
		if err := read(e); err != nil {
			return err
		}
	}
	if live[n.Callback.EventSerial] || live[t.Motivation.EventSerial] {
		return fmt.Errorf("negotiation producer is still live")
	}
	lastGeneration := n.Callback.FrameGeneration
	pendingIndex := 0
	next := map[string]uint32{}
	eligible := make([]NativeNegotiationVisit, 0, len(visits))
	for _, v := range visits {
		if v.Eligible {
			eligible = append(eligible, v)
		}
	}
	if len(t.Cycles) < len(eligible) || len(eligible) == 0 && len(t.Cycles) != 0 {
		return fmt.Errorf("negotiation history lost its initial cycle wave")
	}
	pending := int32(0)
	pendingPeer := map[string]bool{}
	terminalReject := ""
	offered := false
	seen := map[uint64]bool{}
	lastSerial := n.Callback.EventSerial
	expected := [rules.OriginalMaxPlayers]*uint32{}
	for i, c := range t.Cycles {
		// In the no-proposal loop each completed reaction adds the next
		// cycle at TAIL. Each wave therefore retains the initial peer order.
		visit := eligible[i%len(eligible)]
		slot := visit.NativeIndex
		if c.PeerID != visit.PeerID || c.Index != next[c.PeerID] || int(c.Index) > len(caches.Motivations) || pendingPeer[c.PeerID] || c.ReactionSerial <= lastSerial || seen[c.ReactionSerial] {
			return fmt.Errorf("invalid negotiation cycle order/birth")
		}
		seen[c.ReactionSerial] = true
		next[c.PeerID]++
		if int(c.Index) < len(caches.Motivations) {
			if c.MotivationSerial <= lastSerial || c.MotivationSerial+1 != c.ReactionSerial || seen[c.MotivationSerial] {
				return fmt.Errorf("negotiation motivation lost actual tail")
			}
			seen[c.MotivationSerial] = true
			expected[slot] = copyMapValue(&c.Index)
		} else if c.MotivationSerial != 0 || c.MotivationResult != nil {
			return fmt.Errorf("end iterator fabricated motivation")
		}
		lastSerial = c.ReactionSerial
		check := func(ref *NativeSourceCallbackReference, serial uint64, kind NativeSourceEventKind) error {
			if serial >= frontier.NextSerial {
				return fmt.Errorf("negotiation child serial beyond frontier")
			}
			if ref == nil {
				if pendingIndex == len(children) {
					return fmt.Errorf("pending negotiation child missing")
				}
				e := children[pendingIndex]
				if e.Serial != serial || e.Kind != kind || e.SubjectID != c.PeerID || e.NegotiationIndex == nil || *e.NegotiationIndex != c.Index || e.Turn != n.Callback.FrameTurn || e.PlayerRound != n.Callback.PlayerRound || e.MatchCycle != 0 {
					return fmt.Errorf("negotiation children not in actual FIFO order")
				}
				pendingIndex++
				return nil
			}
			callbacks := nativeNegotiationCallbacks(kind, r)
			if pendingIndex != 0 || live[serial] || len(callbacks) == 0 || ref.Version != rules.NativeSourceEventsVersion || ref.FrameStage != NativeSourceStageCallback || ref.MatchCycle != 0 || ref.CallbackOrdinal != len(callbacks)-1 || ref.EventSerial != serial || ref.SubjectID != c.PeerID || ref.Callback != callbacks[len(callbacks)-1] || ref.EventKind != kind || ref.Actor != row.PlayerID || ref.EventActor != row.PlayerID || ref.ParticipantInvocation != n.Callback.ParticipantInvocation || ref.PlayerRound != n.Callback.PlayerRound || ref.FrameTurn != n.Callback.FrameTurn || ref.RulesHash != s.Rules.ContentHash || ref.ProgramHash != t.Motivation.ProgramHash || ref.NativeIdentityHash != row.NativeIdentityHash || ref.FrameGeneration <= lastGeneration || ref.FrameGeneration > s.NativeSourceTurn.Generation {
				return fmt.Errorf("unbound negotiation result callback")
			}
			lastGeneration = ref.FrameGeneration
			return nil
		}
		if c.MotivationSerial != 0 {
			if err := check(c.MotivationResult, c.MotivationSerial, nativeMotivationEvent(caches.Motivations[c.Index].Kind)); err != nil {
				return err
			}
		}
		if err := check(c.ReactionResult, c.ReactionSerial, NativeSourceEventReactionMotivation); err != nil {
			return err
		}
		if c.Offer != nil {
			if offered || len(eligible) != 1 || c.MotivationResult == nil || caches.Motivations[c.Index].Kind != diplomacy.MotivationDesireGold || c.ReactionResult == nil {
				return fmt.Errorf("unsupported source offer cycle")
			}
			offered = true
			if err := validateNativeNegotiationOffer(s, n, c, lastGeneration, live, r); err != nil {
				return err
			}
			if c.Offer.Continued != nil {
				if row.EndEmbargoOutcome == nil || *row.EndEmbargoOutcome != *c.Offer.Continued {
					return fmt.Errorf("consumed offer lost its retained timeout outcome")
				}
				if c.Offer.Rejection != nil {
					if i != len(t.Cycles)-1 {
						return fmt.Errorf("source rejection must not queue another motivation cycle")
					}
					terminalReject = c.PeerID
				}
				lastGeneration = c.Offer.Continued.FrameGeneration
				lastSerial = c.Offer.ContinueSerial
			} else {
				lastSerial = c.Offer.ShownSerial
			}
		}
		if c.ReactionResult == nil || (c.Offer != nil && c.Offer.Continued == nil) {
			pending++
			pendingPeer[c.PeerID] = true
		} else if int(c.Index) < len(caches.Motivations) {
			if int(c.Index+1) < len(caches.Motivations) {
				v := c.Index + 1
				expected[slot] = &v
			} else {
				expected[slot] = nil
			}
		}
	}
	for _, visit := range eligible {
		if visit.PeerID != terminalReject && !pendingPeer[visit.PeerID] && next[visit.PeerID] != uint32(len(caches.Motivations)+1) {
			return fmt.Errorf("peer completed without end reaction")
		}
	}
	if pendingIndex != len(children) || pending != n.OutstandingProposals || t.Complete != (pending == 0) || !reflect.DeepEqual(caches.LastMotivation, expected) {
		return fmt.Errorf("negotiation outstanding/iterator conservation failed")
	}
	return validateNativeNegotiationRelease(s, n, live)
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
	if post := t.Released; post != nil {
		actions++
		ordinal, ok := nativeSourceCallbackOrdinal(NativeSourceEventBeginScheduler, NativeSourceCallbackDirectorReleaseScheduler)
		if !ok || post.CallbackOrdinal != ordinal || post.EventKind != NativeSourceEventBeginScheduler || post.Callback != NativeSourceCallbackDirectorReleaseScheduler || post.Version != cause.Version || post.FrameStage != NativeSourceStageCallback || post.SubjectID != "" || post.MatchCycle != 0 || post.Actor != cause.Actor || post.EventActor != cause.Actor || post.RulesHash != cause.RulesHash || post.ProgramHash != cause.ProgramHash || post.NativeIdentityHash != cause.NativeIdentityHash || post.ParticipantInvocation != cause.ParticipantInvocation || post.PlayerRound != cause.PlayerRound || post.FrameTurn != cause.FrameTurn || post.FrameGeneration <= cause.FrameGeneration || post.FrameGeneration > s.NativeSourceTurn.Generation || post.EventSerial <= cause.EventSerial || post.EventSerial >= s.NativeSourceTurn.Events.NextSerial || live[post.EventSerial] {
			return fmt.Errorf("unbound negotiation release reference")
		}
		player, known := playerByIDValue(s, cause.Actor)
		scheduler := s.NativeSourceTurn.Scheduler
		if !known || player.NativeIndex == nil || scheduler == nil || *player.NativeIndex < 0 || *player.NativeIndex >= len(scheduler.Slots) {
			return fmt.Errorf("negotiation release lost scheduler")
		}
		work := scheduler.Slots[*player.NativeIndex].Work
		if work == nil || work.LastGoalChanges == nil || work.LastGoalChanges.EventSerial != post.EventSerial || work.LastGoalChanges.FrameGeneration >= post.FrameGeneration || work.LastGoalChanges.FrameGeneration <= cause.FrameGeneration {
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
			return 0, ErrNativeSourceTurnCallbacksUnavailable
		}
		if *owner.NativeIndex > 0 && p.ID != actor && *p.NativeIndex > 0 && playersAtWar(s, actor, p.ID) {
			count++
		}
	}
	return count, nil
}
