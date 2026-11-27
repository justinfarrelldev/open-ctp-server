package engine

import (
	"context"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Lexical to ProcessMatches in an owned trial. Before the non-final tail,
// classification, pass preparation and matching write only selected Work,
// selected goal evaluations and the current callback ordinal/generation.
// No roster, participant (including foreign death witnesses), world or goal
// origin writer runs here. Only same-actor ProcessMatches FIFO writes may
// inherit this read.
// It is never attached to State or a resolution session.
type matchingPrefixAdmission struct {
	branches               *matchingCycleBranches
	producer               *schedulerProducerFrontier // consumed on first ProcessMatches scheduler input
	actor                  string
	selected               int
	runtime                *rules.RuntimeRules
	participantAdmitted    bool
	disabled               bool
	pinned                 *rules.RuntimeRules
	images                 [2]matchingSlotImage // writer and codec need not normalize to the same value
	header                 NativeSourceTurnState
	frontier               NativeSourceEventFrontier
	generation, nextSerial uint64
}

type matchingSlotImage struct {
	idle     *NativeSourceSchedulerSlot
	registry *NativeSourceSchedulerState
	row      NativeSourceSchedulerSlot // non-work fields of the admitted selected image
}

func newMatchingPrefixAdmission(s *nativeSourceResolutionSession) *matchingPrefixAdmission {
	// A move recorder can surround the run, but the matching handler never
	// reads or writes it. The owned trial and its publication guard remain.
	if s.checkRoots() != nil {
		return nil
	}
	trace := s.state.AIObservationTrace
	if s.ctx != context.Background() || trace != nil && (trace.nuclearExecution != nil || trace.nativeReplyDate != nil) || !schedulerFIFOWithoutProposals(*s.state) {
		return nil
	}
	p, ok := playerByIDValue(*s.state, s.actor)
	if !ok || p.NativeIndex == nil {
		return nil
	}
	for _, other := range s.state.Players {
		if other.ID != p.ID && other.NativeIndex != nil && *other.NativeIndex == *p.NativeIndex {
			return nil
		}
	}
	return &matchingPrefixAdmission{actor: s.actor, selected: *p.NativeIndex, runtime: s.runtime}
}

func (b *matchingPrefixAdmission) acceptHeader(s State, r *rules.RuntimeRules) bool {
	if b == nil || b.disabled {
		return false
	}
	b.disabled = !b.withinMatchingWrites(s, r)
	return !b.disabled
}

func (b *matchingPrefixAdmission) withinMatchingWrites(s State, r *rules.RuntimeRules) bool {
	if r == nil {
		return false
	}
	if r != b.runtime && r != b.pinned {
		if !rules.EqualRuntimeRules(r, b.runtime) {
			return false
		}
		b.pinned = r
	}
	h := s.NativeSourceTurn
	if h == nil || h.Events == nil || h.Scheduler == nil || b.selected < 0 || b.selected >= len(h.Scheduler.Slots) {
		return false
	}
	// Entry/consume may move only our ProcessMatches event. In particular no
	// other actor can lose a waiting Sort serial, army birth, proposal, or
	// PlayerBegin invocation witness. An older unrelated queue head stays cold.
	f := *h.Events
	if h.Actor != b.actor || f.SelectedActor != b.actor || f.Combat != nil || f.Founding != nil && !f.Founding.Killed || f.Pause != "" {
		return false
	}
	if c := f.Current; c != nil && (c.Kind != NativeSourceEventProcessMatches || c.Actor != b.actor) {
		return false
	}
	for _, event := range f.Queue {
		if event.Kind != NativeSourceEventProcessMatches || event.Actor != b.actor {
			return false
		}
	}
	f.Current, f.Queue, f.Consumed, f.NextSerial = nil, nil, 0, 0
	header := *h
	header.Scheduler, header.Events = nil, nil
	header.EnteredRevision, header.EnteredSequence, header.Stage, header.Generation = 0, 0, "", 0
	if h.Generation < b.generation || h.Events.NextSerial < b.nextSerial || !reflect.DeepEqual(&header, &b.header) || !reflect.DeepEqual(&f, &b.frontier) {
		b.images = [2]matchingSlotImage{}
		b.participantAdmitted = false
		b.header, b.frontier = header, f
	}
	b.generation, b.nextSerial = h.Generation, h.Events.NextSerial
	return true
}

func (b *matchingPrefixAdmission) scheduler(s State, r *rules.RuntimeRules) error {
	if !b.acceptHeader(s, r) {
		return validateNativeSourceSchedulerState(s, r)
	}
	producer := b.producer
	b.producer = nil
	h := s.NativeSourceTurn
	row := h.Scheduler.Slots[b.selected]
	work := row.Work
	row.Work = nil
	// Copy writers can normalize fields outside the declared write set. Match
	// the actual idle images, not a revision or actor. The private slot writer
	// mutates Work and goal evaluations, never the goal origins, sequence set,
	// archive identities or transport ledger. Different representations must
	// each pass cold admission before they can be transferred.
	image := matchingSlotImage{registry: h.Scheduler, row: row, idle: b.branches.idleImage(h.Scheduler)}
	found := false
	for i := range b.images {
		if b.images[i].registry == image.registry && sameMatchingGoalRows(b.images[i].row, row) {
			found = true
			break
		}
	}
	if !found {
		for _, prior := range b.images {
			if prior.matches(image) {
				found = true
				break
			}
		}
		if !found {
			read := participantValidationRead{state: &s, runtime: r}
			if err := producer.scheduler(&read); err != nil {
				return err
			}
		}
		b.images[1], b.images[0] = b.images[0], image
		if !found {
			return nil
		}
	}
	if row.InitialSquadBirths != nil {
		if err := validateNativeInitialBirthWork(row.InitialSquadBirths, work); err != nil {
			return err
		}
	}
	// Actor, invocation and source round did not change. Equality-sensitive
	// foreign matching proofs still observe the actual FIFO and generation.
	return validateParticipantAndFIFOSlots(s, r, b.selected)
}

func (b *matchingPrefixAdmission) turn(s State, r *rules.RuntimeRules) error {
	if err := validateNativeSourceTurnBeforeScheduler(s, r); err != nil {
		return err
	}
	if err := b.scheduler(s, r); err != nil {
		return err
	}
	return validateNativeSourceTurnAfterScheduler(s, r)
}

func (b *matchingPrefixAdmission) reference(s *nativeSourceResolutionSession, kind NativeSourceCallbackKind) (NativeSourceCallbackReference, error) {
	if b == nil {
		return CurrentNativeSourceCallbackReference(*s.state, s.actor, kind)
	}
	r, err := readOnlyRuntimeForState(*s.state)
	if err != nil {
		return NativeSourceCallbackReference{}, err
	}
	if err := b.turn(*s.state, r); err != nil {
		return NativeSourceCallbackReference{}, err
	}
	return callbackReferenceForValidatedTurn(*s.state, s.actor, kind, r)
}

// The selected writer can replace evaluations independently of its idle
// container. Keep the exact goal comparison even for a known registry.
func sameMatchingGoalRows(a, b NativeSourceSchedulerSlot) bool {
	if !equalHistoricalGoals(a.Goals, b.Goals) || !equalHistoricalGoals(a.NewGoals, b.NewGoals) {
		return false
	}
	a.Goals, b.Goals, a.NewGoals, b.NewGoals = nil, nil, nil, nil
	return reflect.DeepEqual(a, b)
}

func (a matchingSlotImage) matches(b matchingSlotImage) bool {
	if a.idle == nil || a.idle != b.idle || !sameMatchingGoalRows(a.row, b.row) {
		return false
	}
	x, y := *a.registry, *b.registry
	x.Slots, y.Slots = nil, nil
	return reflect.DeepEqual(x, y)
}

func (b *matchingPrefixAdmission) publish(world *State, h *NativeSourceTurnState, r *rules.RuntimeRules) error {
	candidate := *world
	candidate.NativeSourceTurn = h
	if err := b.turn(candidate, r); err != nil {
		return err
	}
	world.NativeSourceTurn = h
	return nil
}

func (b *matchingPrefixAdmission) enterMatchResources(state *State) error {
	if b == nil {
		return enterNativeSourceCallback(state, NativeSourceCallbackMatchResources)
	}
	return advanceCallbackOrdinal(state, NativeSourceCallbackMatchResources, func(actor string, r *rules.RuntimeRules) error {
		if err := b.turn(*state, r); err != nil {
			return err
		}
		return enterFrameValidatingCandidate(context.Background(), state, NativeSourceStageCallback, actor, r, b.turn)
	})
}

func (b *matchingPrefixAdmission) checkMatchResources(s *nativeSourceResolutionSession, ref NativeSourceCallbackReference) error {
	actual, err := b.reference(s, NativeSourceCallbackMatchResources)
	if err != nil {
		return err
	}
	if actual != ref {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}

func (b *matchingPrefixAdmission) participantInputs(s State, actor string, r *rules.RuntimeRules) error {
	if !b.acceptHeader(s, r) || actor != b.actor {
		return nativeSourceMatchParticipantInputs(s, actor, r)
	}
	// The source nuclear, rush, readiness, gold and Gaia checks read nation,
	// city, physical roster, peer regard and cursor data, not matching work.
	// The only live frame joins are the admitted monotone historical bounds
	// (a ProcessMatches frame cannot be a transient Begin cursor witness).
	// This stores neither a policy result nor an executable opportunity.
	if !b.participantAdmitted {
		if err := nativeSourceMatchParticipantInputs(s, actor, r); err != nil {
			return err
		}
		b.participantAdmitted = true
	}
	return nil
}
