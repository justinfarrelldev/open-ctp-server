package engine

import (
	"context"
	"maps"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Closed dispatch has two scheduler scopes: a known admitted raw input and a
// writer successor. A successor may change physical, sight or participant
// facts shared across slots, so it replays every slot that reads those facts.
// Nobody outside the dispatcher receives a frontier. In particular, pin and
// reference equality are not evidence from which to open one.
type closedDispatchAdmission struct {
	session  *nativeSourceResolutionSession
	admitted *NativeSourceTurnState
	slotRoot *State
	slots    *schedulerSlotCertificates
	producer *schedulerProducerFrontier
}

func openClosedDispatchAdmission(ctx context.Context, s *nativeSourceResolutionSession) *closedDispatchAdmission {
	if ctx != context.Background() || s == nil || s.ctx != context.Background() {
		return nil
	}
	a := &closedDispatchAdmission{session: s}
	if s.canUseActorSavepoint() && !s.sources.actorWriter.tiles.escaped {
		a.slotRoot, a.slots = s.state, &s.sources.actorWriter.slots
	}
	return a
}

// A detached trial may borrow the dispatcher's read path, but must not
// re-open an escaped, rebound or replaced ingress writer.
func (a *closedDispatchAdmission) ownsSlotRead() bool {
	if a == nil || a.slots == nil {
		return false
	}
	s := a.session
	if s.state != a.slotRoot || !s.canUseActorSavepoint() || s.sources.actorWriter.tiles.escaped || a.slots != &s.sources.actorWriter.slots {
		a.slots, a.slotRoot = nil, nil
		return false
	}
	return true
}

func (a *closedDispatchAdmission) active() bool {
	return a != nil && a.session.ctx == context.Background()
}

// Retain only a raw input that the dispatcher just admitted. The consumer
// must be the first read of the handler, before any body, factory or codec.
// Header identity is a rejection check, not the source of that admission.
func (a *closedDispatchAdmission) bindInput(read callbackInputRead) {
	if a.active() && bool(read) {
		a.admitted = a.session.state.NativeSourceTurn
	}
}

func (a *closedDispatchAdmission) invalidateInput() {
	if a != nil {
		a.admitted = nil
	}
}

func (a *closedDispatchAdmission) inputReference(s *nativeSourceResolutionSession, kind NativeSourceCallbackKind) (NativeSourceCallbackReference, *rules.RuntimeRules, error) {
	if a == nil {
		return currentSourceReferenceAndRules(*s.state, s.actor, kind)
	}
	admitted := a.admitted
	a.invalidateInput()
	if a.active() && a.session == s && admitted != nil && admitted == s.state.NativeSourceTurn {
		pinned, err := readOnlyRuntimeForState(*s.state)
		if err != nil {
			return NativeSourceCallbackReference{}, nil, err
		}
		if rules.EqualRuntimeRules(pinned, s.runtime) {
			ref, err := callbackReferenceForValidatedTurn(*s.state, s.actor, kind, pinned)
			return ref, pinned, err
		}
	}
	return a.reference(*s.state, s.actor, kind)
}

// Economic handlers can call unrestricted factories. Consume only the opening
// read here; never install the dispatcher on the policy session or continuation.
func (a *closedDispatchAdmission) economicPolicyScope(s *nativeSourceResolutionSession, kind NativeSourceCallbackKind) (nativeSourceCallbackScope, error) {
	if a == nil || a.session != s || !a.ownsSlotRead() {
		a.invalidateInput()
		return openNativeSourceCallbackScope(s.state, s.actor, kind)
	}
	ref, _, err := a.inputReference(s, kind)
	return nativeSourceCallbackScope{state: s.state, ref: ref}, err
}

// Do not infer independence from the selected actor. Existing foreign slots
// can read changed city, unit, matching, fog and participant facts. A slot
// without Work or an evaluated goal makes no such read in slot-work admission.
// Scheduler header, initial births, and global goal joins are *not* slot work.
func closedDispatchLiveSlots(state State, definitions []string) uint32 {
	var occupied, live uint32
	for _, player := range state.Players {
		if i := player.NativeIndex; i != nil && *i >= 0 && *i < rules.OriginalMaxPlayers {
			occupied |= 1 << *i
		}
	}
	empty := newNativeSourceSchedulerWork(definitions...)
	if len(empty.ExecCounts) != len(definitions) {
		return ^uint32(0)
	}
	for i, slot := range state.NativeSourceTurn.Scheduler.Slots {
		if evaluatedDispatchGoals(slot.Goals) || evaluatedDispatchGoals(slot.NewGoals) {
			live |= 1 << i
		} else if slot.Work != nil && (occupied&(1<<i) != 0 || !isClosedDispatchConstructor(slot.Work, empty)) {
			// A genuine unoccupied constructor has no dynamic joins or
			// nonzero quotas. Compare the entire typed writer image; a
			// new field or nil/empty change cannot silently inherit it.
			live |= 1 << i
		}
	}
	return live
}

func isClosedDispatchConstructor(work, constructor *NativeSourceSchedulerWork) bool {
	if work.ExecCounts == nil || work.PrunedCounts == nil || !maps.Equal(work.ExecCounts, constructor.ExecCounts) || !maps.Equal(work.PrunedCounts, constructor.PrunedCounts) {
		return false
	}
	got, want := *work, *constructor
	got.ExecCounts, got.PrunedCounts = nil, nil
	want.ExecCounts, want.PrunedCounts = nil, nil
	return reflect.DeepEqual(&got, &want)
}

func evaluatedDispatchGoals(goals []NativeSourceGoal) bool {
	for i := range goals {
		if goals[i].Evaluation != nil {
			return true
		}
	}
	return false
}

// A classified writer can use a conservative live-dependency scope after
// changing the world. Header, birth and goal joins retain their positions;
// replay selected work in native slot order. Unknown writers use the cold API.
func (a *closedDispatchAdmission) validateChangedWorld(state State, r *rules.RuntimeRules) error {
	read := participantValidationRead{state: &state, runtime: r}
	return a.validateRead(&read)
}

func (a *closedDispatchAdmission) validateRead(read *participantValidationRead) error {
	if !a.active() {
		return read.validateNativeSourceTurn()
	}
	if a.producer != nil {
		return a.producer.validateRead(read)
	}
	if a.ownsSlotRead() {
		read.slotCertificates = a.slots
	}
	return read.validateNativeSourceTurnForClosedDispatch(true)
}

func (a *closedDispatchAdmission) reference(state State, actor string, kind NativeSourceCallbackKind) (NativeSourceCallbackReference, *rules.RuntimeRules, error) {
	return sourceReferenceAndRules(state, actor, kind, a)
}

func (a *closedDispatchAdmission) ordinal(state *State, kind NativeSourceCallbackKind) error {
	return a.advanceOrdinal(state, kind, a.validateChangedWorld)
}

func (a *closedDispatchAdmission) advanceOrdinal(state *State, kind NativeSourceCallbackKind, check func(State, *rules.RuntimeRules) error) error {
	if !a.active() {
		return enterNativeSourceCallback(state, kind)
	}
	a.invalidateInput()
	return advanceCallbackOrdinal(state, kind, func(actor string, runtime *rules.RuntimeRules) error {
		if !nativeSourceTurnSelected(runtime) {
			return nil
		}
		if err := check(*state, runtime); err != nil {
			return err
		}
		return enterFrameValidatingCandidate(context.Background(), state, NativeSourceStageCallback, actor, runtime, check)
	})
}

func (a *closedDispatchAdmission) publishWriterHeader(world *State, h *NativeSourceTurnState, r *rules.RuntimeRules) error {
	a.invalidateInput()
	next := *world
	next.NativeSourceTurn = h
	if err := a.validateChangedWorld(next, r); err != nil {
		return err
	}
	world.NativeSourceTurn = h
	return nil
}

// The route gates a lexical writer, not individual event data. Unknown
// callbacks do not inherit the preceding writer. The listed handlers execute
// engine bodies and scheduler writers, with no unrestricted policy call.
func dispatchWriterCallback(kind NativeSourceCallbackKind) bool {
	switch kind {
	case NativeSourceCallbackFinishBegin, NativeSourceCallbackFinishBuildPhase, NativeSourceCallbackStartMovePhase,
		NativeSourceCallbackBeginGovernment, NativeSourceCallbackAttemptRevolt, NativeSourceCallbackBeginArmy, NativeSourceCallbackBeginUnit,
		NativeSourceCallbackBeginAgreements, NativeSourceCallbackBeginSupport, NativeSourceCallbackPeaceMovement, NativeSourceCallbackPollutionTurn,
		NativeSourceCallbackBeginAllCities, NativeSourceCallbackCityPreProduction, NativeSourceCallbackBeginProduction,
		NativeSourceCallbackCityBegin, NativeSourceCallbackBuildFront, NativeSourceCallbackKillTile, NativeSourceCallbackResetMovement,
		NativeSourceCallbackBeginTrade, NativeSourceCallbackSettleTargets, NativeSourceCallbackExploreTargets, NativeSourceCallbackMiscTargets,
		NativeSourceCallbackBeginSales, NativeSourceCallbackBeginRoads, NativeSourceCallbackBeginGaia,
		NativeSourceCallbackBeginImprovements, NativeSourceCallbackEntrenchOrder, NativeSourceCallbackEntrenchUnit,
		NativeSourceCallbackBeginTurnExecute, NativeSourceCallbackAIFinishBegin,
		NativeSourceCallbackMotivationFearPollution, NativeSourceCallbackStrategicDefense:
		return true
	default:
		return false
	}
}

func (s *nativeSourceResolutionSession) dispatchReference(kind NativeSourceCallbackKind) (NativeSourceCallbackReference, error) {
	ref, _, err := s.callbackDispatchAdmission().reference(*s.state, s.actor, kind)
	return ref, err
}

func (s *nativeSourceResolutionSession) callbackDispatchAdmission() *closedDispatchAdmission {
	if s.ctx != context.Background() {
		return nil
	}
	return s.dispatchAdmission
}

func (s *nativeSourceResolutionSession) compareDispatchReference(ref NativeSourceCallbackReference, kind NativeSourceCallbackKind, actor string) error {
	actual, _, err := s.callbackDispatchAdmission().reference(*s.state, actor, kind)
	if err != nil {
		return err
	}
	if actual != ref {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}

// Entry already admitted its input. The exact delta can reuse unchanged
// historical work; codec normalization and queue-dependent checks retain
// their original global/live diagnostic positions on other writer images.
func (a *closedDispatchAdmission) publishFIFOEntry(world *State, h *NativeSourceTurnState, r *rules.RuntimeRules) error {
	if !a.active() {
		return publishAdmittedFIFOEntry(world, h, r)
	}
	a.invalidateInput()
	changed, closed := fifoEntryWriterDelta(*world, h)
	if !closed || !schedulerFIFOWithoutProposals(*world) {
		return a.publishWriterHeader(world, h, r)
	}
	return publishFIFOHeader(world, h, r, changed, closed)
}
