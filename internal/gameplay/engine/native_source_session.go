package engine

import (
	"context"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// A session is private execution ownership, not a serialized permission token.
// Apply creates it only after original prepareApply/CAS; read planning creates
// it only over its independently owned canonical clone. Mechanical probes never
// receive one. Source leaves may have transient CityData-constructor population0
// inside this trial; public validation/publication remains at quiescence.
type nativeSourceResolutionSession struct {
	tileReadLease   *actorTileReadLease
	tileReadRoot    *State
	tileReadBlocked bool
	ownsEndHandoff  bool
	state           *State
	runtime         *rules.RuntimeRules
	sources         Sources
	ctx             context.Context
	purpose         nativeParticipantProgressPurpose
	command         *Command
	actor           string
	processing      bool
	// Installed only around an explicitly closed callback. Dispatcher ingress
	// and external continuations do not receive this writer scope.
	dispatchAdmission *closedDispatchAdmission
	combat            *nativeCellCombatExecution   // private accepted-body ownership; never decoded from history
	clearOnlyPrepared string                       // private actual bid/task producer; never recovered from stored receipts
	clearOnlyTask     string                       // private current handler lineage, never serialized permission
	matchedMove       *nativeSourceMatchedMoveBody // private accepted movement task
	bombardOrder      nativeSourceBombardOrder     // private accepted final opportunity
	strategicComplete bool                         // selected detachment already took its final action
	refuelMove        nativeSourceRefuelMove       // private accepted final opportunity
	pairedFounding    string                       // first accepted intent owned by the closing move session
	matchedBody       *nativeSourceMatchedBody     // private admitted source-task continuation
	initialCityID     string                       // private fresh game constructor scope, never serialized
	unitCtorID        string                       // private active CreateUnit constructor scope, never serialized
	cityCtorID        string                       // private actual CreateCity PRIMARY constructor scope
	// Private execution ownership, never serialized or accepted as authority.
	nuclearPollutionApplied map[uint64]bool

	annualBarbarianCtorID string // private active StartNewYear unit placement
	ruinCtorID            string
	ruinMove              NativeSourceCallbackReference
}
type nativeSourceEventInsertion uint8

const (
	nativeSourceAfterCurrent nativeSourceEventInsertion = iota
	nativeSourceTail
)

// Root availability only, not callback/body/work-CAS/factory admission. Keep
// this callback-free so a borrowed Err cannot invalidate roots after the check.
func (s *nativeSourceResolutionSession) checkRoots() error {
	s.observeTileReadScope()
	if s == nil || s.state == nil || s.ctx == nil || s.runtime == nil || s.runtime.ContentHash != s.state.Rules.ContentHash || s.purpose != nativeParticipantExecute && s.purpose != nativeParticipantReadPlan && s.purpose != nativeParticipantConstructCity || s.state.NativeSourcePreflight || s.sources.nativePreflight || s.runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || s.state.NativeSourceTurn == nil || s.state.NativeSourceTurn.Events == nil {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}

// A borrowed context may mutate or rebind its session from Err, including in
// a delegated kernel. Interrupt the lexical scope BEFORE lending it control.
func (s *nativeSourceResolutionSession) pollContext() error {
	s.observeTileReadScope()
	return s.ctx.Err()
}

func (s *nativeSourceResolutionSession) check() error {
	if err := s.checkRoots(); err != nil {
		return err
	}
	if err := s.pollContext(); err != nil {
		return err
	}
	return s.checkRoots()
}

// ArglistAddEvent174–194: AfterCurrent inserts before older queued successors;
// Tail appends globally. The genuine currently executing session suppresses a
// nested drain; callers cannot provide a processing flag or a different queue.
func (s *nativeSourceResolutionSession) insert(where nativeSourceEventInsertion, event NativeSourceEvent) error {
	return s.insertBatch(where, []NativeSourceEvent{event})
}

// A batch is equivalent to these AddEvent calls while the SAME handler is
// processing: AfterCurrent reverses CALL order, Tail preserves it. Validate
// every argument before publishing any serial; copy caller arrays and clone the
// frontier once rather than doing quadratic queue copies for nuclear attempts.
func (s *nativeSourceResolutionSession) insertBatch(where nativeSourceEventInsertion, events []NativeSourceEvent) error {
	return s.insertBatchWithClone(where, events, cloneNativeSourceTurn)
}

// Only for detached trials: no earlier scheduler image can escape, and no
// pre-insertion slot or history pointer may subsequently be used for a write.
func (s *nativeSourceResolutionSession) insertPrivateEvent(where nativeSourceEventInsertion, event NativeSourceEvent) error {
	return s.insertBatchWithClone(where, []NativeSourceEvent{event}, privateEventWriterTurn)
}

func (s *nativeSourceResolutionSession) insertBatchWithClone(where nativeSourceEventInsertion, events []NativeSourceEvent, clone func(*NativeSourceTurnState) *NativeSourceTurnState) error {
	if err := s.check(); err != nil {
		return err
	}
	if where != nativeSourceAfterCurrent && where != nativeSourceTail {
		return fmt.Errorf("unknown native source insertion")
	}
	if len(events) == 0 {
		return nil
	}
	boundFoundingBody := false
	if !s.processing {
		origin := s.sources.nativeSourceSession
		boundFoundingBody = origin != nil && origin.command != nil && origin.command == s.command && origin.purpose == nativeParticipantExecute && s.purpose == nativeParticipantExecute && s.command.Type == CommandFoundCity && s.command.ActorPlayerID == s.actor && s.state.NativeSourceTurn.Stage == NativeSourceStagePhysicalResolution
	}
	if len(events) > 1 && !s.processing {
		// A real accepted founding body emits Initialize's whole AddEvent
		// sequence before any nested drain. Its private engine origin/command
		// identity is required; data snapshots and supplied flags cannot admit it.
		if !boundFoundingBody {
			return fmt.Errorf("batch requires one processing source handler or bound founding body")
		}
		for _, event := range events {
			if event.Actor != s.actor || (event.Kind != NativeSourceEventMakePop && event.Kind != NativeSourceEventOpenInitialCityInterface) {
				return ErrNativeSourceFrameUnavailable
			}
		}
	}
	frontier := s.state.NativeSourceTurn.Events
	if len(events) > MaxNativeSourceEvents-len(frontier.Queue) || uint64(len(events)) > math.MaxUint64-frontier.NextSerial {
		return fmt.Errorf("native source queue capacity exhausted")
	}
	selected, err := nativeParticipantCursorFor(*s.state, frontier.SelectedActor, s.runtime)
	if err != nil || selected == nil || selected.SourceRound == nil {
		return ErrNativeSourceFrameUnavailable
	}
	owned := make([]NativeSourceEvent, len(events))
	for n, event := range events {
		if err := s.pollContext(); err != nil {
			return err
		}
		if event.Serial != 0 || event.Callback != "" || event.CallbackOrdinal != 0 || event.CallbackFrameGeneration != 0 {
			return ErrNativeSourceFrameUnavailable
		}
		if _, known := playerByIDValue(*s.state, event.Actor); !known {
			return ErrNativeSourceFrameUnavailable
		}
		if (event.Kind == NativeSourceEventKillTile || event.Kind == NativeSourceEventResetMovement || event.Kind == NativeSourceEventKillTradeRoute || event.Kind == NativeSourceEventSendGood || event.Kind == NativeSourceEventSellBuilding) && event.Actor != frontier.SelectedActor {
			return ErrNativeSourceFrameUnavailable
		}
		event.Serial = frontier.NextSerial + uint64(n)
		if event.Turn != 0 && event.Turn != s.state.Phase.Turn {
			if !nativeSourcePendingWrapBegin(*s.state, event) {
				return ErrNativeSourceFrameUnavailable
			}
		} else {
			event.Turn = s.state.Phase.Turn
		}
		if event.Kind != NativeSourceEventBeginTurn {
			event.PlayerRound = *selected.SourceRound
		}
		owned[n] = event
	}
	candidate := *s.state
	candidate.NativeSourceTurn = clone(s.state.NativeSourceTurn)
	queue := candidate.NativeSourceTurn.Events
	queue.NextSerial += uint64(len(owned))
	if where == nativeSourceAfterCurrent {
		for i, j := 0, len(owned)-1; i < j; i, j = i+1, j-1 {
			owned[i], owned[j] = owned[j], owned[i]
		}
		queue.Queue = append(owned, queue.Queue...)
	} else {
		queue.Queue = append(queue.Queue, owned...)
	}
	if err := validateNativeSourceEvents(candidate, s.runtime); err != nil {
		return err
	}
	if err := s.pollContext(); err != nil {
		return err
	}
	// Keep argument reads live through the final borrowed poll. Detach the
	// newly inserted range, not just the pre-existing cloned queue.
	inserted := queue.Queue[:len(owned)]
	if where == nativeSourceTail {
		inserted = queue.Queue[len(queue.Queue)-len(owned):]
	}
	for i := range inserted {
		inserted[i].NegotiationIndex = copyMapValue(inserted[i].NegotiationIndex)
	}
	s.state.NativeSourceTurn = candidate.NativeSourceTurn
	// Outside an event handler AddEvent really processes before returning. This
	// is the same runner, not an alternate flat annual phase simulation.
	if !s.processing && !boundFoundingBody {
		admitted, err := s.runInline()
		if err != nil {
			return err
		}
		if admitted != nil {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	return nil
}

// Only a private already-admitted source session can clone a transient trial.
// It deliberately does not call public Validate/normalize between CreateCity0
// and the source's globally queued MakePop. The JSON-field ownership contract is
// shared with normal execution, and every independent trace/deny guard survives.
func (s *nativeSourceResolutionSession) cloneTrial() (*nativeSourceResolutionSession, error) {
	return s.cloneTrialWith(nil)
}

func (s *nativeSourceResolutionSession) cloneTrialWith(fork *phasePolicyFork) (*nativeSourceResolutionSession, error) {
	s.revokeTileReadLease()
	if err := s.check(); err != nil {
		return nil, err
	}
	if s.state.NativePhysicalOrderError != nil {
		return nil, s.state.NativePhysicalOrderError
	}
	next, err := s.usablePhasePolicyFork(fork).copyFields(*s.state)
	if err != nil {
		return nil, err
	}
	next.NativeSourcePreflight = s.state.NativeSourcePreflight
	copyAIObservationTrace(&next, *s.state)
	return s.trialWithState(next), nil
}

func (s *nativeSourceResolutionSession) trialWithState(next State) *nativeSourceResolutionSession {
	clone := *s
	if s.nuclearPollutionApplied != nil {
		clone.nuclearPollutionApplied = make(map[uint64]bool, len(s.nuclearPollutionApplied))
		for serial, applied := range s.nuclearPollutionApplied {
			clone.nuclearPollutionApplied[serial] = applied
		}
	}
	clone.state = &next
	if clone.tileReadLease != nil {
		clone.bindTileReadLease(clone.tileReadLease)
	}
	return &clone
}
