package engine

import (
	"context"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Entry admits ONLY the actual queue head. BeginTurn assigns old+1 before any
// player handler; a physical leaf preserves the already selected source round.
// No current parent can be displaced by an AfterCurrent child.
func beginNativeSourceEvent(state *State, execution ...*nativeSourceResolutionSession) error {
	return beginSourceEventWithClone(state, cloneNativeSourceTurn, execution...)
}

// The dispatcher may transfer a fully detached, writer-normalized scheduler
// from the immediately preceding terminal handler. This receipt is lexical to
// one drain iteration, not stored on the session: yields, Director actions and
// factories cannot preserve it. Do not inherit admission; both checks still run.
func (s *nativeSourceResolutionSession) beginAfterPrivateWriter(state *State, dispatcherContext context.Context, prior *NativeSourceTurnState) error {
	clone := cloneNativeSourceTurn
	if s != nil && state != nil && state == s.state && dispatcherContext == context.Background() && s.ctx == context.Background() {
		if prior != nil && prior == state.NativeSourceTurn {
			clone = clonePrivateWriterSuccessor
		}
		// No preceding complete-world admission is assumed. Reopen the actual
		// raw input, but read unchanged slot work through this writer's own
		// established certificates. Never inherit a producer's input proof.
		a := s.callbackDispatchAdmission()
		if a != nil && a.session == s && a.producer == nil && a.ownsSlotRead() && a.slots.world != nil {
			return beginSourceEventWithReader(state, clone, a, s)
		}
	}
	return beginSourceEventWithClone(state, clone, s)
}

// The preceding event completed on this private branch and applied the
// scheduler's writer normalization. No factory, external poll, or scheduler
// write intervened. Preserve ordinary validation of both FIFO states.
func (s *nativeSourceResolutionSession) beginPrivateWriterSuccessor() error {
	return beginSourceEventWithClone(s.state, clonePrivateWriterSuccessor, s)
}

func clonePrivateWriterSuccessor(h *NativeSourceTurnState) *NativeSourceTurnState {
	next := cloneSourceTurnWithoutScheduler(h)
	next.Scheduler = h.Scheduler
	return next
}

func beginSourceEventWithClone(state *State, clone func(*NativeSourceTurnState) *NativeSourceTurnState, execution ...*nativeSourceResolutionSession) error {
	return beginSourceEventWithReader(state, clone, nil, execution...)
}

func beginSourceEventWithReader(state *State, clone func(*NativeSourceTurnState) *NativeSourceTurnState, reader *closedDispatchAdmission, execution ...*nativeSourceResolutionSession) error {
	if state == nil || state.NativeSourcePreflight || state.NativeSourceTurn == nil || state.NativeSourceTurn.Events == nil {
		return ErrNativeSourceFrameUnavailable
	}
	runtime, err := readOnlyRuntimeForState(*state)
	if err != nil {
		return err
	}
	if runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion {
		return ErrNativeSourceFrameUnavailable
	}
	read := participantValidationRead{state: state, runtime: runtime}
	if err := reader.validateRead(&read); err != nil {
		return err
	}
	var publish fifoHeaderPublisher
	if reader != nil {
		// Only the two internal FIFO clones above can follow this read. The
		// candidate still checks the actual changed queue, clock and rows.
		publish = reader.publishFIFOEntry
	}
	return read.beginSourceEvent(clone, publish, execution...)
}

// Used only between private FIFO consumption and entry. The consumption
// candidate was admitted under trial.runtime; reads
// of the next head do not change that result. Borrowed polls still require
// independent admission, as do other rules or codecs. The new candidate
// below is always validated: its changed generation is not a read epoch.
func (trial *nativeSourceResolutionSession) beginJustFinishedPrivateEvent() error {
	return trial.beginAdmittedFIFOEvent(clonePrivateEventFrontier)
}

// Dispatcher ingress also performs a complete turn validation. It can share
// that read, but must detach the candidate from caller-owned input as usual.
func (trial *nativeSourceResolutionSession) beginAdmittedFIFOEvent(clone func(*NativeSourceTurnState) *NativeSourceTurnState) error {
	if trial.state == nil || trial.state.NativeSourcePreflight || trial.state.NativeSourceTurn == nil || trial.state.NativeSourceTurn.Events == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if trial.ctx != context.Background() {
		return beginSourceEventWithClone(trial.state, clone, trial)
	}
	pinned, err := readOnlyRuntimeForState(*trial.state)
	if err != nil {
		return err
	}
	if pinned == nil || pinned.NativeSourceEventsVersion != rules.NativeSourceEventsVersion {
		return ErrNativeSourceFrameUnavailable
	}
	if !rules.EqualRuntimeRules(pinned, trial.runtime) {
		if err := validateNativeSourceTurn(*trial.state, pinned); err != nil {
			return err
		}
	}
	return beginValidatedNativeSourceEvent(trial.state, pinned, clone, trial.callbackDispatchAdmission().publishFIFOEntry, trial)
}

// Callers validated this exact input. The newly entered callback gets
// its own validation; the publisher sees only its header, never a proposed world.
func beginValidatedNativeSourceEvent(state *State, runtime *rules.RuntimeRules, clone func(*NativeSourceTurnState) *NativeSourceTurnState, publishHeader fifoHeaderPublisher, execution ...*nativeSourceResolutionSession) error {
	read := participantValidationRead{state: state, runtime: runtime}
	return read.beginSourceEvent(clone, publishHeader, execution...)
}

func (read *participantValidationRead) beginSourceEvent(clone func(*NativeSourceTurnState) *NativeSourceTurnState, publishHeader fifoHeaderPublisher, execution ...*nativeSourceResolutionSession) error {
	state, runtime := read.state, read.runtime
	p := state.NativeSourceTurn.Events
	if p.Current != nil || p.Pause != "" || len(p.Queue) == 0 {
		return ErrNativeSourceFrameUnavailable
	}
	event := p.Queue[0]
	if state.NativeSourceTurn.Stage != NativeSourceStageDispatch && (state.NativeSourceTurn.Generation != 1 || event.Kind != NativeSourceEventBeginTurn) {
		return ErrNativeSourceFrameUnavailable
	}
	if event.Turn != state.Phase.Turn {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if event.Actor != p.SelectedActor {
		// BuyFront has only a City argument. Its producer belongs to the old
		// End, while the actual selected context can already be the next player.
		if event.Kind != NativeSourceEventBuyFront {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		if err := nativeSourceBuyFrontInputs(*state, event, runtime); err != nil {
			return err
		}
	}
	participant := read.actors[event.Actor]
	if participant == nil {
		// This is the last participant lookup on the input. An entry without
		// an earlier cursor read does not need to build a new cursor map.
		catalog := validationCatalogForRuntime(runtime)
		catalog.verified = read.program
		var err error
		participant, err = validatedParticipantCursorWithCatalog(*state, event.Actor, runtime, &catalog)
		if err != nil {
			return ErrNativeSourceFrameUnavailable
		}
	}
	if participant == nil || participant.SourceRound == nil {
		return ErrNativeSourceFrameUnavailable
	}
	// Non-Begin heads read only the scalar from this point forward. Begin
	// advances the cursor, so detach it before any candidate writes.
	round := *participant.SourceRound
	var cursor *NativeParticipantCursor
	if event.Kind == NativeSourceEventBeginTurn {
		cursor = cloneNativeParticipantCursor(participant)
	}
	callback := NativeSourceCallbackKind("")
	switch event.Kind {
	case NativeSourceEventProposalReady, NativeSourceEventProposalShown, NativeSourceEventContinueDiplomacy, NativeSourceEventToggleInitiative, NativeSourceEventProposalRejected:
		if !nativeProposalNotificationsSupported(runtime) {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		callback = NativeSourceCallbackKind(event.Kind)
		if event.Kind == NativeSourceEventProposalRejected {
			callback = nativeSourceRejectCallbacks[0]
		}
	case NativeSourceEventBattle, NativeSourceEventStartCombat, NativeSourceEventRunCombat, NativeSourceEventCombatKill, NativeSourceEventBattleAftermath, NativeSourceEventVictoryMove, NativeSourceEventCombatMoveArmy, NativeSourceEventCombatMoveUnits:
		if len(execution) != 1 || execution[0] == nil || execution[0].state != state {
			return ErrNativeSourceFrameUnavailable
		}
		if err := execution[0].nativeCombatEventInputs(event); err != nil {
			return err
		}
		callback = nativeCombatCallback(event.Kind)
	case NativeSourceEventSettle, NativeSourceEventCreateCity, NativeSourceEventKillFounder:
		if err := nativeSourceFoundingEventInputs(*state, event, runtime); err != nil {
			return err
		}
		switch event.Kind {
		case NativeSourceEventSettle:
			callback = NativeSourceCallbackSettle
		case NativeSourceEventCreateCity:
			callback = NativeSourceCallbackCreateCity
		case NativeSourceEventKillFounder:
			callback = NativeSourceCallbackKillFounder
		}
	case NativeSourceEventBeginTurn:
		// An old owner's paid tail must run before this real next Begin; a
		// reordered canonical queue cannot turn later funding into valid history.
		if err := validatePaidRushPurchases(*state, runtime); err != nil {
			return err
		}
		if round == math.MaxInt32 || event.PlayerRound != round+1 {
			return fmt.Errorf("source BeginTurn round is not actual old+1")
		}
		callback = NativeSourceCallbackPlayerBegin
	case NativeSourceEventEndTurn:
		callback = NativeSourceCallbackPlayerEnd
	case NativeSourceEventKillTradeRoute:
		callback = NativeSourceCallbackKillTradeRoute
	case NativeSourceEventKillPop:
		callback = NativeSourceCallbackKillPop
	case NativeSourceEventGrantAdvance:
		callback = NativeSourceCallbackGrantAdvance
	case NativeSourceEventSendGood:
		callback = NativeSourceCallbackSendGood
	case NativeSourceEventBuyFront:
		if err := nativeSourceBuyFrontInputs(*state, event, runtime); err != nil {
			return err
		}
		callback = NativeSourceCallbackBuyFront
	case NativeSourceEventSellBuilding:
		callback = NativeSourceCallbackSellBuilding
	case NativeSourceEventOpenInitialCityInterface:
		if !nativeSourceScriptsExcludeEvent(runtime, "OpenInitialCityInterface") {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		callback = NativeSourceCallbackOpenInitialCityInterface
	case NativeSourceEventMakePop:
		callback = NativeSourceCallbackMakePop
	case NativeSourceEventCityInfluenceChanged:
		callback = NativeSourceCallbackCityInfluenceChanged
	case NativeSourceEventCityPreProduction:
		callback = NativeSourceCallbackCityPreProduction
	case NativeSourceEventProcessMatches:
		if err := nativeSourceMatchParticipantInputs(*state, event.Actor, runtime); err != nil {
			return err
		}
		if err := admittedMatchRosterInputs(*state, event.Actor, runtime); err != nil {
			return err
		}
		callback = NativeSourceCallbackProcessSquadChanges
	case NativeSourceEventBeginTurnExecute:
		if err := nativeSourceEmptyArmyExecutionInputs(*state, event, runtime); err != nil {
			return err
		}
		callback = NativeSourceCallbackBeginTurnExecute
	case NativeSourceEventBeginArmy:
		if err := nativeSourceArmyBeginInputs(*state, event, runtime); err != nil {
			return err
		}
		callback = NativeSourceCallbackBeginArmy
	case NativeSourceEventUnitVision, NativeSourceEventCityVision:
		if err := nativeSourceUnitVisionInputs(*state, event, runtime); err != nil {
			return err
		}
		callback = NativeSourceCallbackUnitVision
	case NativeSourceEventBeginUnit:
		if err := nativeSourceUnitBeginInputs(*state, event, runtime); err != nil {
			return err
		}
		callback = NativeSourceCallbackBeginUnit
	case NativeSourceEventBeginScheduler:
		if !nativeSourcePlayerScriptsExclude(runtime, "BeginScheduler") {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		if err := nativeSourceBeginSchedulerEntry(*state, event, runtime); err != nil {
			return err
		}
		callback = NativeSourceCallbackConsiderNuclearWar
	case NativeSourceEventAIFinishBegin:
		if _, err := nativeSourceGovernorDemandInput(context.Background(), *state, event.Actor, runtime, schedulerAlreadyChecked); err != nil {
			return err
		}
		callback = NativeSourceCallbackAIFinishBegin
	case NativeSourceEventStartMovePhase:
		if !nativeSourcePlayerScriptsExclude(runtime, "StartMovePhase") {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		callback = NativeSourceCallbackStartMovePhase
	case NativeSourceEventFearMotivation, NativeSourceEventDesireMotivation, NativeSourceEventReactionMotivation:
		if err := validateNativeNegotiationEvent(*state, event); err != nil {
			return err
		}
		ordered := nativeNegotiationCallbacks(event.Kind, runtime)
		if len(ordered) == 0 {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		callback = ordered[0]
	case NativeSourceEventStartNegotiations:
		if _, err := nativeSourceNegotiationRoute(context.Background(), *state, event.Actor, runtime); err != nil {
			return err
		}
		callback = NativeSourceCallbackStartNegotiations
	case NativeSourceEventNextDiplomaticState:
		if _, _, err := nativeSourceDiplomaticSelection(*state, event, runtime); err != nil {
			return err
		}
		callback = NativeSourceCallbackDiplomaticMakeFriend
	case NativeSourceEventNextStrategicState:
		if !nativeSourcePlayerScriptsExclude(runtime, "NextStrategicState") {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		if _, err := nativeSourceStrategicObservation(context.Background(), *state, event.Actor, runtime); err != nil {
			return err
		}
		callback = NativeSourceCallbackStrategicDefense
	case NativeSourceEventComputeMotivations:
		row := nativeDiplomaticParticipantFor(state, event.Actor)
		if row == nil || row.Attributes == nil || row.BeginCaches == nil || row.BeginCaches.LastReset == nil || row.Attributes.Callback.PlayerRound != event.PlayerRound || row.BeginCaches.LastReset.PlayerRound != event.PlayerRound {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		if !nativeSourcePlayerScriptsExclude(runtime, "ComputeMotivations") {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		facts, err := nativeSourceOwnMotivationFacts(context.Background(), *state, event.Actor, runtime, schedulerAlreadyChecked)
		if err != nil {
			return err
		}
		if facts.RoundsToDisaster == nil && !facts.PollutionDisasterInactive {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		callback = NativeSourceCallbackMotivationFearPollution
	case NativeSourceEventFinishBuildPhase:
		if !nativeSourcePlayerScriptsExclude(runtime, "FinishBuildPhase") {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		callback = NativeSourceCallbackFinishBuildPhase
	case NativeSourceEventFinishBegin:
		if !nativeSourcePlayerScriptsExclude(runtime, "FinishBeginTurn") {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		callback = NativeSourceCallbackFinishBegin
	case NativeSourceEventBeginGovernment:
		if err := nativeSourceGovernmentInputs(*state, event.Actor, runtime, event.PlayerRound); err != nil {
			return err
		}
		callback = NativeSourceCallbackBeginGovernment
	case NativeSourceEventAttemptRevolt:
		if err := nativeSourceNonrevoltingInputs(*state, event.Actor, runtime); err != nil {
			return err
		}
		callback = NativeSourceCallbackAttemptRevolt
	case NativeSourceEventBeginEndGame:
		if !nativeSourcePlayerScriptsExclude(runtime, "BeginTurnEndGame") {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		callback = NativeSourceCallbackBeginEndGame
	case NativeSourceEventBeginAgreements:
		if err := nativeSourceEmptyLegacyAgreementInputs(*state, event.Actor, runtime); err != nil {
			return err
		}
		callback = NativeSourceCallbackBeginAgreements
	case NativeSourceEventBeginImprovements:
		if _, _, err := nativeSourceImprovementPool(state, event.Actor, runtime); err != nil {
			return err
		}
		callback = NativeSourceCallbackBeginImprovements
	case NativeSourceEventCreateImprovement:
		if err := nativeSourceCreateImprovementInputs(*state, event.Actor, runtime); err != nil {
			return err
		}
		callback = NativeSourceCallbackCreateImprovement
	case NativeSourceEventImprovementAddTurn, NativeSourceEventImprovementComplete:
		if _, err := sourceImprovementForEvent(state, event, runtime); err != nil {
			return err
		}
		callback = NativeSourceCallbackKind(event.Kind)
	case NativeSourceEventBeginSupport:
		if err := nativeSourceSupportInputs(*state, event.Actor, runtime); err != nil {
			return err
		}
		callback = NativeSourceCallbackBeginSupport
	case NativeSourceEventCityBegin:
		if err := nativeSourceCityBeginInputs(*state, event, runtime); err != nil {
			return err
		}
		callback = NativeSourceCallbackCityBegin
	case NativeSourceEventMoveOrder, NativeSourceEventMoveArmy, NativeSourceEventFinishMove, NativeSourceEventMoveUnits:
		if len(execution) != 1 || execution[0] == nil {
			return ErrNativeSourceFrameUnavailable
		}
		if err := execution[0].nativeSourceMoveEventInputs(event); err != nil {
			return err
		}
		switch event.Kind {
		case NativeSourceEventMoveOrder:
			callback = NativeSourceCallbackMoveOrder
		case NativeSourceEventMoveArmy:
			callback = NativeSourceCallbackMoveArmy
		case NativeSourceEventFinishMove:
			callback = NativeSourceCallbackFinishMove
		case NativeSourceEventMoveUnits:
			callback = NativeSourceCallbackMoveUnits
		}
	case NativeSourceEventClearOrders, NativeSourceEventSettleOrder:
		if _, err := nativeSourceMatchedOrderBinding(*state, event); err != nil {
			if _, clearErr := nativeSourceMatchedClearBinding(*state, event); clearErr != nil {
				return err
			}
		}
		callback = NativeSourceCallbackClearOrders
		if event.Kind == NativeSourceEventSettleOrder {
			callback = NativeSourceCallbackSettleOrder
		}
	case NativeSourceEventBombardOrder:
		if len(execution) != 1 || execution[0] == nil || execution[0].state != state {
			return ErrNativeSourceFrameUnavailable
		}
		if err := execution[0].nativeSourceBombardOrderInputs(event); err != nil {
			return err
		}
		callback = NativeSourceCallbackBombardOrder
	case NativeSourceEventEntrenchOrder, NativeSourceEventEntrenchUnit:
		if _, _, _, err := nativeSourceEntrenchBinding(*state, event); err != nil {
			return err
		}
		callback = NativeSourceCallbackEntrenchOrder
		if event.Kind == NativeSourceEventEntrenchUnit {
			callback = NativeSourceCallbackEntrenchUnit
		}
	case NativeSourceEventCreateBuilding:
		if err := nativeSourceCreateBuildingInputs(*state, event, runtime); err != nil {
			return err
		}
		callback = NativeSourceCallbackCreateBuilding
	case NativeSourceEventCreateUnit:
		if err := nativeSourceCreateUnitInputs(*state, event, runtime); err != nil {
			return err
		}
		callback = NativeSourceCallbackCreateUnit
	case NativeSourceEventCreatedArmy:
		if err := nativeSourceCreatedArmyInputs(*state, event); err != nil {
			return err
		}
		callback = NativeSourceCallbackCreatedArmy
	case NativeSourceEventZeroProduction:
		if err := nativeSourceZeroProductionInputs(*state, event); err != nil {
			return err
		}
		callback = NativeSourceCallbackZeroProduction
	case NativeSourceEventBuildFront:
		if err := nativeSourceUnfundedOrEmptyBuildFrontInputs(*state, event, runtime); err != nil {
			return err
		}
		callback = NativeSourceCallbackBuildFront
	case NativeSourceEventBeginProduction:
		// Admission remains conditional on actual first-pass/contribution/Place
		// history. A current census cannot initialize missing historical inputs.
		if err := nativeSourceProductionCityInputs(*state, event, runtime); err != nil {
			return err
		}
		callback = NativeSourceCallbackBeginProduction
	case NativeSourceEventWormholeTurn:
		callback = NativeSourceCallbackWormholeTurn
	case NativeSourceEventPlayerPatience:
		callback = NativeSourceCallbackPlayerPatience
	case NativeSourceEventPeaceMovement:
		callback = NativeSourceCallbackPeaceMovement
	case NativeSourceEventPollutionTurn:
		callback = NativeSourceCallbackPollutionTurn
	case NativeSourceEventNukeCity:
		callback = NativeSourceCallbackNukeCity
	case NativeSourceEventKillTile:
		callback = NativeSourceCallbackKillTile
	case NativeSourceEventResetMovement:
		if !nativeSourcePlayerScriptsExclude(runtime, "ResetAllMovement") {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		callback = NativeSourceCallbackResetMovement
	case NativeSourceEventBeginAllCities:
		if runtime.NativeReadiness == nil || runtime.NativeReadiness.Version != rules.NativeReadinessAllCitiesVersion {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		callback = NativeSourceCallbackBeginAllCities
	default:
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if event.Kind != NativeSourceEventBeginTurn {
		initial := len(execution) == 1 && execution[0] != nil && execution[0].state == state && execution[0].permitsInitialCityEvent(event)
		if event.PlayerRound != round || event.PlayerRound < 1 && !initial {
			return fmt.Errorf("physical source event rebound selected round")
		}
	}
	if state.NativeSourceTurn.Generation == math.MaxUint64 {
		return fmt.Errorf("native source frame generation exhausted")
	}
	// Entry is atomic across frontier/header/cursor. A Dispatch stage deliberately
	// cannot carry a Current callback, so no invalid intermediate is validated.
	next := *state
	next.NativeSourceTurn = clone(state.NativeSourceTurn)
	if event.Kind == NativeSourceEventBeginTurn {
		if err := beginNativeSourceInvocation(next, cursor, event); err != nil {
			return err
		}
		next.Nations = append([]Nation(nil), state.Nations...)
		player, _ := playerByIDValue(next, event.Actor)
		nation := nationForID(&next, player.NationID)
		nation.NativeParticipant = cursor
		round := event.PlayerRound
		cursor.SourceRound = &round
	}
	header := next.NativeSourceTurn
	header.Generation++
	header.Stage, header.Actor = NativeSourceStageCallback, event.Actor
	if event.Kind == NativeSourceEventBuyFront {
		header.Actor = p.SelectedActor
	}
	header.EnteredRevision, header.EnteredSequence = state.Revision, state.EventSequence
	frontier := header.Events
	event = frontier.Queue[0] // use the detached argument pointers, not the input head
	frontier.Queue = append([]NativeSourceEvent{}, frontier.Queue[1:]...)
	event.Callback = callback
	event.CallbackOrdinal = 0
	event.CallbackFrameGeneration = header.Generation
	frontier.Current = &event
	if publishHeader != nil && event.Kind != NativeSourceEventBeginTurn {
		return publishHeader(state, header, runtime)
	}
	var admission *closedDispatchAdmission
	if len(execution) == 1 && execution[0] != nil && execution[0].state == state {
		admission = execution[0].callbackDispatchAdmission()
	}
	if err := admission.validateChangedWorld(next, runtime); err != nil {
		return err
	}
	*state = next
	return nil
}
