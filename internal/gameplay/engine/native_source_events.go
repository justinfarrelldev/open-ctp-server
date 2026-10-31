package engine

import (
	"fmt"
	"math"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const MaxNativeSourceEvents = 1 << 16

type NativeSourceEventKind string

const (
	NativeSourceEventBeginTurn          NativeSourceEventKind = "begin-turn"
	NativeSourceEventEndTurn            NativeSourceEventKind = "end-turn"
	NativeSourceEventComputeMotivations NativeSourceEventKind = "compute-motivations"
	NativeSourceEventBeginScheduler     NativeSourceEventKind = "begin-scheduler"
	NativeSourceEventProcessMatches     NativeSourceEventKind = "process-matches"
)

type NativeSourceCallbackKind string

const (
	NativeSourceCallbackPlayerBegin         NativeSourceCallbackKind = "player-begin"
	NativeSourceCallbackGovernment          NativeSourceCallbackKind = "country-government"
	NativeSourceCallbackPublicWorks         NativeSourceCallbackKind = "country-public-works"
	NativeSourceCallbackScience             NativeSourceCallbackKind = "country-science"
	NativeSourceCallbackResearch            NativeSourceCallbackKind = "country-research"
	NativeSourceCallbackMapAnalysis         NativeSourceCallbackKind = "map-analysis"
	NativeSourceCallbackDiplomatAttributes  NativeSourceCallbackKind = "diplomat-update-attributes"
	NativeSourceCallbackDiplomatPiracy      NativeSourceCallbackKind = "diplomat-piracy"
	NativeSourceCallbackDiplomatRegard      NativeSourceCallbackKind = "diplomat-recompute-regard"
	NativeSourceCallbackNextStrategic       NativeSourceCallbackKind = "next-strategic-state"
	NativeSourceCallbackNextDiplomatic      NativeSourceCallbackKind = "next-diplomatic-state"
	NativeSourceCallbackDiplomatIncursion   NativeSourceCallbackKind = "diplomat-incursion"
	NativeSourceCallbackDiplomatAgreements  NativeSourceCallbackKind = "diplomat-persistent-agreements"
	NativeSourceCallbackDiplomatMotivations NativeSourceCallbackKind = "diplomat-compute-motivations"
	NativeSourceCallbackMatchResources      NativeSourceCallbackKind = "match-resources"
	NativeSourceCallbackPlayerEnd           NativeSourceCallbackKind = "player-end"
	NativeSourceCallbackRemoveDeadPlayers   NativeSourceCallbackKind = "remove-dead-players"
	NativeSourceCallbackChooseNextPlayer    NativeSourceCallbackKind = "choose-next-player"
	NativeSourceCallbackStartNewYear        NativeSourceCallbackKind = "start-new-year"
	NativeSourceCallbackEnqueueBegin        NativeSourceCallbackKind = "enqueue-begin-turn"
	NativeSourceCallbackWorldBegin          NativeSourceCallbackKind = "world-pollution-begin"
)

type NativeSourcePause string

const (
	NativeSourcePauseAwaitCommand NativeSourcePause = "await-command"
	NativeSourcePauseAwaitOutcome NativeSourcePause = "await-outcome"
)

// Queue contains ONLY actual source events/arguments, not ordinary command
// payloads or a resolved-body archive. Current remains until its real handlers
// finish. Consumed counts completed events, NOT a maximum serial: AfterCurrent
// can execute a newer serial before an older queued event.
type NativeSourceEventFrontier struct {
	Version       string              `json:"version"`
	NextSerial    uint64              `json:"next_serial"`
	Consumed      uint64              `json:"consumed"`
	SelectedActor string              `json:"selected_actor"`
	Current       *NativeSourceEvent  `json:"current,omitempty"`
	Queue         []NativeSourceEvent `json:"queue"`
	Pause         NativeSourcePause   `json:"pause"`
}
type NativeSourceEvent struct {
	Kind                    NativeSourceEventKind    `json:"kind"`
	Serial                  uint64                   `json:"serial"`
	Actor                   string                   `json:"actor"`
	Turn                    int                      `json:"turn"`
	PlayerRound             int32                    `json:"player_round"`
	MatchCycle              int32                    `json:"match_cycle"`
	Callback                NativeSourceCallbackKind `json:"callback"`
	CallbackOrdinal         int                      `json:"callback_ordinal"`
	CallbackFrameGeneration uint64                   `json:"callback_frame_generation"`
}

// This is an owned reference, NEVER a constructor/permission seal. The getter
// derives it from a genuine active typed callback, not a three-stage frame.
type NativeSourceCallbackReference struct {
	Version               string                   `json:"version"`
	RulesHash             string                   `json:"rules_hash"`
	ProgramHash           string                   `json:"program_hash"`
	NativeIdentityHash    string                   `json:"native_identity_hash"`
	Actor                 string                   `json:"actor"`
	EventActor            string                   `json:"event_actor"`
	FrameTurn             int                      `json:"frame_turn"`
	PlayerRound           int32                    `json:"player_round"`
	FrameGeneration       uint64                   `json:"frame_generation"`
	FrameStage            NativeSourceStage        `json:"frame_stage"`
	EventSerial           uint64                   `json:"event_serial"`
	EventKind             NativeSourceEventKind    `json:"event_kind"`
	Callback              NativeSourceCallbackKind `json:"callback"`
	CallbackOrdinal       int                      `json:"callback_ordinal"`
	MatchCycle            int32                    `json:"match_cycle"`
	ParticipantInvocation uint64                   `json:"participant_invocation"`
}

func (p *NativeSourceEventFrontier) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceEventFrontier
	var next plain
	if len(raw) > 32<<20 {
		return fmt.Errorf("native source events exceed bound")
	}
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeSourceEventFrontier(next)
	return nil
}
func (p *NativeSourceEvent) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceEvent
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeSourceEvent(next)
	return nil
}
func (p *NativeSourceCallbackReference) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceCallbackReference
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeSourceCallbackReference(next)
	return nil
}
func cloneNativeSourceEvents(p *NativeSourceEventFrontier) *NativeSourceEventFrontier {
	if p == nil {
		return nil
	}
	next := *p
	next.Queue = append([]NativeSourceEvent{}, p.Queue...)
	if p.Current != nil {
		current := *p.Current
		next.Current = &current
	}
	return &next
}
func nativeSourceCallbackOrdinal(event NativeSourceEventKind, callback NativeSourceCallbackKind) (int, bool) {
	var kinds []NativeSourceCallbackKind
	switch event {
	case NativeSourceEventBeginTurn:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackPlayerBegin, NativeSourceCallbackGovernment, NativeSourceCallbackPublicWorks, NativeSourceCallbackScience, NativeSourceCallbackResearch, NativeSourceCallbackMapAnalysis, NativeSourceCallbackDiplomatAttributes, NativeSourceCallbackDiplomatPiracy, NativeSourceCallbackDiplomatRegard, NativeSourceCallbackNextStrategic, NativeSourceCallbackNextDiplomatic, NativeSourceCallbackDiplomatIncursion, NativeSourceCallbackDiplomatAgreements}
	case NativeSourceEventEndTurn:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackPlayerEnd, NativeSourceCallbackRemoveDeadPlayers, NativeSourceCallbackChooseNextPlayer, NativeSourceCallbackStartNewYear, NativeSourceCallbackEnqueueBegin, NativeSourceCallbackWorldBegin}
	case NativeSourceEventProcessMatches:
		kinds = []NativeSourceCallbackKind{"process-squad-changes", NativeSourceCallbackMatchResources}
	case NativeSourceEventComputeMotivations:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackDiplomatMotivations}
	case NativeSourceEventBeginScheduler:
		kinds = []NativeSourceCallbackKind{"begin-scheduler"}
	default:
		return 0, false
	}
	for n, kind := range kinds {
		if kind == callback {
			return n, true
		}
	}
	return 0, false
}
func validateNativeSourceEvents(state State, runtime *rules.RuntimeRules) error {
	if state.NativeSourceTurn == nil || state.NativeSourceTurn.Events == nil {
		return nil
	}
	p := state.NativeSourceTurn.Events
	if runtime == nil || runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || p.Version != rules.NativeSourceEventsVersion || p.Queue == nil || p.NextSerial < 2 || len(p.Queue) > MaxNativeSourceEvents {
		return fmt.Errorf("invalid native source event frontier")
	}
	switch p.Pause {
	case "", NativeSourcePauseAwaitCommand, NativeSourcePauseAwaitOutcome:
	default:
		return fmt.Errorf("unknown native source pause")
	}
	if _, known := playerByIDValue(state, p.SelectedActor); !known {
		return ErrNativeSourceFrameUnavailable
	}
	outstanding := uint64(len(p.Queue))
	if p.Current != nil {
		outstanding++
	} else if p.Pause != "" {
		return fmt.Errorf("source pause without current event")
	}
	if p.Consumed > math.MaxUint64-outstanding || p.NextSerial-1 != p.Consumed+outstanding {
		return fmt.Errorf("source event frontier lost/duplicated events")
	}
	seen := map[uint64]bool{}
	check := func(event NativeSourceEvent, current bool) error {
		if event.Serial == 0 || event.Serial >= p.NextSerial || seen[event.Serial] || event.Turn < 1 || event.Turn > state.Phase.Turn || event.PlayerRound < 0 || event.MatchCycle < 0 || event.MatchCycle >= 8 {
			return fmt.Errorf("invalid native source event identity/clock")
		}
		seen[event.Serial] = true
		if _, known := playerByIDValue(state, event.Actor); !known {
			return ErrNativeSourceFrameUnavailable
		}
		switch event.Kind {
		case NativeSourceEventBeginTurn, NativeSourceEventEndTurn, NativeSourceEventComputeMotivations, NativeSourceEventBeginScheduler, NativeSourceEventProcessMatches:
		default:
			return fmt.Errorf("unknown source event kind")
		}
		if event.Kind != NativeSourceEventProcessMatches && event.MatchCycle != 0 {
			return fmt.Errorf("source cycle on unrelated event")
		}
		if !current || event.Callback == "" {
			if event.Callback != "" || event.CallbackOrdinal != 0 || event.CallbackFrameGeneration != 0 {
				return fmt.Errorf("queued source event borrowed callback authority")
			}
			return nil
		}
		ordinal, known := nativeSourceCallbackOrdinal(event.Kind, event.Callback)
		if !known || ordinal != event.CallbackOrdinal || event.CallbackFrameGeneration == 0 || event.CallbackFrameGeneration > state.NativeSourceTurn.Generation {
			return fmt.Errorf("source callback does not match actual event")
		}
		return nil
	}
	if p.Current != nil {
		if err := check(*p.Current, true); err != nil {
			return err
		}
	}
	for _, event := range p.Queue {
		if err := check(event, false); err != nil {
			return err
		}
	}
	return nil
}

// Genuine first source enqueue. It does not run Player.BeginTurn, manufacture
// an active callback, drain city events, or admit scheduler/DIP work.
func InitializeNativeSourceEvents(state *State) error {
	if state == nil || state.NativeSourcePreflight || state.NativeSourceTurn == nil || state.NativeSourceTurn.Events != nil || state.Revision != 0 || state.EventSequence != 0 || state.Phase.Turn != 1 || state.AIObservationTrace != nil {
		return ErrNativeSourceFrameUnavailable
	}
	runtime, err := runtimeRulesForState(*state)
	if err != nil {
		return err
	}
	if runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || state.NativeSourceTurn.Generation != 1 || state.NativeSourceTurn.Stage != NativeSourceStagePlayerBegin {
		return ErrNativeSourceFrameUnavailable
	}
	for _, player := range state.Players {
		cursor, err := nativeParticipantCursorFor(*state, player.ID, runtime)
		if err != nil || cursor == nil || cursor.SourceRound == nil || *cursor.SourceRound != 0 {
			return ErrNativeSourceFrameUnavailable
		}
		if err := physicalBirthAtCurrent(*state, player.ID); err != nil {
			return err
		}
	}
	actor := state.NativeSourceTurn.Actor
	frontier := &NativeSourceEventFrontier{Version: rules.NativeSourceEventsVersion, NextSerial: 2, SelectedActor: actor, Queue: []NativeSourceEvent{{Kind: NativeSourceEventBeginTurn, Serial: 1, Actor: actor, Turn: 1, PlayerRound: 1}}}
	next := *state
	header := *state.NativeSourceTurn
	header.Events = frontier
	next.NativeSourceTurn = &header
	if err := validateNativeSourceEvents(next, runtime); err != nil {
		return err
	}
	state.NativeSourceTurn = &header
	return nil
}

func CurrentNativeSourceCallbackReference(state State, actor string, required NativeSourceCallbackKind) (NativeSourceCallbackReference, error) {
	var zero NativeSourceCallbackReference
	if state.NativeSourcePreflight || state.NativeSourceTurn == nil || state.NativeSourceTurn.Events == nil {
		return zero, ErrNativeSourceFrameUnavailable
	}
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		return zero, err
	}
	if err := validateNativeSourceTurn(state, runtime); err != nil {
		return zero, err
	}
	p := state.NativeSourceTurn.Events
	current := p.Current
	if runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || current == nil || required == "" || current.Callback != required || p.SelectedActor != actor || p.Pause == NativeSourcePauseAwaitOutcome || state.NativeSourceTurn.Stage != NativeSourceStageCallback || state.NativeSourceTurn.Actor != actor || state.NativeSourceTurn.Generation != current.CallbackFrameGeneration {
		return zero, ErrNativeSourceFrameUnavailable
	}
	cursor, err := nativeParticipantCursorFor(state, actor, runtime)
	if err != nil || cursor == nil || cursor.SourceRound == nil {
		return zero, ErrNativeSourceFrameUnavailable
	}
	program, err := runtime.NativeController.Program()
	if err != nil {
		return zero, err
	}
	return NativeSourceCallbackReference{Version: rules.NativeSourceEventsVersion, RulesHash: state.Rules.ContentHash, ProgramHash: program.ContentHash(), NativeIdentityHash: cursor.NativeIdentityHash, Actor: actor, EventActor: current.Actor, FrameTurn: state.Phase.Turn, PlayerRound: *cursor.SourceRound, FrameGeneration: current.CallbackFrameGeneration, FrameStage: NativeSourceStageCallback, EventSerial: current.Serial, EventKind: current.Kind, Callback: current.Callback, CallbackOrdinal: current.CallbackOrdinal, MatchCycle: current.MatchCycle, ParticipantInvocation: cursor.Invocation}, nil
}
func ValidateNativeSourceCallbackReference(state State, ref NativeSourceCallbackReference, required NativeSourceCallbackKind, actor string) error {
	actual, err := CurrentNativeSourceCallbackReference(state, actor, required)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(ref, actual) {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}

// No public constructor/setter. This clock is an actual active callback's
// selected player round, not Phase.Turn or a supplied timestamp/hash.
type NativeSourceClock struct{ reference NativeSourceCallbackReference }

func (c NativeSourceClock) LogicalTurn() int                   { return c.reference.FrameTurn }
func (c NativeSourceClock) PlayerRound() int32                 { return c.reference.PlayerRound }
func (c NativeSourceClock) Actor() string                      { return c.reference.Actor }
func (c NativeSourceClock) Callback() NativeSourceCallbackKind { return c.reference.Callback }
func CurrentNativeSourceClock(state State) (NativeSourceClock, error) {
	if state.NativeSourceTurn == nil || state.NativeSourceTurn.Events == nil || state.NativeSourceTurn.Events.Current == nil {
		return NativeSourceClock{}, ErrNativeSourceFrameUnavailable
	}
	p := state.NativeSourceTurn.Events
	ref, err := CurrentNativeSourceCallbackReference(state, p.SelectedActor, p.Current.Callback)
	if err != nil {
		return NativeSourceClock{}, err
	}
	return NativeSourceClock{reference: ref}, nil
}
func ValidateNativeSourceClock(state State, clock NativeSourceClock, required NativeSourceCallbackKind, actor string) error {
	return ValidateNativeSourceCallbackReference(state, clock.reference, required, actor)
}
