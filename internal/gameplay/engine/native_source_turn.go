package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type NativeSourceStage string

const (
	NativeSourceStagePhysicalResolution NativeSourceStage = "physical-resolution"
	NativeSourceStagePhysicalOutcomes   NativeSourceStage = "physical-outcomes"
	NativeSourceStagePlayerBegin        NativeSourceStage = "player-begin"
	NativeSourceStageCallback           NativeSourceStage = "source-callback"
	NativeSourceStageDispatch           NativeSourceStage = "source-dispatch"
)

var ErrNativeSourceFrameUnavailable = errors.New("native source execution frame unavailable")
var ErrNativeSourceTurnCallbacksUnavailable = errors.New("native source end/year-begin callbacks are unavailable")

// Canonical ordinary engine chronology, shared by human and AI. It is not a
// private policy cursor, inferred intent year, or a caller permission flag.
type NativeSourceTurnState struct {
	HostContext          *ownedNativeSourceHostContext  `json:"host_context,omitempty"`
	FortifyTriggersEmpty *bool                          `json:"fortify_triggers_empty,omitempty"`
	YearlyTriggersEmpty  *bool                          `json:"yearly_triggers_empty,omitempty"`
	YearWarning          *NativeSourceCallbackReference `json:"year_warning,omitempty"`
	StopPlayer           *int32                         `json:"stop_player,omitempty"`
	Director             *NativeSourceDirectorState     `json:"director,omitempty"`
	Wormhole             *NativeSourceWormholeState     `json:"wormhole,omitempty"`
	Scheduler            *NativeSourceSchedulerState    `json:"scheduler,omitempty"`
	EmpireBounds         *NativeSourceEmpireBoundsState `json:"empire_bounds,omitempty"`
	Events               *NativeSourceEventFrontier     `json:"events,omitempty"`
	Version              string                         `json:"version"`
	RulesHash            string                         `json:"rules_hash"`
	Turn                 int                            `json:"turn"`
	Generation           uint64                         `json:"generation"`
	Stage                NativeSourceStage              `json:"stage"`
	Actor                string                         `json:"actor"`
	EnteredRevision      int64                          `json:"entered_revision"`
	EnteredSequence      int64                          `json:"entered_sequence"`
}

func (p *NativeSourceTurnState) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceTurnState
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeSourceTurnState(next)
	return nil
}
func cloneNativeSourceTurn(p *NativeSourceTurnState) *NativeSourceTurnState {
	if p == nil {
		return nil
	}
	copy := cloneSourceTurnWithoutScheduler(p)
	copy.Scheduler = cloneNativeSourceScheduler(p.Scheduler)
	return copy
}

func cloneSourceTurnWithoutScheduler(p *NativeSourceTurnState) *NativeSourceTurnState {
	copy := *p
	copy.Scheduler = nil
	copy.HostContext = copyMapValue(p.HostContext)
	copy.StopPlayer = copyMapValue(p.StopPlayer)
	copy.YearlyTriggersEmpty = copyMapValue(p.YearlyTriggersEmpty)
	copy.YearWarning = copyMapValue(p.YearWarning)
	copy.FortifyTriggersEmpty = copyMapValue(p.FortifyTriggersEmpty)
	if p.Wormhole != nil {
		world := *p.Wormhole
		copy.Wormhole = &world
	}
	copy.Director = cloneNativeSourceDirector(p.Director)
	copy.Events = cloneNativeSourceEvents(p.Events)
	copy.EmpireBounds = cloneNativeSourceEmpireBounds(p.EmpireBounds)
	return &copy
}

// No exported fields or public mint/advance operation. Getters only capture an
// already existing actual canonical frame. State never enters controller input.
type NativeSourceExecutionFrame struct {
	header   NativeSourceTurnState
	revision int64
	sequence int64
}

func (f NativeSourceExecutionFrame) Turn() int                { return f.header.Turn }
func (f NativeSourceExecutionFrame) Stage() NativeSourceStage { return f.header.Stage }
func (f NativeSourceExecutionFrame) Actor() string            { return f.header.Actor }
func (f NativeSourceExecutionFrame) Generation() uint64       { return f.header.Generation }

func nativeSourceTurnSelected(runtime *rules.RuntimeRules) bool {
	return runtime != nil && runtime.NativeTurnLifecycleVersion == rules.NativeTurnLifecycleVersion
}
func validateNativeSourceTurn(state State, runtime *rules.RuntimeRules) error {
	read := participantValidationRead{state: &state, runtime: runtime}
	return read.validateNativeSourceTurn()
}

func (read *participantValidationRead) validateNativeSourceTurn() error {
	return read.validateNativeSourceTurnForClosedDispatch(false)
}

func (read *participantValidationRead) validateNativeSourceTurnForClosedDispatch(closed bool) error {
	state, runtime := *read.state, read.runtime
	p := state.NativeSourceTurn
	// UNKNOWN is valid during the genuine pre-unit constructor. Execution/getters
	// still reject it; old saves cannot initialize a source frame from snapshots.
	if p == nil {
		return nil
	}
	if runtime == nil {
		var err error
		runtime, err = readOnlyRuntimeForState(state)
		if err != nil {
			return err
		}
		read.runtime = runtime
	}
	if err := read.validateNativeSourceTurnBeforeScheduler(); err != nil {
		return err
	}
	captureGoalRows, err := read.validateSchedulerSlots(closed, nil)
	if err != nil {
		return err
	}
	if err := read.validateNativeSourceTurnAfterScheduler(); err != nil {
		return err
	}
	if captureGoalRows {
		read.slotCertificates.goalRows = captureSchedulerGoalRowProof(read)
	}
	return nil
}

// Keep the original diagnostic order in full and private incremental checks.
func validateNativeSourceTurnBeforeScheduler(state State, runtime *rules.RuntimeRules) error {
	read := participantValidationRead{state: &state, runtime: runtime}
	return read.validateNativeSourceTurnBeforeScheduler()
}

func (read *participantValidationRead) validateNativeSourceTurnBeforeScheduler() error {
	state, runtime := *read.state, read.runtime
	p := state.NativeSourceTurn
	if !nativeSourceTurnSelected(runtime) || p.Version != rules.NativeTurnLifecycleVersion || p.RulesHash != state.Rules.ContentHash || p.Turn != state.Phase.Turn || p.Turn < 1 || p.Generation == 0 || p.EnteredRevision < 0 || p.EnteredRevision > state.Revision || p.EnteredSequence < 0 || p.EnteredSequence > state.EventSequence {
		return fmt.Errorf("invalid native actual source frame header/frontier")
	}
	if err := validateNativeSourceHostContext(state, runtime); err != nil {
		return err
	}
	if p.StopPlayer != nil && (*p.StopPlayer < 0 || *p.StopPlayer >= rules.OriginalMaxPlayers) {
		return fmt.Errorf("invalid source stop-player index")
	}
	switch p.Stage {
	case NativeSourceStagePlayerBegin, NativeSourceStagePhysicalResolution, NativeSourceStagePhysicalOutcomes:
	case NativeSourceStageDispatch:
		if runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || p.Events == nil || p.Events.Current != nil || p.Events.Pause != "" || p.Actor != p.Events.SelectedActor {
			return ErrNativeSourceFrameUnavailable
		}
	case NativeSourceStageCallback:
		if runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || p.Events == nil || p.Events.Current == nil {
			return ErrNativeSourceFrameUnavailable
		}
	default:
		return fmt.Errorf("unsupported native source stage")
	}
	if p.Generation == 1 {
		first, index := "", rules.OriginalMaxPlayers
		for _, player := range state.Players {
			if player.NativeIndex == nil || *player.NativeIndex == 0 || *player.NativeIndex >= index {
				continue
			}
			birth, err := nativeDiplomaticGenesisFor(state, player.ID, runtime)
			if err != nil {
				return err
			}
			// Late source0 is not retroactive membership of the actual initial
			// cohort, even if its numeric slot precedes every original empire.
			if birth != nil && birth.BirthTurn == 1 && birth.BirthRevision == 0 && birth.BirthSequence == 0 {
				first, index = player.ID, *player.NativeIndex
			}
		}
		if p.Stage != NativeSourceStagePlayerBegin || p.Actor != first || p.Turn != 1 || p.EnteredRevision != 0 || p.EnteredSequence != 0 {
			return fmt.Errorf("native first source frame is not actual first player begin")
		}
	}
	birth, err := nativeDiplomaticGenesisFor(state, p.Actor, runtime)
	if err != nil || birth == nil || birth.BirthTurn > p.Turn || birth.BirthRevision > p.EnteredRevision || birth.BirthSequence > p.EnteredSequence {
		return fmt.Errorf("native source frame lacks actual participant birth")
	}
	if err := read.validateNativeSourceDirector(); err != nil {
		return err
	}
	return nil
}

func validateNativeSourceTurnAfterScheduler(state State, runtime *rules.RuntimeRules) error {
	read := participantValidationRead{state: &state, runtime: runtime}
	return read.validateNativeSourceTurnAfterScheduler()
}

func (read *participantValidationRead) validateNativeSourceTurnAfterScheduler() error {
	state, runtime := *read.state, read.runtime
	if err := validateNativeSourceEmpireBounds(state, runtime); err != nil {
		return err
	}
	if err := validateNativeSourceWormhole(state, runtime); err != nil {
		return err
	}
	if err := read.validateNativeSourceEvents(); err != nil {
		return err
	}
	return read.validateNativeSourceYearWarning()
}
func InitializeNativeSourceTurn(state *State) error {
	return InitializeNativeSourceTurnWithOptions(context.Background(), state, NativeSourceTurnOptions{})
}

// InitializeNativeSourceTurnWithOptions is a trusted fresh-start constructor.
// Standalone means no retail network/host/client, hotseat or email branch and
// the ordinary StartNegotiations default foreigner argument -1.
func InitializeNativeSourceTurnWithOptions(ctx context.Context, state *State, options NativeSourceTurnOptions) error {
	if ctx == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if options.HostPolicy != "" && options.HostPolicy != NativeSourceHostStandaloneHeadless {
		return ErrNativeSourceFrameUnavailable
	}

	if state == nil || state.NativeSourceTurn != nil || state.Revision != 0 || state.EventSequence != 0 || state.Phase.Turn != 1 || len(state.Units) != 0 || len(state.Cities) != 0 || len(state.Armies) != 0 || state.AIObservationTrace != nil {
		return fmt.Errorf("native source turn requires actual fresh pre-unit construction")
	}
	runtime, err := runtimeRulesForState(*state)
	if err != nil {
		return err
	}
	if !nativeSourceTurnSelected(runtime) || state.NativePhysicalOrder == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if err := validateNativePhysicalOrder(*state); err != nil {
		return err
	}
	if err := validateNativeDiplomaticGenesis(*state); err != nil {
		return err
	}
	actor := ""
	index := rules.OriginalMaxPlayers
	for _, player := range state.Players {
		if player.NativeIndex == nil {
			return ErrNativeSourceFrameUnavailable
		}
		if err := physicalBirthAtCurrent(*state, player.ID); err != nil {
			return err
		}
		// SelectedItem::SelectedItem137 starts normal slot1, not barbarians0.
		// If a headless admitted roster has gaps, choose its first normal slot
		// safely instead of dereferencing a nonexistent source slot1.
		if *player.NativeIndex > 0 && *player.NativeIndex < index {
			index, actor = *player.NativeIndex, player.ID
		}
	}
	if actor == "" {
		return ErrNativeSourceFrameUnavailable
	}
	candidate := *state
	candidate.NativeSourceTurn = &NativeSourceTurnState{Version: rules.NativeTurnLifecycleVersion, RulesHash: state.Rules.ContentHash, Turn: state.Phase.Turn, Generation: 1, Stage: NativeSourceStagePlayerBegin, Actor: actor, EnteredRevision: state.Revision, EnteredSequence: state.EventSequence}
	if options.HostPolicy != "" {
		if state.AIControl == nil || runtime.NativeController == nil {
			return ErrNativeSourceFrameUnavailable
		}
		candidate.NativeSourceTurn.HostContext = &ownedNativeSourceHostContext{Version: nativeSourceHostContextVersion, Policy: options.HostPolicy, GameID: state.AIControl.GameID, RulesHash: state.Rules.ContentHash, CatalogHash: runtime.NativeController.CatalogHash, BirthGeneration: 1, BirthTurn: 1}
	}
	if runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion {
		// SelectedItem137 starts at normal1 and links ascending source slots,
		// then the vandals0 slot. Opaque/lexical account IDs are not this ring.
		ordered := append([]Player(nil), state.Players...)
		sort.Slice(ordered, func(i, j int) bool {
			a, b := *ordered[i].NativeIndex, *ordered[j].NativeIndex
			if a == 0 {
				return false
			}
			if b == 0 {
				return true
			}
			return a < b
		})
		candidate.Phase.ActivePlayerOrder = make([]string, 0, len(ordered))
		for _, p := range ordered {
			candidate.Phase.ActivePlayerOrder = append(candidate.Phase.ActivePlayerOrder, p.ID)
		}
		candidate.Phase.ActivePlayerIndex = 0
		// NewTurnCount.cpp87 initializes sm_the_stop_player to1. Later
		// SetStopPlayer/actor-year transitions require their real writers;
		// old missing history is never inferred from a server phase mode.
		stop := int32(1)
		candidate.NativeSourceTurn.StopPlayer = &stop
		// Fresh SlicEngine legacy trigger lists are constructed empty. Source
		// has no callers of SlicEngine::AddTrigger; symbol/GEV hooks are distinct.
		// This is a constructor fact, never an inference on old loaded state.
		emptyYearly := true
		candidate.NativeSourceTurn.YearlyTriggersEmpty = &emptyYearly
		emptyFortify := true
		candidate.NativeSourceTurn.FortifyTriggersEmpty = &emptyFortify
		candidate.NativeSourceTurn.Director = &NativeSourceDirectorState{Version: nativeSourceDirectorVersion, Queue: []NativeSourceBeginSchedulerAction{}, GameActions: &NativeSourceGameActions{}}
		candidate.NativeSourceTurn.EmpireBounds = newNativeSourceEmpireBounds()
		// gameinit.cpp1868 fresh-host constructor, NOT current nil inference.
		candidate.NativeSourceTurn.Wormhole = &NativeSourceWormholeState{Version: nativeSourceWormholeVersion, Presence: "absent"}
	}
	if runtime.NativeSourceSchedulerVersion == rules.NativeSourceSchedulerVersion {
		program, err := runtime.NativeController.Program()
		if err != nil {
			return err
		}
		candidate.NativeSourceTurn.Scheduler, err = newBoundedNativeSourceScheduler(program.RecordIDs("Goal"))
		if err != nil {
			return err
		}
		// This constructor has not imported source army-agent registration.
		// Existing physical units/armies cannot certify empty scheduler lists.
		// Preserve UNKNOWN for their slots until the genuine producer joins.
		for _, player := range candidate.Players {
			if player.NativeIndex == nil {
				continue
			}
			positive := false
			for _, unit := range candidate.Units {
				if unit.OwnerID == player.ID {
					positive = true
					break
				}
			}
			if !positive {
				for _, army := range candidate.Armies {
					if army.OwnerID == player.ID {
						positive = true
						break
					}
				}
			}
			if positive {
				candidate.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex].Work = nil
				candidate.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex].InitialSquadBirths = nil
			}
		}
	}
	if err := initializeNativeMapIntelligence(&candidate, runtime); err != nil {
		return err
	}
	if err := validateNativeSourceTurn(candidate, runtime); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	state.NativeMapIntelligence = candidate.NativeMapIntelligence
	state.NativeSourceTurn = candidate.NativeSourceTurn
	state.Phase = candidate.Phase
	return nil
}
func CurrentNativeSourceExecutionFrame(state State) (NativeSourceExecutionFrame, error) {
	if state.NativeSourcePreflight {
		return NativeSourceExecutionFrame{}, ErrNativeSourceFrameUnavailable
	}
	runtime, err := readOnlyRuntimeForState(state)
	if err != nil {
		return NativeSourceExecutionFrame{}, err
	}
	if !nativeSourceTurnSelected(runtime) || state.NativeSourceTurn == nil {
		return NativeSourceExecutionFrame{}, ErrNativeSourceFrameUnavailable
	}
	if err := validateNativeSourceTurn(state, runtime); err != nil {
		return NativeSourceExecutionFrame{}, err
	}
	p := state.NativeSourceTurn
	// Physical scopes are usable only IN the actual locked body/outcome trial,
	// not from the later persisted receipt snapshot of a completed command.
	if (p.Stage == NativeSourceStagePhysicalResolution || p.Stage == NativeSourceStagePhysicalOutcomes) && (p.EnteredRevision != state.Revision || p.EnteredSequence != state.EventSequence) {
		return NativeSourceExecutionFrame{}, ErrNativeSourceFrameUnavailable
	}
	return NativeSourceExecutionFrame{header: *p, revision: state.Revision, sequence: state.EventSequence}, nil
}
func ValidateNativeSourceExecutionFrame(state State, frame NativeSourceExecutionFrame, requiredStage NativeSourceStage, actor string) error {
	if state.NativeSourcePreflight {
		return ErrNativeSourceFrameUnavailable
	}
	actual, err := CurrentNativeSourceExecutionFrame(state)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(frame, actual) || actual.Stage() != requiredStage || actor == "" || actual.Actor() != actor {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}

// Engine-only actual callback entry. No caller phase/year is read, and exhausted
// generations reject before the corresponding body/resources/IDs/RNG execute.
func enterNativeSourceFrame(state *State, stage NativeSourceStage, actor string, prepared ...*rules.RuntimeRules) error {
	return enterNativeSourceFrameContext(context.Background(), state, stage, actor, prepared...)
}
func enterNativeSourceFrameContext(ctx context.Context, state *State, stage NativeSourceStage, actor string, prepared ...*rules.RuntimeRules) error {
	if ctx == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	var runtime *rules.RuntimeRules
	if len(prepared) > 1 {
		return fmt.Errorf("native source frame has multiple runtime contexts")
	}
	if len(prepared) == 1 {
		runtime = prepared[0]
		if runtime == nil || runtime.ContentHash != state.Rules.ContentHash {
			return ErrNativeSourceFrameUnavailable
		}
	} else {
		var err error
		runtime, err = readOnlyRuntimeForState(*state)
		if err != nil {
			return err
		}
	}
	if !nativeSourceTurnSelected(runtime) {
		return nil
	}
	if state.NativeSourceTurn == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if err := validateNativeSourceTurn(*state, runtime); err != nil {
		return err
	}
	return enterValidatedNativeSourceFrame(ctx, state, stage, actor, runtime)
}

// No borrowed calls or writes since validateNativeSourceTurn on this input.
// The new frame still needs its normal candidate admission.
func enterValidatedNativeSourceFrame(ctx context.Context, state *State, stage NativeSourceStage, actor string, runtime *rules.RuntimeRules) error {
	return enterFrameValidatingCandidate(ctx, state, stage, actor, runtime, validateNativeSourceTurn)
}
func enterFrameValidatingCandidate(ctx context.Context, state *State, stage NativeSourceStage, actor string, runtime *rules.RuntimeRules, check func(State, *rules.RuntimeRules) error) error {
	if state.NativeSourceTurn.Generation == math.MaxUint64 {
		return fmt.Errorf("native source frame generation exhausted")
	}
	next := *state.NativeSourceTurn
	next.Generation++
	next.Stage, next.Actor = stage, actor
	next.EnteredRevision, next.EnteredSequence = state.Revision, state.EventSequence
	candidate := *state
	candidate.NativeSourceTurn = &next
	// No writer or borrowed checkpoint after the full ingress check. Reuse
	// only its scheduler result, and only for a one-counter header delta.
	var err error
	if generationOnlyCallbackAdvance(*state, &next) {
		err = validateSchedulerWriterCandidate(candidate, runtime, 0, generationDependentSlots(state.NativeSourceTurn))
	} else {
		err = check(candidate, runtime)
	}
	if err != nil {
		return err
	}
	state.NativeSourceTurn = &next
	if stage == NativeSourceStagePlayerBegin && runtime.NativeMapSharingVersion != "" {
		frame, err := CurrentNativeSourceExecutionFrame(*state)
		if err != nil {
			return err
		}
		if err := BeginNativeMapUnitVision(ctx, state, frame); err != nil {
			return err
		}
	}
	return nil
}

func generationOnlyCallbackAdvance(state State, next *NativeSourceTurnState) bool {
	old := state.NativeSourceTurn
	if old == nil || next == nil || old.Stage != NativeSourceStageCallback || old.Generation <= 1 || old.Generation == math.MaxUint64 || old.Events == nil || old.Events.Current == nil {
		return false
	}
	// At PlayerBegin a new invocation can rely on the current callback's
	// exact generation until Player.Begin writes LastBegin. Later BeginTurn
	// callbacks and EndTurn cannot supply that transient cursor witness.
	switch old.Events.Current.Kind {
	case NativeSourceEventBeginTurn:
		if old.Events.Current.Callback == NativeSourceCallbackPlayerBegin {
			return false
		}
	case NativeSourceEventEndTurn, NativeSourceEventBeginScheduler, NativeSourceEventProcessMatches,
		NativeSourceEventNextStrategicState, NativeSourceEventComputeMotivations:
	default:
		return false
	}
	// Compare the complete header, not a revision token. In particular the
	// actor, entered revision/sequence, and exact event/queue are unchanged.
	want := *old
	want.Generation++
	return want == *next && schedulerFIFOWithoutProposals(state)
}

// The ordinary resolver's scheduling target is NOT the current source body
// year. Source callbacks execute against old actual Phase.Turn until real end
// and next Begin callbacks have run, not by rewriting emitted event timestamps.
func withNativeSourceResolvedPolicy(state State, policy turns.State, resolved bool, prepared ...*rules.RuntimeRules) (State, error) {
	var runtime *rules.RuntimeRules
	if len(prepared) > 1 {
		return State{}, fmt.Errorf("native source resolver has multiple runtime contexts")
	}
	if len(prepared) == 1 {
		runtime = prepared[0]
		if runtime == nil || runtime.ContentHash != state.Rules.ContentHash {
			return State{}, ErrNativeSourceFrameUnavailable
		}
	} else {
		var err error
		runtime, err = readOnlyRuntimeForState(state)
		if err != nil {
			return State{}, err
		}
	}
	if !nativeSourceTurnSelected(runtime) {
		return state.WithTurnPolicyState(policy), nil
	}
	if state.NativeSourceTurn == nil {
		return State{}, ErrNativeSourceFrameUnavailable
	}
	if err := validateNativeSourceTurn(state, runtime); err != nil {
		return State{}, err
	}
	if policy.Turn < state.Phase.Turn || policy.Turn > state.Phase.Turn+1 || !resolved && policy.Turn != state.Phase.Turn {
		return State{}, fmt.Errorf("invalid native resolver/source-year transition")
	}
	policy.Turn = state.Phase.Turn
	return state.WithTurnPolicyState(policy), nil
}
func validateNativeSourceTurnJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		return fmt.Errorf("native source state requires object")
	}
	seen := false
	for d.More() {
		token, err := d.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		name := token.(string)
		if !strings.EqualFold(name, "native_source_turn") {
			continue
		}
		if seen || name != "native_source_turn" || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("ambiguous/null native source turn")
		}
		seen = true
	}
	return nil
}
