package engine

import (
	"context"
	"reflect"
	"slices"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// One detached BeginScheduler PRE/PRIMARY/POST writer and its first
// ProcessMatches input. Its only body writes are the selected slot and the
// nuclear consideration / Director release fields. It never writes the map,
// sight, rosters, actor cursors or work CAS. Each new scheduler writer/codec
// image supplies its actual slot differences; a matching/ownership clock or
// queue change outside this producer drops the proof. Never pass it to a
// factory or use it for final MatchResources actions (those can write cities,
// armies and live work dependencies).
//
// The foreign row borrows are safe only because the actual producer never
// mutates those rows in place. A pointer alone cannot open this frontier.
type schedulerProducerFrontier struct {
	trial         *nativeSourceResolutionSession
	selected      int
	runtime       *rules.RuntimeRules
	admitted      *NativeSourceTurnState
	foreignQueue  []NativeSourceEvent
	revision      int64
	sequence      int64
	selectedDirty bool
	disabled      bool
}

func newSchedulerProducerFrontier(origin context.Context, trial *nativeSourceResolutionSession) *schedulerProducerFrontier {
	if origin != context.Background() || trial.ctx != context.Background() || !trial.processing || trial.checkRoots() != nil || !schedulerFIFOWithoutProposals(*trial.state) {
		return nil
	}
	h := trial.state.NativeSourceTurn
	current := h.Events.Current
	if current == nil || current.Kind != NativeSourceEventBeginScheduler || current.Actor != trial.actor || h.Director == nil || h.Director.Held == nil || h.Director.Held.Actor != trial.actor || h.Director.Held.SchedulerEventSerial != current.Serial {
		return nil
	}
	p, ok := playerByIDValue(*trial.state, trial.actor)
	if !ok || p.NativeIndex == nil || *p.NativeIndex < 0 || *p.NativeIndex >= rules.OriginalMaxPlayers {
		return nil
	}
	for _, other := range trial.state.Players {
		if other.ID != trial.actor && other.NativeIndex != nil && *other.NativeIndex == *p.NativeIndex {
			return nil
		}
	}
	return &schedulerProducerFrontier{trial: trial, selected: *p.NativeIndex}
}

func (p *schedulerProducerFrontier) ownsEvent(e NativeSourceEvent) bool {
	return e.Actor == p.trial.actor && (e.Kind == NativeSourceEventBeginScheduler || e.Kind == NativeSourceEventProcessMatches)
}

func (p *schedulerProducerFrontier) accepts(s State) bool {
	if p == nil || p.disabled || p.trial.ctx != context.Background() || s.NativeSourcePreflight || !schedulerFIFOWithoutProposals(s) {
		return false
	}
	h := s.NativeSourceTurn
	e := h.Events
	return h.Actor == p.trial.actor && e.SelectedActor == p.trial.actor && len(h.Scheduler.Slots) == rules.OriginalMaxPlayers &&
		e.Combat == nil && (e.Founding == nil || e.Founding.Killed) && e.Pause == "" &&
		(h.Stage == NativeSourceStageDispatch || h.Stage == NativeSourceStageCallback) &&
		(e.Current == nil || p.ownsEvent(*e.Current) && e.Current.SubjectID == "")
}

func (p *schedulerProducerFrontier) dirtySlots(s State, r *rules.RuntimeRules) (uint32, bool) {
	if !p.accepts(s) || p.admitted == nil || !rules.EqualRuntimeRules(r, p.runtime) {
		return 0, false
	}
	h, old := s.NativeSourceTurn, p.admitted
	if h.Generation < old.Generation || h.Events.NextSerial < old.Events.NextSerial || s.Revision != p.revision || s.EventSequence != p.sequence ||
		h.Events.LegacyTriggerLinkVersion != old.Events.LegacyTriggerLinkVersion || !reflect.DeepEqual(h.Events.Founding, old.Events.Founding) || !sameSchedulerProducerHeader(old, h) {
		return 0, false
	}
	// Preserve the order, identities and arguments of every non-producer
	// witness, including waiting Sort and pending CreatedArmy/CreateUnit rows.
	i := 0
	for _, e := range h.Events.Queue {
		if p.ownsEvent(e) && e.Kind == NativeSourceEventProcessMatches && e.SubjectID == "" {
			continue
		}
		if i == len(p.foreignQueue) || !reflect.DeepEqual(e, p.foreignQueue[i]) {
			return 0, false
		}
		i++
	}
	if i != len(p.foreignQueue) {
		return 0, false
	}
	// PRIMARY marks selected Work before the first in-place mutation. A
	// writer/codec can also normalize a row without a body write. Historical
	// clocks are monotone; exact work heads and pending FIFO bindings are not.
	dirty := generationDependentSlots(old)
	if p.selectedDirty {
		dirty |= 1 << p.selected
	}
	if h.Scheduler != old.Scheduler {
		for i := range h.Scheduler.Slots {
			if dirty&(1<<i) == 0 && !samePhysicalValue(reflect.ValueOf(&old.Scheduler.Slots[i]), reflect.ValueOf(&h.Scheduler.Slots[i])) {
				dirty |= 1 << i
			}
		}
	}
	return dirty, true
}

// The BeginScheduler body does not write any other turn data. In particular
// a codec change to empire bounds, host context or source identity cannot
// be assumed to have the same scheduler dependencies.
func sameSchedulerProducerHeader(old, next *NativeSourceTurnState) bool {
	want := *old
	want.Stage, want.Generation = next.Stage, next.Generation
	want.EnteredRevision, want.EnteredSequence = next.EnteredRevision, next.EnteredSequence
	want.Events, want.Scheduler, want.Director = next.Events, next.Scheduler, next.Director
	return samePhysicalValue(reflect.ValueOf(&want), reflect.ValueOf(next))
}

func (p *schedulerProducerFrontier) remember(s State, r *rules.RuntimeRules) {
	h := *s.NativeSourceTurn
	events := *h.Events
	h.Events = &events
	p.admitted, p.runtime = &h, r
	p.revision, p.sequence = s.Revision, s.EventSequence
	p.foreignQueue = slices.DeleteFunc(slices.Clone(events.Queue), func(e NativeSourceEvent) bool {
		return p.ownsEvent(e) && e.Kind == NativeSourceEventProcessMatches && e.SubjectID == ""
	})
}

// PRE and POST write specific nuclear/traversal records. Only compare the
// additional codec change here, not those already classified body writes.
func (s *nativeSourceResolutionSession) renewSchedulerProducerDiplomacy() error {
	before := s.state.NativeDiplomacy
	if err := s.renewOwnedDiplomacy(); err != nil {
		return err
	}
	if a := s.callbackDispatchAdmission(); a != nil && a.producer != nil && !samePhysicalValue(reflect.ValueOf(before), reflect.ValueOf(s.state.NativeDiplomacy)) {
		a.producer.disabled = true
	}
	return nil
}

func (p *schedulerProducerFrontier) beginSelectedWorkWrite() {
	if p != nil {
		p.selectedDirty = true
	}
}

func (p *schedulerProducerFrontier) scheduler(read *participantValidationRead) error {
	s := *read.state
	if !p.accepts(s) {
		if p != nil {
			p.disabled = true
		}
		return read.validateNativeSourceSchedulerState()
	}
	dirty, ok := p.dirtySlots(s, read.runtime)
	if !ok {
		if p.admitted != nil {
			p.disabled = true
		}
		if err := read.validateNativeSourceSchedulerState(); err != nil {
			return err
		}
		if !p.disabled {
			p.remember(s, read.runtime)
		}
		return nil
	}
	return read.validateSchedulerAfterSlotWrites(&dirty)
}

func (p *schedulerProducerFrontier) validateRead(read *participantValidationRead) error {
	if p == nil || read.runtime == nil || !p.accepts(*read.state) {
		if p != nil {
			p.disabled = true
		}
		return read.validateNativeSourceTurn()
	}
	if err := read.validateNativeSourceTurnBeforeScheduler(); err != nil {
		return err
	}
	if err := p.scheduler(read); err != nil {
		return err
	}
	return read.validateNativeSourceTurnAfterScheduler()
}

func (p *schedulerProducerFrontier) validateTurn(state State, r *rules.RuntimeRules) error {
	read := participantValidationRead{state: &state, runtime: r}
	return p.validateRead(&read)
}

func (p *schedulerProducerFrontier) publish(world *State, h *NativeSourceTurnState, r *rules.RuntimeRules) error {
	candidate := *world
	candidate.NativeSourceTurn = h
	if err := p.validateTurn(candidate, r); err != nil {
		return err
	}
	world.NativeSourceTurn = h
	return nil
}

func (p *schedulerProducerFrontier) beginProcessMatches() error {
	state := p.trial.state
	if !p.accepts(*state) {
		return p.trial.beginPrivateWriterSuccessor()
	}
	r, err := readOnlyRuntimeForState(*state)
	if err != nil {
		return err
	}
	if r == nil || r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion {
		return ErrNativeSourceFrameUnavailable
	}
	if err := p.validateTurn(*state, r); err != nil {
		return err
	}
	return beginValidatedNativeSourceEvent(state, r, clonePrivateWriterSuccessor, p.publish, p.trial)
}
