package engine

import (
	"context"
	"fmt"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// The purpose lives only in engine-origin scope, never in request JSON or a
// caller boolean. A read admission cannot be reused by the command gateway.
type nativeParticipantProgressPurpose uint8

const (
	nativeParticipantExecute nativeParticipantProgressPurpose = iota
	nativeParticipantReadPlan
	nativeParticipantConstructCity
)

type NativeParticipantPolicyDisposition string

const (
	NativeParticipantPolicyUnavailable NativeParticipantPolicyDisposition = "unavailable"
	NativeParticipantPolicyKnownNone   NativeParticipantPolicyDisposition = "known-none"
	NativeParticipantPolicyProposeBody NativeParticipantPolicyDisposition = "body"
)

// NativeParticipantPolicyBody contains ordinary proposal data, not authority.
// Its command/work is independently reexecuted in the original locked CAS.
type NativeParticipantPolicyBody struct {
	Type      string
	Payload   []byte
	CommandID string
	Work      *AIWorkTransition
}

// IsNativeSourceReadPlan reports only an unchanged genuine engine request.
// Absence of Command on a public constructed request never supplies this scope.
func (r NativeParticipantProgressRequest) IsNativeSourceReadPlan() bool {
	if r.origin == nil || r.origin.purpose != nativeParticipantReadPlan {
		return false
	}
	scope := cloneNativeProgressRequest(r)
	scope.origin = nil
	return reflect.DeepEqual(scope, r.origin.scope)
}

// NewNativeParticipantPolicyAdmission is used only by the single trusted source
// factory after computing a definite source result. Unavailable is distinct from
// known absence; neither an unsupported handler nor missing intelligence is None.
func NewNativeParticipantPolicyAdmission(request NativeParticipantProgressRequest, disposition NativeParticipantPolicyDisposition, body *NativeParticipantPolicyBody) (*NativeParticipantProgressAdmission, error) {
	origin, err := nativePolicyOrigin(request)
	if err != nil {
		return nil, err
	}
	return policyAdmissionForOrigin(origin, disposition, body)
}

func nativePolicyOrigin(request NativeParticipantProgressRequest) (*nativeParticipantProgressOrigin, error) {
	origin := request.origin
	request.origin = nil
	if origin == nil || request.SourceCallback == nil || !reflect.DeepEqual(request, origin.scope) {
		return nil, ErrNativeSourceFrameUnavailable
	}
	return origin, nil
}

func policyAdmissionForOrigin(origin *nativeParticipantProgressOrigin, disposition NativeParticipantPolicyDisposition, body *NativeParticipantPolicyBody) (*NativeParticipantProgressAdmission, error) {
	request := origin.scope
	scope, err := openNativeSourceCallbackScope(&origin.state, request.Cursor.PlayerID, request.SourceCallback.Callback)
	if err != nil {
		return nil, err
	}
	if scope.ref != *request.SourceCallback {
		return nil, ErrNativeSourceFrameUnavailable
	}
	return policyAdmissionAtScope(origin, scope, disposition, body)
}

func policyAdmissionAtScope(origin *nativeParticipantProgressOrigin, scope nativeSourceCallbackScope, disposition NativeParticipantPolicyDisposition, body *NativeParticipantPolicyBody) (*NativeParticipantProgressAdmission, error) {
	request := origin.scope
	if disposition == NativeParticipantPolicyUnavailable {
		if body != nil {
			return nil, fmt.Errorf("unavailable source result has body")
		}
		return &NativeParticipantProgressAdmission{origin: origin, disposition: disposition}, nil
	}
	if disposition != NativeParticipantPolicyProposeBody && disposition != NativeParticipantPolicyKnownNone {
		return nil, fmt.Errorf("unknown source policy disposition")
	}
	if (disposition == NativeParticipantPolicyProposeBody) != (body != nil) {
		return nil, fmt.Errorf("source result/body contradiction")
	}
	admitted := &NativeParticipantProgressAdmission{origin: origin, disposition: disposition, bodyPhase: request.Cursor.Phase, callbackBody: true}
	if body == nil {
		return admitted, nil
	}
	if body.Type == "" || body.CommandID == "" || body.Work == nil || body.Type == CommandNoop {
		return nil, fmt.Errorf("source result requires meaningful ordinary body")
	}
	if body.Type == CommandPass {
		runtime, err := runtimeRulesForState(origin.state)
		if err != nil {
			return nil, err
		}
		if err := scope.directorEndBody(runtime); err != nil {
			return nil, err
		}
	}
	command := Command{SchemaVersion: CommandSchemaV1, ID: body.CommandID, IdempotencyKey: body.CommandID, ActorPlayerID: request.Cursor.PlayerID, Type: body.Type, Payload: append([]byte(nil), body.Payload...), AI: body.Work}
	command = cloneNativeProgressCommand(command)
	if origin.purpose == nativeParticipantExecute {
		if !reflect.DeepEqual(command, request.Command) {
			return nil, fmt.Errorf("actual source body differs from original submission")
		}
		if err := validateNativeParticipantCallbackWork(origin.state, request); err != nil {
			return nil, err
		}
	}
	admitted.proposal = &command
	return admitted, nil
}

func (a *NativeParticipantProgressAdmission) PlannedCommand() (*Command, error) {
	if a == nil || a.origin == nil || a.origin.purpose != nativeParticipantReadPlan || a.disposition != NativeParticipantPolicyProposeBody || a.proposal == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	command := cloneNativeProgressCommand(*a.proposal)
	return &command, nil
}

// PrepareNativeParticipantSource runs the actual source dispatcher on an OWNED
// trial for authenticated service reads. It never publishes that trial. Execute
// invokes the same runner only after prepareApply's original work CAS/history.
func PrepareNativeParticipantSource(ctx context.Context, state State, actor string, sources Sources) (State, *Command, error) {
	return prepareNativeParticipantSource(ctx, state, actor, sources, nil, nil)
}

func prepareNativeParticipantSource(ctx context.Context, state State, actor string, sources Sources, prefix *NativeCommandPrefix, fork *lockedPlanningFork) (State, *Command, error) {
	if ctx == nil {
		return State{}, nil, fmt.Errorf("native source read requires context")
	}
	if err := ctx.Err(); err != nil {
		return State{}, nil, err
	}
	if state.NativeSourcePreflight {
		return State{}, nil, ErrNativeSourceFrameUnavailable
	}
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		return State{}, nil, err
	}
	if runtime == nil || runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion {
		return State{}, nil, ErrNativeSourceFrameUnavailable
	}
	if runtime.NativeActorEventsVersion == rules.NativeActorEventsVersion {
		if err := validateNativeActorEventProducers(state); err != nil {
			return State{}, nil, err
		}
	}
	player, known := playerByIDValue(state, actor)
	if !known || player.Controller != ControllerAI || player.Lifecycle != PlayerActive || state.Terminal.Ended {
		return State{}, nil, ErrNativeSourceFrameUnavailable
	}
	if due, handled := NativePlanningAIWorkerActor(state); handled && due != actor {
		return State{}, nil, ErrPhaseRestricted
	}
	var next State
	if fork == nil {
		next, err = canonicalClone(state)
	} else {
		next, err = fork.trial()
	}
	if err != nil {
		return State{}, nil, err
	}
	if prefix != nil && prefix.owned && fork != nil {
		prefix.directEntry = ordinaryPrefixEntry(next)
	}
	admitted, err := runNativeParticipantSource(ctx, &next, actor, nil, runtime, sources, nativeParticipantReadPlan, prefix)
	if err != nil {
		return State{}, nil, err
	}
	if admitted == nil {
		// Read-only quiescence is real data, not a gameplay/work admission.
		// It may expose the fully prepared ordinary input at an actual stop-
		// player boundary. Persisting it still requires a real locked mutation;
		// no command, CAS transition, completion marker or turn is invented.
		h := next.NativeSourceTurn
		if h == nil || h.Events == nil || h.Stage != NativeSourceStageDispatch || h.Events.Current != nil || len(h.Events.Queue) != 0 || h.Events.Pause != "" || h.Director == nil || h.Director.Held != nil || len(h.Director.Queue) != 0 {
			return State{}, nil, ErrNativeSourceTurnCallbacksUnavailable
		}
		if err := ctx.Err(); err != nil {
			return State{}, nil, err
		}
		return next, nil, nil
	}
	if admitted.disposition != NativeParticipantPolicyProposeBody {
		return State{}, nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	command, err := admitted.PlannedCommand()
	if err != nil {
		return State{}, nil, err
	}
	if err := ctx.Err(); err != nil {
		return State{}, nil, err
	}
	if prefix != nil && prefix.owned {
		// Keep the read tuple, never its origin/world or admission.
		scope := admitted.origin.scope
		if admitted.lockedIntent {
			prefix.intentOffer = &lockedNativeIntentOffer{scope: scope, command: cloneNativeProgressCommand(*command)}
		} else {
			prefix.offerScope = &scope
		}
	}
	return next, command, nil
}

func runNativeParticipantSource(ctx context.Context, state *State, actor string, command *Command, runtime *rules.RuntimeRules, sources Sources, purpose nativeParticipantProgressPurpose, prefix *NativeCommandPrefix) (*NativeParticipantProgressAdmission, error) {
	return runNativeParticipantSourceAt(ctx, state, actor, command, runtime, sources, purpose, prefix, false)
}
func runNativeParticipantSourceAt(ctx context.Context, state *State, actor string, command *Command, runtime *rules.RuntimeRules, sources Sources, purpose nativeParticipantProgressPurpose, prefix *NativeCommandPrefix, transferred bool) (*NativeParticipantProgressAdmission, error) {
	session := &nativeSourceResolutionSession{ctx: ctx, state: state, actor: actor, command: command, runtime: runtime, sources: sources, purpose: purpose}
	if sources.nativeSourceSession != nil {
		if purpose != nativeParticipantExecute || sources.nativeSourceSession.purpose != nativeParticipantExecute {
			return nil, ErrNativeSourceFrameUnavailable
		}
		*session = *sources.nativeSourceSession
		session.state = state
	}
	admitted, err := session.runInlineAtPrefix(prefix, transferred)
	if err != nil {
		return nil, err
	}
	if purpose == nativeParticipantExecute && admitted == nil && command != nil {
		player, known := playerByIDValue(*state, actor)
		if !known || player.Controller == ControllerAI {
			// A completed pure FIFO is NOT a source-selected ordinary AI body.
			// Only an actual bound factory admission can authorize its command.
			return nil, fmt.Errorf("native source AI requires original work CAS and locked source body admission")
		}
	}
	return admitted, nil
}

func (session *nativeSourceResolutionSession) runInline() (*NativeParticipantProgressAdmission, error) {
	return session.runInlineWithPrefix(nil)
}

func (session *nativeSourceResolutionSession) runInlineWithPrefix(prefix *NativeCommandPrefix) (*NativeParticipantProgressAdmission, error) {
	return session.runInlineAtPrefix(prefix, false)
}
func (session *nativeSourceResolutionSession) runInlineAtPrefix(prefix *NativeCommandPrefix, transferred bool) (*NativeParticipantProgressAdmission, error) {
	var dispatchContext context.Context
	if session != nil {
		dispatchContext = session.ctx
	}
	if err := session.check(); err != nil {
		return nil, err
	}
	if session.processing {
		return nil, nil
	}
	session.processing = true
	defer func() {
		session.processing = false
		session.dispatchAdmission = nil
	}()
	ctx, state, actor, command, runtime, sources, purpose := session.ctx, session.state, session.actor, session.command, session.runtime, policySourcesAtContext(session.sources, dispatchContext), session.purpose
	// Keep the original dispatcher inputs even if a borrowed poll replaces
	// a session field. Execution always requests a fresh locked admission.
	requestPositiveMatchingPolicy := func() (*NativeParticipantProgressAdmission, error) {
		admitted, err := requestNativeSourcePolicy(*state, actor, command, runtime, sources, purpose)
		if err != nil {
			return nil, err
		}
		return session.bindPositiveMatchingPolicy(state, actor, admitted)
	}
	var pairedPhysical nativeSourcePairedPhysical

	if state.NativeSourcePreflight || state.NativeSourceTurn == nil || state.NativeSourceTurn.Events == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	if !transferred {
		if err := validateNativeSourceTurn(*state, runtime); err != nil {
			return nil, err
		}
	}
	// Consume the admission on exactly one iteration. An unclassified handler,
	// or a borrowed context starts a new read epoch.
	nextFIFOAdmitted := true
	var finishedPrivateWriter *NativeSourceTurnState
	var completion lockedFIFOCompletion
	var nextSchedulerHead ownedSchedulerHead
	var physicalFork physicalEventFork
	var previousPolicyTurn *NativeSourceTurnState
	var previousOrdinal *privateOrdinalWriter
	var recording *NativeCommandPrefix
	if prefix != nil && ctx == context.Background() {
		if purpose == nativeParticipantReadPlan && prefix.owned {
			prefix.runtime = runtime
			if nativeCommandPrefixStep(*state) {
				recording = prefix
			}
		} else if purpose == nativeParticipantReadPlan && nativeCommandPrefixStep(*state) {
			if prefix.captureInput(*state, runtime) {
				recording = prefix
			}
		} else if purpose == nativeParticipantExecute && (transferred || prefix.resume(ctx, state, command, runtime)) {
			if prefix.positiveMatchingPolicy {
				return requestPositiveMatchingPolicy()
			}
			nextFIFOAdmitted = prefix.nextFIFOAdmitted
		}
	}
	for {
		session.dispatchAdmission = nil
		if recording != nil && !nativeCommandPrefixStep(*state) {
			// Do not transport the private writer pointer across a factory.
			if !recording.owned && finishedPrivateWriter == nil && nextSchedulerHead.turn == nil && previousPolicyTurn == nil && physicalFork.turn == nil {
				recording.after = exactPrefixCopy(*state)
				recording.nextFIFOAdmitted = nextFIFOAdmitted
			}
			recording = nil
		}
		policyTurn := previousPolicyTurn
		previousPolicyTurn = nil
		producer := nextSchedulerHead
		nextSchedulerHead = ownedSchedulerHead{}
		priorWriter := finishedPrivateWriter
		finishedPrivateWriter = nil
		uninterrupted := ctx == context.Background() && session.ctx == context.Background()
		var ordinalStep *privateOrdinalStep
		var dispatch *closedDispatchAdmission
		if uninterrupted && session.state == state {
			dispatch = openClosedDispatchAdmission(dispatchContext, session)
			ordinalStep = &privateOrdinalStep{prior: previousOrdinal, dispatch: dispatch}
		}
		previousOrdinal = nil
		completedInput := completion.take(dispatch, state)
		inputAdmitted := nextFIFOAdmitted && uninterrupted
		nextFIFOAdmitted = false
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := session.checkRoots(); err != nil {
			return nil, err
		}
		frontier := state.NativeSourceTurn.Events
		if frontier.SelectedActor != actor || frontier.Pause == NativeSourcePauseAwaitOutcome || NativeSourceProposalWaiting(*state, actor) {
			return nil, ErrNativeSourceTurnCallbacksUnavailable
		}
		var physical *physicalEventFork
		var physicalSuccessor bool
		if uninterrupted && session.state == state && state.NativePhysicalOrderError == nil && (state.AIObservationTrace == nil || state.AIObservationTrace.nuclearExecution == nil) {
			physicalSuccessor = physicalFork.follows(state.NativeSourceTurn)
			if physicalSuccessor {
				priorWriter = physicalFork.turn
			} else {
				physicalFork = physicalEventFork{}
			}
			physical = &physicalFork
		} else {
			physicalFork = physicalEventFork{}
		}
		var phasePolicy phasePolicyFork
		var fork *phasePolicyFork
		trace := state.AIObservationTrace
		if uninterrupted && session.state == state && (trace == nil || trace.nuclearExecution == nil && trace.physicalRecorder == nil && trace.nativeReplyDate == nil) {
			phasePolicy.fixed = policyTurn != nil && policyTurn == state.NativeSourceTurn && frontier.Current == nil
			fork = &phasePolicy
		}
		ownedHead := producer.matches(state.NativeSourceTurn, uninterrupted)
		var entered *NativeSourceTurnState
		if frontier.Current == nil {
			// An accepted ordinary body may leave its physical frame as the
			// historical last execution stage. It does not recreate source work.
			// Do not enter a nonexistent queue head (or repair the stored frame)
			// when the genuine GEV/Director frontiers are already quiescent.
			h := state.NativeSourceTurn
			if len(frontier.Queue) == 0 && (h.Stage == NativeSourceStagePhysicalResolution || h.Stage == NativeSourceStagePhysicalOutcomes) {
				d := h.Director
				if d == nil || d.Held != nil || len(d.Queue) != 0 || d.End != nil {
					return nil, ErrNativeSourceTurnCallbacksUnavailable
				}
				return nil, nil
			}
			if len(frontier.Queue) == 0 && state.NativeSourceTurn.Stage == NativeSourceStageDispatch {
				// GEV processing has actually quiesced: now execute deferred
				// Director scheduling, never ahead of the older governor tail.
				d := state.NativeSourceTurn.Director
				if d != nil && d.Held != nil {
					return nil, ErrNativeSourceTurnCallbacksUnavailable
				}
				if d != nil && d.End != nil && d.End.EventSerial == 0 {
					if err := session.dispatchSourceDirectorEnd(); err != nil {
						return nil, err
					}
					nextFIFOAdmitted = uninterrupted // Director published its fully validated trial.
					continue
				}
				if d != nil && len(d.Queue) != 0 {
					if err := session.dispatchSourceDirector(); err != nil {
						return nil, err
					}
					if uninterrupted {
						nextSchedulerHead = ownedSchedulerHead{turn: state.NativeSourceTurn, kind: NativeSourceEventBeginScheduler}
					}
					nextFIFOAdmitted = uninterrupted // Director published its fully validated trial.
					continue
				}
				return nil, nil
			}
			if purpose == nativeParticipantConstructCity && (len(frontier.Queue) == 0 || !session.permitsInitialCityEvent(frontier.Queue[0])) {
				return nil, ErrNativeSourceFrameUnavailable
			}
			var err error
			session.dispatchAdmission = dispatch
			if inputAdmitted || completedInput {
				clone := cloneNativeSourceTurn
				if priorWriter != nil && priorWriter == state.NativeSourceTurn && session.state == state {
					clone = clonePrivateWriterSuccessor
				}
				err = session.beginAdmittedFIFOEvent(clone)
			} else {
				err = session.beginAfterPrivateWriter(state, ctx, priorWriter)
			}
			session.dispatchAdmission = nil
			if err != nil {
				return nil, err
			}
			if uninterrupted {
				entered = state.NativeSourceTurn
			}
			if physicalSuccessor {
				// Rebind only after this exact FIFO entry succeeds.
				physicalFork.turn = entered
			}
			inputAdmitted = uninterrupted // Entry admitted the new current candidate.
		}
		read := session.callbackReaderAfterTurnAdmission(inputAdmitted)
		dispatch.bindInput(read)
		current := state.NativeSourceTurn.Events.Current
		if current.Kind == NativeSourceEventProposalRejected {
			task, err := nativeSourceRejectTask(*state, *current, runtime)
			if err != nil {
				return nil, err
			}
			for _, callback := range nativeSourceRejectCallbacks[current.CallbackOrdinal+1:] {
				if err := enterNativeSourceCallback(state, callback); err != nil {
					return nil, err
				}
			}
			return session.requestSourceProposalBody(task)
		}
		if nativeProposalLifecycleEvent(current.Kind) {
			if err := session.runNativeProposalLifecycleEvent(); err != nil {
				return nil, err
			}
			continue
		}
		if nativeNegotiationEvent(current.Kind) {
			task, err := nativeSourceProposalTaskForEvent(ctx, *state, *current, runtime)
			if err != nil {
				return nil, err
			}
			if task != nil {
				for _, callback := range nativeNegotiationCallbacks(current.Kind, runtime)[current.CallbackOrdinal+1:] {
					if err := enterNativeSourceCallback(state, callback); err != nil {
						return nil, err
					}
				}
				return session.requestSourceProposalBody(task)
			}
			if err := session.finishNativeNegotiationEvent(); err != nil {
				return nil, err
			}
			continue
		}
		if dispatchWriterCallback(current.Callback) {
			session.dispatchAdmission = dispatch
		}
		if handled, err := session.runValidatedFIFOHandler(current.Callback, read, uninterrupted, entered, fork); handled {
			if err != nil {
				return nil, err
			}
			nextFIFOAdmitted = session.finishedFIFORead(uninterrupted)
			if nextFIFOAdmitted && phasePolicy.publishedCopy {
				previousPolicyTurn = state.NativeSourceTurn
			}
			if nextFIFOAdmitted && publishesPrivateSchedulerWriter(current.Callback) {
				finishedPrivateWriter = state.NativeSourceTurn
			}
			continue
		}
		switch current.Callback {
		case NativeSourceCallbackBattle, NativeSourceCallbackStartCombat, NativeSourceCallbackRunCombat, NativeSourceCallbackCombatKill, NativeSourceCallbackBattleAftermathRegard, NativeSourceCallbackBattleAftermath, NativeSourceCallbackVictoryMove, NativeSourceCallbackCombatMoveArmy, NativeSourceCallbackCombatMoveUnits, NativeSourceCallbackCombatCheckOrders:
			if err := session.runNativeCombatEvent(); err != nil {
				return nil, err
			}
		case NativeSourceCallbackBombardOrder:
			if err := session.runNativeSourceBombardOrder(); err != nil {
				return nil, err
			}
		case NativeSourceCallbackPlayerEnd:
			ref, err := read.reference(session, NativeSourceCallbackPlayerEnd)
			scope := nativeSourceCallbackScope{state: state, ref: ref}
			if err != nil {
				return nil, err
			}
			if err := scope.directorEndBody(runtime); err != nil {
				return nil, err
			}
			if session.strategicComplete || session.refuelMove.complete || session.bombardOrder.result != nil {
				return nil, nil // The next real PASS owns this retained EndTurn.
			}
			if session.matchedMove != nil {
				if err := finishNativeSourceMatchedMoveBody(*state, sources.nativeParticipantProgress); err != nil {
					return nil, err
				}
				return nil, nil
			}
			if session.matchedBody != nil {
				// The physical task returned before this NEXT ordinary body.
				// Persist the real pending EndTurn callback; do not authorize PASS
				// with the previous FoundCity command/work or consume its handler.
				if err := finishNativeSourceMatchedFoundingBody(*state, sources.nativeParticipantProgress, "city.founded"); err != nil {
					return nil, err
				}
				return nil, nil
			}
			admitted, err := scope.requestPolicy(command, runtime, sources, purpose)
			if err != nil {
				return nil, err
			}
			if admitted == nil || admitted.disposition != NativeParticipantPolicyProposeBody || admitted.proposal == nil || admitted.proposal.Type != CommandPass {
				return nil, ErrNativeSourceTurnCallbacksUnavailable
			}
			return admitted, nil
		case NativeSourceCallbackPollutionTurn:
			if err := session.runPollutionTurnEvent(read); err != nil {
				return nil, err
			}
		case NativeSourceCallbackMoveOrder, NativeSourceCallbackMoveArmy, NativeSourceCallbackFinishMove, NativeSourceCallbackMoveUnits, NativeSourceCallbackCheckMoveOrders:
			moveCallback := current.Callback
			if session.matchedMove != nil && session.refuelMove.ref.Callback == "" {
				session.dispatchAdmission = dispatch
			}
			var err error
			if ownedHead {
				err = session.runMovePrefixAfterTask(uninterrupted, producer.moveCodec)
			} else {
				err = session.runNativeSourceMovePrefix(uninterrupted)
			}
			if err != nil {
				return nil, err
			}
			if uninterrupted && session.matchedMove != nil && session.refuelMove.ref.Callback == "" && state.NativeSourceTurn.Events.Current == nil {
				finishedPrivateWriter = state.NativeSourceTurn
				// MoveOrder/Army finish the private insertion; CheckOrders finishes
				// the move receipt. Each publishes the entire validated trial. The
				// physical MoveUnits body, in contrast, may only advance an ordinal.
				switch moveCallback {
				case NativeSourceCallbackMoveOrder, NativeSourceCallbackMoveArmy:
					completion = dispatch.afterPublishedFIFO(NativeSourceEventMoveUnits)
				case NativeSourceCallbackCheckMoveOrders:
					completion = dispatch.afterPublishedFIFO(NativeSourceEventProcessMatches)
				}
			}
		case NativeSourceCallbackClearOrders, NativeSourceCallbackSettleOrder:
			if current.Callback == NativeSourceCallbackClearOrders && session.pairedFounding != "" {
				if err := pairedPhysical.beginFounding(session); err != nil {
					return nil, err
				}
			}
			if session.clearOnlyTask != "" {
				if err := session.runNativeSourceMatchedClear(); err != nil {
					return nil, err
				}
				continue
			}
			if err := session.runNativeSourceMatchedOrder(); err != nil {
				return nil, err
			}
		case NativeSourceCallbackConsiderNuclearWar, NativeSourceCallbackBeginScheduler, NativeSourceCallbackDirectorReleaseScheduler, NativeSourceCallbackProcessSquadChanges, NativeSourceCallbackMatchResources:
			// The scheduler's private run ends at its decision. Even if a
			// non-offering cycle continues, never carry recording across it.
			schedulerPrefix := recording
			recording = nil
			var decision *nativeMatchingDispatch
			var err error
			switch {
			case current.Kind == NativeSourceEventBeginScheduler:
				session.dispatchAdmission = dispatch
				if ownedHead {
					decision, err = session.runSchedulerAfterDirector(read)
				} else {
					decision, err = session.runSchedulerMatchingPrefix(read, uninterrupted)
				}
				session.dispatchAdmission = nil // never transport the scheduler read to a factory
				if err != nil {
					return nil, err
				}
				if decision == nil {
					continue
				}
			case current.Callback == NativeSourceCallbackProcessSquadChanges:
				decision, err = session.runMatchingPrefix()
				if err != nil {
					return nil, err
				}
				if decision == nil {
					continue
				}
			case session.matchedMoveAt(current.Serial):
				session.dispatchAdmission = dispatch
				var successor *ownedSchedulerHead
				if uninterrupted {
					successor = &nextSchedulerHead
				}
				if err := session.runNativeSourceMatchedMoveTask(successor); err != nil {
					return nil, err
				}
				if uninterrupted {
					finishedPrivateWriter = state.NativeSourceTurn
					// The task's last write was finishPrivateInsertedEvent, after
					// both real tail insertions. The admission is for the complete
					// queue, not proof that its head is the newly inserted order.
					// Entry must check the arguments of the actual head.
					completion = dispatch.afterPublishedFIFO(NativeSourceEventMoveOrder)
				}
				continue
			case session.matchedFoundingAt(current.Serial):
				if err := session.runNativeSourceMatchedFoundingTask(); err != nil {
					return nil, err
				}
				if nativeSourceQueuedFounding(*state, *session.command) {
					return nil, nil
				}
				continue
			default:
				positive, err := session.prepareNativeSourceMatchingPass()
				if err != nil {
					return nil, err
				}
				decision, err = session.matchingDispatch(positive)
				if err != nil {
					return nil, err
				}
			}
			if task := decision.task; task != nil {
				admitted, err := requestNativeSourcePolicy(*state, actor, command, runtime, sources, purpose)
				if err != nil {
					return nil, err
				}
				if !nativeSourceSupportProposalMatches(admitted, task, decision.ref) {
					return nil, ErrNativeSourceFrameUnavailable
				}
				admitted.matchedSupport = true
				admitted.coastalMission = decision.mission
				admitted.strategicOpportunity = task.SupportAction
				return admitted, nil
			}
			if decision.positive {
				if session.matchedMove != nil {
					return nil, finishNativeSourceMatchedMoveBody(*state, sources.nativeParticipantProgress)
				}
				clearTask := session.runNativeSourceClearOnlyTask
				if uninterrupted {
					clearTask = session.clearOwnedMatchingDecision
				}
				handled, err := clearTask()
				if err != nil {
					return nil, err
				}
				if handled {
					continue
				}
				if schedulerPrefix != nil && current.Kind == NativeSourceEventBeginScheduler {
					if schedulerPrefix.owned {
						schedulerPrefix.positiveMatchingPolicy = true
					} else {
						schedulerPrefix.after = exactPrefixCopy(*state)
						schedulerPrefix.positiveMatchingPolicy = schedulerPrefix.after != nil
					}
				}
				return requestPositiveMatchingPolicy()
			}
			finish := session.runUnrankedMatchingCycle
			if uninterrupted {
				finish = session.finishOwnedMatchingDecision
			}
			admitted, err := finish()
			if err != nil || admitted != nil {
				return admitted, err
			}
		case NativeSourceCallbackAIFinishBegin:
			if err := session.runGovernorFinishEvent(); err != nil {
				return nil, err
			}
			finishedPrivateWriter = state.NativeSourceTurn
		case NativeSourceCallbackStartNegotiations:
			traverse, err := nativeSourceNegotiationRoute(session.ctx, *state, actor, session.runtime)
			if err != nil {
				return nil, err
			}
			if traverse {
				recording = nil // Only the closed negotiation route belongs to this continuation.
				err = session.runPositiveNegotiationsEvent()
			} else {
				session.dispatchAdmission = dispatch
				err = session.runClosedNegotiationsEvent(read, fork)
				if err == nil && phasePolicy.publishedCopy {
					previousPolicyTurn = state.NativeSourceTurn
				}
				nextFIFOAdmitted = uninterrupted
			}
			if err != nil {
				return nil, err
			}
		case NativeSourceCallbackDiplomaticMakeFriend, NativeSourceCallbackDiplomaticSelect:
			admitted, err := session.runDiplomaticSelectionEvent()
			if err != nil {
				return nil, err
			}
			if admitted != nil {
				return admitted, nil
			}
		case NativeSourceCallbackBeginImprovements:
			if err := session.runImprovementsBeforeVision(physical); err != nil {
				return nil, err
			}
			nextFIFOAdmitted = session.finishedFIFORead(uninterrupted)
		case NativeSourceCallbackEntrenchOrder, NativeSourceCallbackEntrenchUnit:
			if err := session.runNativeSourceEntrench(physical); err != nil {
				return nil, err
			}
			nextFIFOAdmitted = session.finishedFIFORead(uninterrupted)
		case NativeSourceCallbackBeginTurnExecute:
			if err := session.runEmptyArmyExecution(physical); err != nil {
				return nil, err
			}
			finishedPrivateWriter = state.NativeSourceTurn
		case NativeSourceCallbackUnitVision:
			if err := session.runVisionAfterImprovements(physical); err != nil {
				return nil, err
			}
			// The last vision bit write preceded the final publishAdvance (or
			// full completion check). Both trial paths publish that entire world.
			completion = dispatch.afterPublishedFIFO(NativeSourceEventBeginAgreements)
			physicalFork = physicalEventFork{}
		case NativeSourceCallbackCreateImprovement:
			if err := session.runNativeSourceCreateImprovement(); err != nil {
				return nil, err
			}
		case NativeSourceCallbackImprovementAddTurn, NativeSourceCallbackImprovementComplete:
			if err := session.runNativeSourceImprovementProgress(); err != nil {
				return nil, err
			}
		case NativeSourceCallbackKillPop:
			if err := session.runNativeStarvationEvent(); err != nil {
				return nil, err
			}
			finishedPrivateWriter = state.NativeSourceTurn
		case NativeSourceCallbackGrantAdvance:
			if err := session.runNativeScienceGrant(); err != nil {
				return nil, err
			}
			finishedPrivateWriter = state.NativeSourceTurn
		case NativeSourceCallbackSettle, NativeSourceCallbackCreateCity, NativeSourceCallbackKillFounder:
			if err := session.runNativeSourceFoundingEvent(); err != nil {
				return nil, err
			}
			if current.Callback == NativeSourceCallbackKillFounder && session.pairedFounding != "" {
				if err := pairedPhysical.finishFounding(session); err != nil {
					return nil, err
				}
			}
		case NativeSourceCallbackCreateBuilding:
			if err := session.runNativeSourceCreateBuilding(); err != nil {
				return nil, err
			}
			finishedPrivateWriter = state.NativeSourceTurn
		case NativeSourceCallbackCreateUnit:
			if err := session.runNativeSourceCreateUnit(); err != nil {
				return nil, err
			}
			finishedPrivateWriter = state.NativeSourceTurn
		case NativeSourceCallbackCreatedArmy:
			if err := session.runNativeSourceCreatedArmy(); err != nil {
				return nil, err
			}
			finishedPrivateWriter = state.NativeSourceTurn
		case NativeSourceCallbackZeroProduction:
			if err := session.runNativeSourceZeroProduction(); err != nil {
				return nil, err
			}
		case NativeSourceCallbackCityInfluenceChanged:
			if err := session.runCityInfluenceChangedEvent(); err != nil {
				return nil, err
			}
		case NativeSourceCallbackOpenInitialCityInterface:
			if err := session.runOpenInitialCityInterfaceEvent(); err != nil {
				return nil, err
			}
		case NativeSourceCallbackMakePop:
			if err := session.runMakePopEvent(); err != nil {
				return nil, err
			}
		case NativeSourceCallbackBuyFront:
			if err := session.runBuyFrontEvent(); err != nil {
				return nil, err
			}
		case NativeSourceCallbackSellBuilding:
			if err := session.runBuildingSaleEvent(); err != nil {
				return nil, err
			}
		case NativeSourceCallbackKillTradeRoute, NativeSourceCallbackSendGood:
			if err := session.runTradeEvent(); err != nil {
				return nil, err
			}
		case NativeSourceCallbackPlayerBegin:
			if err := runNativeSourcePlayerBegin(session, read); err != nil {
				return nil, err
			}
		case NativeSourceCallbackPlayerStrengths:
			if err := runNativeSourcePlayerStrengths(ctx, state, runtime); err != nil {
				return nil, err
			}
		case NativeSourceCallbackMapAnalysis:
			if err := session.runMapAnalysis(); err != nil {
				return nil, err
			}
		case NativeSourceCallbackBeginSales:
			complete, err := session.checkBeginSales()
			if err != nil {
				return nil, err
			}
			if !complete {
				return nil, ErrNativeSourceTurnCallbacksUnavailable
			}
			// CtpAi::BeginTurn has actually returned. Read planning must now
			// dispatch the older queued callbacks even if every remaining country
			// choice was KnownNone. There is no selected body/CAS to publish that
			// pure prefix; yielding here would strand the AI at a nonquiescent
			// frontier. A proposed source PASS must likewise reach the actual
			// Director-produced EndTurn before the locked factory can admit it;
			// this grants no PASS/body authority itself. Replay proposed final
			// opportunities through the same prefix, still without body authority.
			// Other AI inline bodies yield; human bodies drain the older queue.
			player, known := playerByIDValue(*state, actor)
			drainAIRead := purpose == nativeParticipantReadPlan && known && player.Controller == ControllerAI
			drainProposedSourceEnd := command != nil && command.AI != nil && command.Type == CommandPass
			drainHumanInput := command != nil && command.AI == nil && known && player.Controller == ControllerHuman
			drainProposedOpportunity := known && player.Controller == ControllerAI && (isNativeSourceRefuelSubmission(command) || isNativeSourceBombardSubmission(command) || isStrategicOpportunitySubmission(command) || isNativeSourceMatchingSubmission(command))
			if drainAIRead || drainProposedSourceEnd || drainHumanInput || drainProposedOpportunity {
				continue
			}
			return nil, nil
		case NativeSourceCallbackMiscTargets:
			complete, err := session.checkMiscTargets()
			if err != nil {
				return nil, err
			}
			if !complete {
				return nil, ErrNativeSourceTurnCallbacksUnavailable
			}
		case NativeSourceCallbackExploreTargets:
			complete, err := session.checkExploreTargets()
			if err != nil {
				return nil, err
			}
			if !complete {
				return nil, ErrNativeSourceTurnCallbacksUnavailable
			}
		case NativeSourceCallbackSettleTargets:
			complete, err := session.checkSettleTargets()
			if err != nil {
				return nil, err
			}
			if !complete {
				return nil, ErrNativeSourceTurnCallbacksUnavailable
			}
		case NativeSourceCallbackBeginTrade:
			complete, err := session.checkGoodsTrade()
			if err != nil {
				return nil, err
			}
			if !complete {
				return nil, ErrNativeSourceTurnCallbacksUnavailable
			}
		case NativeSourceCallbackBeginSliders, NativeSourceCallbackSliderSearch:
			admitted, complete, err := session.sliderPolicy(dispatch)
			if err != nil {
				return nil, err
			}
			if admitted != nil {
				return admitted, nil
			}
			if !complete {
				return nil, ErrNativeSourceTurnCallbacksUnavailable
			}
		case NativeSourceCallbackBeginReadiness:
			admitted, complete, err := session.readinessPolicy(dispatch)
			if err != nil {
				return nil, err
			}
			if admitted != nil {
				return admitted, nil
			}
			if !complete {
				return nil, ErrNativeSourceTurnCallbacksUnavailable
			}
		case NativeSourceCallbackBeginRoads:
			complete, err := session.checkRoadPriorities()
			if err != nil {
				return nil, err
			}
			if !complete {
				return nil, ErrNativeSourceTurnCallbacksUnavailable
			}
		case NativeSourceCallbackBeginGaia:
			complete, err := session.checkGaiaPlacement()
			if err != nil {
				return nil, err
			}
			if !complete {
				return nil, ErrNativeSourceTurnCallbacksUnavailable
			}
		case NativeSourceCallbackDiplomatWorldUnion:
			// Keep the exact live callback available to the locked factory until
			// the ordinary terminal-resolution submission matches its work CAS.
			trial := *state
			bound := *session
			bound.state = &trial
			complete, err := bound.checkWorldUnion(ordinalStep)
			if err != nil {
				return nil, err
			}
			if !complete {
				return nil, ErrNativeSourceTurnCallbacksUnavailable
			}
			if trial.Terminal.Ended {
				p, ok := playerByIDValue(*state, actor)
				if !ok {
					return nil, ErrNativeSourceFrameUnavailable
				}
				if p.Controller == ControllerAI {
					a, err := requestNativeSourcePolicy(*state, actor, command, runtime, sources, purpose)
					if err != nil {
						return nil, err
					}
					if a == nil || a.proposal == nil || a.proposal.Type != CommandResolveWorldUnion {
						return nil, ErrNativeSourceFrameUnavailable
					}
					if purpose == nativeParticipantExecute {
						*state = trial
					}
					return a, nil
				}
				if purpose != nativeParticipantExecute {
					return nil, ErrNativeSourceFrameUnavailable
				}
				*state = trial
				return nil, nil
			}
			*state = trial
		case NativeSourceCallbackDiplomatAgreements:
			complete, err := session.checkPersistentAgreements(ordinalStep)
			if err != nil {
				return nil, err
			}
			if !complete {
				return nil, ErrNativeSourceTurnCallbacksUnavailable
			}
		case NativeSourceCallbackDiplomatIncursion:
			complete, err := session.computeIncursionPermissions(ordinalStep)
			if err != nil {
				return nil, err
			}
			if !complete {
				return nil, ErrNativeSourceTurnCallbacksUnavailable
			}
		case NativeSourceCallbackNextDiplomatic:
			complete, err := session.nextDiplomaticPolicies(ordinalStep)
			if err != nil {
				return nil, err
			}
			if !complete {
				return nil, ErrNativeSourceTurnCallbacksUnavailable
			}
		case NativeSourceCallbackNextStrategic:
			if err := session.nextStrategicPolicy(ordinalStep); err != nil {
				return nil, err
			}
		case NativeSourceCallbackDiplomatPreparePolicies:
			if err := session.prepareDiplomaticPolicies(ordinalStep); err != nil {
				return nil, err
			}
		case NativeSourceCallbackDiplomatRegard:
			complete, err := session.tryCompleteRegard(ordinalStep)
			if err != nil {
				return nil, err
			}
			if !complete {
				return nil, ErrNativeSourceTurnCallbacksUnavailable
			}
		case NativeSourceCallbackDiplomatPiracy:
			complete, err := session.tryCompletePiracy(ordinalStep)
			if err != nil {
				return nil, err
			}
			if !complete {
				return nil, ErrNativeSourceTurnCallbacksUnavailable
			}
		case NativeSourceCallbackDiplomatAttributes:
			complete, err := tryCompleteNativeSourceAttributes(ctx, state, ordinalStep)
			if err != nil {
				return nil, err
			}
			if complete {
				break
			}
			// Unknown affected results cannot complete Attributes. Preserve the
			// existing speculative numeric producer for the missing-source read;
			// no policy body can certify or publish this partial section.
			ref, err := CurrentNativeSourceCallbackReference(*state, actor, NativeSourceCallbackDiplomatAttributes)
			if err != nil {
				return nil, err
			}
			if err := UpdateNativeDiplomaticAttributeCaches(ctx, state, ref); err != nil {
				return nil, err
			}
			if _, err := requestNativeSourcePolicy(*state, actor, command, runtime, sources, purpose); err != nil {
				return nil, err
			}
			// UpdateAttributes is not an outgoing/country body slot. A proposed
			// ordinary command cannot certify missing numeric/route/history work.
			return nil, ErrNativeSourceTurnCallbacksUnavailable
		case NativeSourceCallbackGovernment, NativeSourceCallbackPublicWorks, NativeSourceCallbackScience, NativeSourceCallbackResearch:
			admitted, err := requestPolicyAfterPrivateOrdinal(*state, actor, command, runtime, sources, purpose, ordinalStep)
			if err != nil {
				return nil, err
			}
			switch admitted.disposition {
			case NativeParticipantPolicyProposeBody:
				return admitted, nil
			case NativeParticipantPolicyKnownNone:
				before := state.NativeSourceTurn.Events
				if err := advanceNativeSourceCountry(state, admitted); err != nil {
					return nil, err
				}
				if ordinalStep != nil {
					ordinalStep.written = &privateOrdinalWriter{before, state.NativeSourceTurn}
				}
			default:
				return nil, ErrNativeSourceTurnCallbacksUnavailable
			}
		default:
			return nil, ErrNativeSourceTurnCallbacksUnavailable
		}
		if ordinalStep != nil {
			previousOrdinal = ordinalStep.written
		}
	}
}

func (s *nativeSourceResolutionSession) bindPositiveMatchingPolicy(state *State, actor string, admitted *NativeParticipantProgressAdmission) (*NativeParticipantProgressAdmission, error) {
	if admitted == nil || admitted.disposition != NativeParticipantPolicyProposeBody {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	player, _ := playerByIDValue(*state, actor)
	slot := state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex]
	if slot.Work.Matching.Batch != nil {
		task, err := OwnNativeSourceMatchingTask(*state, actor)
		if err != nil {
			return nil, err
		}
		if admitted.origin == nil || !nativeSourceBatchProposalMatches(admitted.proposal, task, admitted.origin.scope.SourceCallback) {
			return nil, ErrNativeSourceFrameUnavailable
		}
		u, ok := unitByID(*state, task.UnitID)
		if !ok {
			return nil, ErrNativeSourceFrameUnavailable
		}
		admitted.batchTask, admitted.batchFrom = task, u.TileID
		return admitted, nil
	}
	if admitted.proposal != nil && admitted.proposal.Type == CommandMoveUnit {
		if err := s.checkNativeSourceMatchedMoveOffer(admitted); err != nil {
			return nil, err
		}
	}
	return admitted, nil
}

func (s *nativeSourceResolutionSession) requestSourceProposalBody(task *NativeSourceProposalTask) (*NativeParticipantProgressAdmission, error) {
	proposal, err := requestNativeSourcePolicy(*s.state, s.actor, s.command, s.runtime, policySourcesAtContext(s.sources, s.ctx), s.purpose)
	if err != nil {
		return nil, err
	}
	if !task.matchesCommand(proposal.proposal) {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	proposal.sourceOffer = task
	return proposal, nil
}

func requestNativeSourcePolicy(state State, actor string, command *Command, runtime *rules.RuntimeRules, sources Sources, purpose nativeParticipantProgressPurpose) (*NativeParticipantProgressAdmission, error) {
	return requestPolicyAfterPrivateOrdinal(state, actor, command, runtime, sources, purpose, nil)
}

func requestPolicyAfterPrivateOrdinal(state State, actor string, command *Command, runtime *rules.RuntimeRules, sources Sources, purpose nativeParticipantProgressPurpose, step *privateOrdinalStep) (*NativeParticipantProgressAdmission, error) {
	if !sources.hasNativePolicyFactory() || state.AIControl == nil {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	scope, err := step.scope(&state, actor, state.NativeSourceTurn.Events.Current.Callback)
	if err != nil {
		return nil, err
	}
	if step != nil {
		step.dispatch.invalidateInput()
		step.dispatch, step.prior = nil, nil
	}
	return scope.requestPolicy(command, runtime, sources, purpose)
}

// Called immediately after Readiness or Sliders admitted this callback. Only
// synchronous roster/rules reads may intervene. The factory is still a trust
// boundary: requestNativeParticipantBody checks its result against the live frame.
func (s *nativeSourceResolutionSession) requestEconomicPolicy(ref NativeSourceCallbackReference) (*NativeParticipantProgressAdmission, error) {
	if !s.sources.hasNativePolicyFactory() || s.state.AIControl == nil {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	return (nativeSourceCallbackScope{state: s.state, ref: ref}).requestPolicy(s.command, s.runtime, policySourcesAtContext(s.sources, s.ctx), s.purpose)
}

func (scope nativeSourceCallbackScope) requestPolicy(command *Command, runtime *rules.RuntimeRules, sources Sources, purpose nativeParticipantProgressPurpose) (*NativeParticipantProgressAdmission, error) {
	state, ref := *scope.state, scope.ref
	cursor, err := nativeParticipantCursorFor(state, ref.Actor, runtime)
	if err != nil || cursor == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	return requestNativeParticipantBodyAtScope(state, *cursor, &ref, command, sources, purpose, &scope, runtime)
}

func requestNativeParticipantBody(state State, cursor NativeParticipantCursor, ref *NativeSourceCallbackReference, command *Command, sources Sources, purpose nativeParticipantProgressPurpose) (*NativeParticipantProgressAdmission, error) {
	return requestNativeParticipantBodyAtScope(state, cursor, ref, command, sources, purpose, nil, nil)
}

func requestNativeParticipantBodyAtScope(state State, cursor NativeParticipantCursor, ref *NativeSourceCallbackReference, command *Command, sources Sources, purpose nativeParticipantProgressPurpose, scope *nativeSourceCallbackScope, runtime *rules.RuntimeRules) (*NativeParticipantProgressAdmission, error) {
	if !sources.hasNativePolicyFactory() || state.AIControl == nil {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	request := NativeParticipantProgressRequest{SourceCallback: ref, Cursor: cursor, GameID: state.AIControl.GameID, RulesHash: state.Rules.ContentHash, CatalogHash: state.AIControl.CatalogHash, Turn: state.Phase.Turn, Revision: state.Revision, Sequence: state.EventSequence}
	if command != nil {
		request.Command = *command
		if command.AI != nil {
			request.ProposedWork = &command.AI.Next
		}
	}
	if old, present := findAIPlayerWork(state.AIControl, cursor.PlayerID); present {
		request.OldWork = &old
	}
	request = cloneNativeProgressRequest(request)
	origin := &nativeParticipantProgressOrigin{scope: cloneNativeProgressRequest(request), state: state, purpose: purpose}
	if scope != nil {
		if a, handled, err := sources.lockedNativeIntent.choose(*scope, runtime, origin); handled || err != nil {
			return a, err
		}
	}
	sources.lockedNativeIntent.beforeUnrestrictedFactory()
	request.origin = origin
	// A shallow State escapes even on KnownNone or refusal.
	sources.disableTileSharing()
	var result *NativePolicyFactoryResult
	var err error
	if sources.PrepareNativePolicyResult != nil {
		result, err = sources.PrepareNativePolicyResult(state, request)
	} else {
		result, err = NativePreparedPolicyResult(sources.PrepareNativeParticipantProgress(state, request))
	}
	if err != nil {
		return nil, err
	}
	return result.afterFactory(origin)
}

func advanceNativeSourceCountry(state *State, admitted *NativeParticipantProgressAdmission) error {
	scope := admitted.origin.scope
	if scope.SourceCallback == nil {
		return ErrNativeSourceFrameUnavailable
	}
	// The value-only intent returned to the synchronous engine-owned scope;
	// no code with access to this world ran since the reference admission.
	if admitted.lockedIntent {
		if err := admitted.verifyIntentCallback(*state); err != nil {
			return err
		}
	} else if err := ValidateNativeSourceCallbackReference(*state, *scope.SourceCallback, scope.SourceCallback.Callback, scope.Cursor.PlayerID); err != nil {
		return err
	}
	index := nativeCountryPhaseIndex(scope.Cursor.Phase)
	if index < 1 || index >= len(nativeCountryPhases)-1 {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	callbacks := map[NativeParticipantPhase]NativeSourceCallbackKind{NativeParticipantPhaseGovernment: NativeSourceCallbackGovernment, NativeParticipantPhasePublicWorks: NativeSourceCallbackPublicWorks, NativeParticipantPhaseScience: NativeSourceCallbackScience, NativeParticipantPhaseResearch: NativeSourceCallbackResearch, NativeParticipantPhaseMap: NativeSourceCallbackMapAnalysis}
	if callbacks[scope.Cursor.Phase] != scope.SourceCallback.Callback {
		return ErrNativeSourceFrameUnavailable
	}
	player, _ := playerByIDValue(*state, scope.Cursor.PlayerID)
	nation := nationForID(state, player.NationID)
	if !reflect.DeepEqual(nation.NativeParticipant, &scope.Cursor) {
		return ErrNativeSourceFrameUnavailable
	}
	nation.NativeParticipant = cloneNativeParticipantCursor(nation.NativeParticipant)
	nation.NativeParticipant.Phase = nativeCountryPhases[index+1]
	return enterSourceCallbackAfterBeginWrites(state, callbacks[nation.NativeParticipant.Phase], *scope.SourceCallback)
}

func enterNativeSourceCallback(state *State, kind NativeSourceCallbackKind) error {
	return enterSourceCallbackWithAdmission(state, kind, frameNeedsAdmission)
}

type callbackFrameAdmission uint8

const (
	frameNeedsAdmission callbackFrameAdmission = iota
	frameAlreadyAdmitted
	frameAfterPolicyOrdinal
)

func enterSourceCallbackWithAdmission(state *State, kind NativeSourceCallbackKind, admission callbackFrameAdmission) error {
	return enterSourceCallback(state, kind, admission, nil)
}

func enterSourceCallbackAfterBeginWrites(state *State, kind NativeSourceCallbackKind, prior NativeSourceCallbackReference) error {
	return enterSourceCallback(state, kind, frameAlreadyAdmitted, &prior)
}

func enterSourceCallback(state *State, kind NativeSourceCallbackKind, admission callbackFrameAdmission, beginWrites *NativeSourceCallbackReference) error {
	return advanceCallbackOrdinal(state, kind, func(actor string, runtime *rules.RuntimeRules) error {
		switch admission {
		case frameAfterPolicyOrdinal:
			// Ordinal resolution still precedes input admission. Current changed, but
			// only the FIFO-dependent matching proofs can see that policy write.
			if err := validateFIFOOnlyCandidate(*state, runtime); err != nil {
				return err
			}
			fallthrough
		case frameAlreadyAdmitted:
			if beginWrites != nil {
				if err := validateBeginParticipantWrites(*state, runtime, *beginWrites); err != nil {
					return err
				}
			}
			return enterValidatedNativeSourceFrame(context.Background(), state, NativeSourceStageCallback, actor, runtime)
		default:
			return enterNativeSourceFrame(state, NativeSourceStageCallback, actor, runtime)
		}
	})
}

func advanceCallbackOrdinal(state *State, kind NativeSourceCallbackKind, enter func(string, *rules.RuntimeRules) error) error {
	if state.NativeSourcePreflight || state.NativeSourceTurn == nil || state.NativeSourceTurn.Events == nil || state.NativeSourceTurn.Events.Current == nil {
		return ErrNativeSourceFrameUnavailable
	}
	current := state.NativeSourceTurn.Events.Current
	runtime, err := readOnlyRuntimeForState(*state)
	if err != nil {
		return err
	}
	ordinal, known := nativeSourceCallbackOrdinal(current.Kind, kind, runtime)
	if !known {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	actor := state.NativeSourceTurn.Events.SelectedActor
	err = enter(actor, runtime)
	if err != nil {
		return err
	}
	state.NativeSourceTurn.Events = cloneNativeSourceEvents(state.NativeSourceTurn.Events)
	current = state.NativeSourceTurn.Events.Current
	current.Callback, current.CallbackOrdinal, current.CallbackFrameGeneration = kind, ordinal, state.NativeSourceTurn.Generation
	return nil
}
