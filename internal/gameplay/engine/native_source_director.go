package engine

import (
	"context"
	"fmt"
	"reflect"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const nativeSourceDirectorVersion = "ctp2-headless-source-director-v1"

// Director::AddBeginScheduler queues a Director item, not a GEV callback. The
// headless integration drains it only after the current GEV queue quiesces,
// matching GameEventManager::Process's non-reentrant complete-queue drain.
// Held is the real scheduler sequence lifetime, not an ordinary-work grant.
type NativeSourceDirectorState struct {
	End         *NativeSourceEndTurnAction         `json:"end,omitempty"`
	GameActions *NativeSourceGameActions           `json:"game_actions,omitempty"`
	Version     string                             `json:"version"`
	Queue       []NativeSourceBeginSchedulerAction `json:"queue"`
	Held        *NativeSourceBeginSchedulerAction  `json:"held,omitempty"`
}

// Director constructor count0/end-requestfalse; absent old history is unknown.
type NativeSourceGameActions struct {
	Count            int32 `json:"count"`
	EndTurnRequested bool  `json:"end_turn_requested"`
}

func (p *NativeSourceGameActions) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceGameActions
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	if next.Count < 0 || next.Count > MaxNativeSourceEvents || (next.EndTurnRequested && next.Count == 0) {
		return fmt.Errorf("unsupported source pending game actions")
	}
	*p = NativeSourceGameActions(next)
	return nil
}

type NativeSourceBeginSchedulerAction struct {
	SchedulerEventSerial uint64                        `json:"scheduler_event_serial,omitempty"`
	Actor                string                        `json:"actor"`
	Cause                NativeSourceCallbackReference `json:"cause"`
}
type NativeSourceNegotiations struct {
	Traversal            *NativeNegotiationTraversal   `json:"traversal,omitempty"`
	Callback             NativeSourceCallbackReference `json:"callback"`
	OutstandingProposals int32                         `json:"outstanding_proposals"`
}

func (p *NativeSourceDirectorState) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceDirectorState
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeSourceDirectorState(next)
	return nil
}
func (p *NativeSourceBeginSchedulerAction) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceBeginSchedulerAction
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeSourceBeginSchedulerAction(next)
	return nil
}
func (p *NativeSourceNegotiations) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceNegotiations
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeSourceNegotiations(next)
	return nil
}
func cloneNativeSourceDirector(p *NativeSourceDirectorState) *NativeSourceDirectorState {
	if p == nil {
		return nil
	}
	next := *p
	next.End = copyMapValue(p.End)
	next.GameActions = copyMapValue(p.GameActions)
	if p.Queue != nil {
		next.Queue = append([]NativeSourceBeginSchedulerAction{}, p.Queue...)
	}
	next.Held = copyMapValue(p.Held)
	return &next
}
func (read *participantValidationRead) validateNativeSourceNegotiations(row NativeDiplomaticParticipant) error {
	n := row.Negotiations
	if n == nil {
		return nil
	}
	if n.Traversal != nil {
		return read.validateNativeNegotiationTraversal(row)
	}
	if n.OutstandingProposals != 0 {
		return fmt.Errorf("positive outstanding proposal writers unavailable")
	}
	return read.validateNativeNegotiationReference(n.Callback, row.PlayerID)
}
func (read *participantValidationRead) validateNativeNegotiationReference(ref NativeSourceCallbackReference, actor string) error {
	state, runtime := *read.state, read.runtime
	cursor, err := read.cursor(actor)
	if err != nil {
		return err
	}
	if cursor == nil || cursor.SourceRound == nil || state.NativeSourceTurn == nil || state.NativeSourceTurn.Events == nil || state.NativeDiplomacy == nil {
		return ErrNativeSourceFrameUnavailable
	}
	ordinal, known := nativeSourceCallbackOrdinal(ref.EventKind, ref.Callback, runtime)
	validCause := ref.EventKind == NativeSourceEventStartNegotiations && ref.Callback == NativeSourceCallbackStartNegotiations ||
		ref.EventKind == NativeSourceEventReactionMotivation && ref.Callback == NativeSourceCallbackNewProposal ||
		ref.EventKind == NativeSourceEventContinueDiplomacy && ref.Callback == NativeSourceCallbackKind(NativeSourceEventContinueDiplomacy)
	if !known || !validCause || ref.CallbackOrdinal != ordinal || ref.Version != rules.NativeSourceEventsVersion || ref.Actor != actor || ref.EventActor != actor || ref.NativeIdentityHash != cursor.NativeIdentityHash || ref.ProgramHash != state.NativeDiplomacy.CatalogHash || ref.RulesHash != state.Rules.ContentHash || ref.FrameStage != NativeSourceStageCallback || ref.MatchCycle != 0 {
		return fmt.Errorf("unbound negotiation source namespace")
	}
	if ref.EventKind == NativeSourceEventStartNegotiations && ref.SubjectID != "" {
		return fmt.Errorf("start negotiations cannot address a single peer")
	}
	if ref.PlayerRound < 1 || ref.PlayerRound > *cursor.SourceRound || ref.FrameTurn < cursor.Genesis.Turn || ref.FrameTurn > state.Phase.Turn || ref.ParticipantInvocation == 0 || ref.ParticipantInvocation > cursor.Invocation || ref.FrameGeneration == 0 || ref.FrameGeneration > state.NativeSourceTurn.Generation || ref.EventSerial == 0 || ref.EventSerial >= state.NativeSourceTurn.Events.NextSerial {
		return fmt.Errorf("unbound negotiation source clock")
	}
	return nil
}
func validateNativeSourceDirector(state State, runtime *rules.RuntimeRules) error {
	read := participantValidationRead{state: &state, runtime: runtime}
	return read.validateNativeSourceDirector()
}

func (read *participantValidationRead) validateNativeSourceDirector() error {
	state, runtime := *read.state, read.runtime
	if state.NativeSourceTurn == nil || state.NativeSourceTurn.Director == nil {
		return nil
	}
	d := state.NativeSourceTurn.Director
	if runtime == nil || runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || d.Version != nativeSourceDirectorVersion || d.Queue == nil || len(d.Queue) > MaxNativeSourceEvents {
		return fmt.Errorf("invalid source Director state")
	}
	if d.GameActions != nil {
		if d.GameActions.Count < 0 || d.GameActions.Count > MaxNativeSourceEvents || (d.GameActions.EndTurnRequested && d.End == nil) {
			return fmt.Errorf("unsupported source Director pending actions")
		}
		count := int32(0)
		if p := state.NativeSourceTurn.Events; p != nil {
			for _, event := range p.Queue {
				if event.Kind == NativeSourceEventBeginTurnExecute {
					count++
				}
			}
			if p.Current != nil && p.Current.Kind == NativeSourceEventBeginTurnExecute {
				count++
			}
		}
		if p := state.NativeSourceTurn.Events; p != nil {
			count += nativeCombatPendingCount(p.Combat)
		}
		if count != d.GameActions.Count {
			return fmt.Errorf("Director pending count lost actual army execution events")
		}
	}
	if err := read.validateNativeSourceDirectorEnd(); err != nil {
		return err
	}
	for _, a := range d.Queue {
		if a.SchedulerEventSerial != 0 {
			return fmt.Errorf("queued Director action claimed premature dispatch")
		}
	}
	actions := d.Queue
	if d.Held != nil {
		if d.Held.SchedulerEventSerial == 0 {
			return fmt.Errorf("held Director sequence has no actual event")
		}
		matched := false
		p := state.NativeSourceTurn.Events
		if p == nil {
			return ErrNativeSourceFrameUnavailable
		}
		pending := p.Queue
		if p.Current != nil {
			pending = append(append([]NativeSourceEvent{}, pending...), *p.Current)
		}
		for _, event := range pending {
			if event.Serial == d.Held.SchedulerEventSerial && event.Actor == d.Held.Actor && event.Kind == NativeSourceEventBeginScheduler {
				matched = true
			}
		}
		if !matched {
			return fmt.Errorf("held Director sequence lost actual scheduler event")
		}
		actions = append(append([]NativeSourceBeginSchedulerAction{}, actions...), *d.Held)
	}
	seen := map[uint64]bool{}
	for _, a := range actions {
		if err := read.validateNativeNegotiationReference(a.Cause, a.Actor); err != nil {
			return err
		}
		if a.Actor != state.NativeSourceTurn.Events.SelectedActor || seen[a.Cause.EventSerial] {
			return fmt.Errorf("rebound/duplicate Director action")
		}
		seen[a.Cause.EventSerial] = true
		row := nativeDiplomaticParticipantFor(&state, a.Actor)
		civilization, err := nativeNegotiationCivilizationIndex(state, a.Actor, runtime)
		if err != nil {
			return err
		}
		if civilization != 0 {
			if row == nil || row.Negotiations == nil {
				return fmt.Errorf("Director action lost negotiation")
			}
			if t := row.Negotiations.Traversal; t != nil && t.Released != nil {
				return fmt.Errorf("released negotiation cannot schedule again")
			}
			cause, known := nativeCompletedNegotiationCause(row.Negotiations)
			if !known || cause != a.Cause {
				return fmt.Errorf("Director action lost actual negotiation cause")
			}
			if cause.EventKind == NativeSourceEventReactionMotivation {
				end := false
				for _, c := range row.Negotiations.Traversal.Cycles {
					if c.ReactionSerial == cause.EventSerial && c.PeerID == cause.SubjectID && row.BeginCaches != nil && int(c.Index) == len(row.BeginCaches.Motivations) {
						end = true
						break
					}
				}
				if !end {
					return fmt.Errorf("Director lost terminal end iterator")
				}
			}
		} else if a.Cause.EventKind != NativeSourceEventStartNegotiations {
			return fmt.Errorf("civilization-zero Director bypassed start negotiations")
		}
	}
	return nil
}

// A directly rejected proposal finishes at ContinueDiplomacy. Otherwise a
// visited loop ends at the extra end-iterator Reaction. Start handles only
// an empty traversal (including the older closed-negotiation source path).
func nativeCompletedNegotiationCause(n *NativeSourceNegotiations) (NativeSourceCallbackReference, bool) {
	if n == nil || n.OutstandingProposals != 0 {
		return NativeSourceCallbackReference{}, false
	}
	t := n.Traversal
	if t == nil || t.Complete && len(t.Cycles) == 0 {
		return n.Callback, true
	}
	if !t.Complete {
		return NativeSourceCallbackReference{}, false
	}
	var last NativeSourceCallbackReference
	for _, c := range t.Cycles {
		var terminal *NativeSourceCallbackReference
		if c.Offer != nil {
			terminal = c.Offer.Continued
		} else if c.MotivationSerial == 0 {
			terminal = c.ReactionResult
		}
		if terminal != nil && terminal.EventSerial > last.EventSerial {
			last = *terminal
		}
	}
	return last, last.EventSerial != 0
}

// CtpAi checks the civilization DATABASE ordinal, not native player index or
// personality ordinal. Keep those three distinct source identities separate.
func nativeNegotiationCivilizationIndex(state State, actor string, runtime *rules.RuntimeRules) (int, error) {
	player, known := playerByIDValue(state, actor)
	if !known || runtime == nil || runtime.NativePersonalities == nil {
		return 0, ErrNativeSourceFrameUnavailable
	}
	nation := nationForID(&state, player.NationID)
	if nation == nil || nation.NativeIdentity == nil {
		return 0, ErrNativeSourceFrameUnavailable
	}
	for _, civilization := range runtime.NativePersonalities.Civilizations {
		if strings.EqualFold(civilization.ID, nation.NativeIdentity.CivilizationID) {
			if civilization.SourceIndex == nil {
				return 0, ErrNativeSourceTurnCallbacksUnavailable
			}
			return *civilization.SourceIndex, nil
		}
	}
	return 0, ErrNativeSourceFrameUnavailable
}

func nativeSourceClosedNegotiations(ctx context.Context, state State, actor string, runtime *rules.RuntimeRules) error {
	if ctx == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if state.NativeSourceTurn == nil || state.NativeSourceTurn.Director == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if err := validateNativeSourceDirector(state, runtime); err != nil {
		return err
	}
	civilization, err := nativeNegotiationCivilizationIndex(state, actor, runtime)
	if err != nil {
		return err
	}
	if civilization != 0 {
		if _, err := nativeSourceClosedNegotiationPeers(ctx, state, actor, runtime); err != nil {
			return err
		}
	}
	row := nativeDiplomaticParticipantFor(&state, actor)
	if row == nil || row.PolicyCandidates == nil || (civilization != 0 && row.PolicyCandidates.LastStrategicSelection == nil) || row.BeginCaches == nil || row.BeginCaches.MotivationEvaluation == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if !nativeSourcePlayerScriptsExclude(runtime, "StartNegotiations") {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if len(state.NativeSourceTurn.Director.Queue) != 0 || state.NativeSourceTurn.Director.Held != nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	return nil
}

// The returned peers are the actual ascending normal source loop, not Players order.
func nativeSourceClosedNegotiationPeers(ctx context.Context, state State, actor string, runtime *rules.RuntimeRules) ([]Player, error) {
	if ctx == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cohort, err := nativeDiplomaticParticipantCohort(state)
	if err != nil {
		return nil, err
	}
	visited := []Player{}
	owner, _ := playerByIDValue(state, actor)
	humanChoice := runtime != nil && runtime.NativeFairMotivationsVersion == rules.NativeFairMotivationsVersion && owner.Controller == ControllerHuman && state.NativeSourceTurn != nil && state.NativeSourceTurn.HostContext != nil
	if humanChoice {
		if err := validateNativeSourceHostContext(state, runtime); err != nil {
			return nil, err
		}
	}
	for _, other := range cohort {
		if other.ID == actor || *other.NativeIndex == 0 {
			continue
		}
		if humanChoice {
			visited = append(visited, other)
			continue
		} // The headless host never selects an outgoing offer for a human.
		contact, err := nativeFairDiplomaticContact(ctx, state, actor, other.ID, runtime)
		if err != nil {
			return nil, err
		}
		if contact {
			if err := nativeSourceHumanOwnNeverNegotiationPeer(state, actor, other.ID, runtime); err != nil {
				return nil, err
			}
		}
		visited = append(visited, other)
	}
	return visited, nil
}

// Only the explicit standalone policy excludes retail's host/client and
// hotseat/email other-robots work. Missing history is not known-never.
func nativeSourceHumanOwnNeverNegotiationPeer(state State, actor, peer string, runtime *rules.RuntimeRules) error {
	h := state.NativeSourceTurn
	if h == nil || h.HostContext == nil || state.NativeDiplomacy == nil || state.NativeDiplomacy.GreetingBirth == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if err := validateNativeSourceHostContext(state, runtime); err != nil {
		return err
	}
	p, known := playerByIDValue(state, actor)
	if !known || p.Controller != ControllerHuman || p.NativeIndex == nil || *p.NativeIndex != 1 || state.NativeDiplomacy.GreetingBirth.SelectedActor != actor {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	// Keep the producer's bounded selected/visible-human role: additional or
	// changed human roles cannot acquire authority from an old birth archive.
	if state.NativeDiplomaticGenesis == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	for _, other := range state.Players {
		// This bounded constructor cohort has no joined source null-slot or
		// elimination mapping. Do not visit or rewrite a retired/unknown slot.
		if other.Lifecycle != PlayerActive {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		var controller *string
		for _, birth := range state.NativeDiplomaticGenesis.Entries {
			if birth.PlayerID == other.ID {
				controller = birth.BirthController
			}
		}
		if controller == nil || *controller != other.Controller || (other.Controller == ControllerHuman && other.ID != actor) {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	row := nativeDiplomaticParticipantFor(&state, actor)
	if row == nil || row.Greetings == nil || row.BirthTurn != 1 || row.BirthRevision != 0 || row.BirthSequence != 0 {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	peerBirthKnown := false
	for _, birth := range state.NativeDiplomacy.GreetingBirth.Participants {
		if birth.PlayerID == peer {
			peerBirthKnown = true
		}
	}
	if !peerBirthKnown {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if err := validateNativeDiplomaticGreetings(state, *row); err != nil {
		return err
	}
	for _, own := range row.Greetings.Peers {
		if own.PlayerID == peer && own.Stamp == nil {
			return nil
		}
	}
	return ErrNativeSourceTurnCallbacksUnavailable
}

// dh_beginScheduler executes only at GEV quiescence in this headless host.
// The real deferred item becomes a held sequence and produces an actual TAIL
// GEV_BeginScheduler. No caller can mint this dispatch from a cached reference.
func (s *nativeSourceResolutionSession) dispatchSourceDirector() error {
	if err := s.check(); err != nil {
		return err
	}
	p := s.state.NativeSourceTurn.Events
	d := s.state.NativeSourceTurn.Director
	if !s.processing || p.Current != nil || len(p.Queue) != 0 || s.state.NativeSourceTurn.Stage != NativeSourceStageDispatch || d == nil || d.Held != nil || len(d.Queue) == 0 {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if err := validateNativeSourceDirector(*s.state, s.runtime); err != nil {
		return err
	}
	var local *nativeSourceResolutionSession
	item := d.Queue[0]
	// Even an empty completed traversal may have a Start cause. Only the
	// non-traversal Director path shares the closed diplomat savepoint.
	if item.Cause.EventKind == NativeSourceEventStartNegotiations && nativeNegotiationsFor(*s.state, item.Actor) == nil {
		local = s.closedDiplomatTrial(0, nil)
	}
	trial, publish, err := s.directorTrial(local, func() (*nativeSourceResolutionSession, error) { return s.cloneActorTrial(0) })
	if err != nil {
		return err
	}
	action := trial.state.NativeSourceTurn.Director.Queue[0]
	action.SchedulerEventSerial = trial.state.NativeSourceTurn.Events.NextSerial
	if err := trial.insert(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventBeginScheduler, Actor: action.Actor}); err != nil {
		return err
	}
	// insert replaces the private source header; reacquire, do not update stale
	// slices/pointers held across the shared source insertion mutator.
	director := trial.state.NativeSourceTurn.Director
	director.Queue = append([]NativeSourceBeginSchedulerAction{}, director.Queue[1:]...)
	director.Held = &action
	if err := validateNativeSourceTurn(*trial.state, s.runtime); err != nil {
		return err
	}
	if err := s.check(); err != nil {
		return err
	}
	return publish()
}

func (s *nativeSourceResolutionSession) runClosedNegotiationsEvent(read callbackInputRead, fork *phasePolicyFork) error {
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing || (s.state.AIObservationTrace != nil && s.state.AIObservationTrace.nuclearExecution != nil) {
		return ErrNativeSourceFrameUnavailable
	}
	if err := nativeSourceClosedNegotiations(s.ctx, *s.state, s.actor, s.runtime); err != nil {
		return err
	}
	ref, err := read.reference(s, NativeSourceCallbackStartNegotiations)
	if err != nil {
		return err
	}
	local := s.closedDiplomatTrial(actorDiplomacy, fork)
	trial, publish, err := s.directorTrial(local, func() (*nativeSourceResolutionSession, error) { return s.cloneTrialWith(fork) })
	if err != nil {
		return err
	}
	// Diplomat::StartNegotiations3007 resets before its foreign-player loop;
	// no eligible contact means found=false. No proposal/body is minted.
	civilization, err := nativeNegotiationCivilizationIndex(*trial.state, s.actor, s.runtime)
	if err != nil {
		return err
	}
	// Civilization0 takes the earlier CtpAi branch and never invokes Diplomat::
	// StartNegotiations. Do not invent its outstanding-proposal reset there.
	if civilization != 0 {
		row := nativeDiplomaticParticipantFor(trial.state, s.actor)
		row.Negotiations = &NativeSourceNegotiations{Callback: ref, OutstandingProposals: 0}
		visited, err := nativeSourceClosedNegotiationPeers(s.ctx, *trial.state, s.actor, s.runtime)
		if err != nil {
			return err
		}
		for _, other := range visited {
			// StartNegotiations3064–3079: only visited ineligible peers reach end.
			row.BeginCaches.LastMotivation[*other.NativeIndex] = nil
		}
	}
	// CtpAi_StartNegotiationsEvent -> Director::AddBeginScheduler2996. DO NOT
	// replace this real deferred action with an inline GEV_BeginScheduler.
	trial.state.NativeSourceTurn.Director.Queue = append(trial.state.NativeSourceTurn.Director.Queue, NativeSourceBeginSchedulerAction{Actor: s.actor, Cause: ref})
	if err := trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err := validateNativeSourceDirector(*trial.state, s.runtime); err != nil {
		return err
	}
	if err := validateNativeDiplomaticParticipants(*trial.state); err != nil {
		return err
	}
	if err := s.pollContext(); err != nil {
		return err
	}
	if err := s.check(); err != nil {
		return err
	}
	return publish()
}

// Only a successfully prepared closed trial has no intervening borrower.
// All other executions retain the original guard-before-copy error order and
// the Director's extra comparison after its final borrowed poll.
func (s *nativeSourceResolutionSession) directorTrial(local *nativeSourceResolutionSession, ordinary func() (*nativeSourceResolutionSession, error)) (*nativeSourceResolutionSession, func() error, error) {
	if local != nil {
		return local, func() error { *s.state = *local.state; return nil }, nil
	}
	before, err := s.captureDirectorGuard()
	if err != nil {
		return nil, nil, err
	}
	trial, err := ordinary()
	if err != nil {
		return nil, nil, err
	}
	return trial, func() error { return s.publishDirectorTrial(before, trial.state) }, nil
}

type directorWorldGuard struct {
	world guardedWorld
	root  *State
	actor string
	trace *aiObservationTrace
}

func (s *nativeSourceResolutionSession) captureDirectorGuard() (directorWorldGuard, error) {
	world, err := captureGuardedWorld(*s.state, s.runtime)
	if err != nil {
		return directorWorldGuard{}, err
	}
	if s.state.AIObservationTrace != nil && s.state.AIObservationTrace.nuclearExecution != nil {
		return directorWorldGuard{}, ErrNativeSourceFrameUnavailable
	}
	var private State
	copyAIObservationTrace(&private, *s.state)
	return directorWorldGuard{world: world, root: s.state, actor: s.actor, trace: private.AIObservationTrace}, nil
}
func (g directorWorldGuard) matches(s *nativeSourceResolutionSession) (bool, error) {
	if s.state != g.root || s.actor != g.actor {
		return false, nil
	}
	same, err := g.world.matches(*s.state, s.runtime)
	if err != nil || !same {
		return false, err
	}
	if err := s.state.NativePhysicalOrderError; err != nil {
		return false, err
	}
	return reflect.DeepEqual(g.trace, s.state.AIObservationTrace), nil
}

func (s *nativeSourceResolutionSession) publishDirectorTrial(before directorWorldGuard, trial *State) error {
	same, err := before.matches(s)
	if err != nil {
		return err
	}
	if !same {
		return ErrNativeSourceFrameUnavailable
	}
	ctx := s.ctx
	s.observeTileReadScope()
	if err := ctx.Err(); err != nil {
		return err
	}
	if ctx != context.Background() && ctx != context.TODO() {
		// A borrowed Err can edit the world. Never publish over those edits.
		if err := s.checkRoots(); err != nil {
			return err
		}
		same, err = before.matches(s)
		if err != nil {
			return err
		}
		if !same {
			return ErrNativeSourceFrameUnavailable
		}
	}
	*s.state = *trial
	return nil
}
