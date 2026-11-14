package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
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
)

var ErrNativeSourceFrameUnavailable = errors.New("native source execution frame unavailable")
var ErrNativeSourceTurnCallbacksUnavailable = errors.New("native source end/year-begin callbacks are unavailable")

// Canonical ordinary engine chronology, shared by human and AI. It is not a
// private policy cursor, inferred intent year, or a caller permission flag.
type NativeSourceTurnState struct {
	Events          *NativeSourceEventFrontier `json:"events,omitempty"`
	Version         string                     `json:"version"`
	RulesHash       string                     `json:"rules_hash"`
	Turn            int                        `json:"turn"`
	Generation      uint64                     `json:"generation"`
	Stage           NativeSourceStage          `json:"stage"`
	Actor           string                     `json:"actor"`
	EnteredRevision int64                      `json:"entered_revision"`
	EnteredSequence int64                      `json:"entered_sequence"`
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
	copy := *p
	copy.Events = cloneNativeSourceEvents(p.Events)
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
	p := state.NativeSourceTurn
	// UNKNOWN is valid during the genuine pre-unit constructor. Execution/getters
	// still reject it; old saves cannot initialize a source frame from snapshots.
	if p == nil {
		return nil
	}
	if runtime == nil {
		var err error
		runtime, err = runtimeRulesForState(state)
		if err != nil {
			return err
		}
	}
	if !nativeSourceTurnSelected(runtime) || p.Version != rules.NativeTurnLifecycleVersion || p.RulesHash != state.Rules.ContentHash || p.Turn != state.Phase.Turn || p.Turn < 1 || p.Generation == 0 || p.EnteredRevision < 0 || p.EnteredRevision > state.Revision || p.EnteredSequence < 0 || p.EnteredSequence > state.EventSequence {
		return fmt.Errorf("invalid native actual source frame header/frontier")
	}
	switch p.Stage {
	case NativeSourceStagePlayerBegin, NativeSourceStagePhysicalResolution, NativeSourceStagePhysicalOutcomes:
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
			if player.NativeIndex == nil || *player.NativeIndex >= index {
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
	return validateNativeSourceEvents(state, runtime)
}
func InitializeNativeSourceTurn(state *State) error {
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
		if *player.NativeIndex < index {
			index, actor = *player.NativeIndex, player.ID
		}
	}
	if actor == "" {
		return ErrNativeSourceFrameUnavailable
	}
	candidate := *state
	candidate.NativeSourceTurn = &NativeSourceTurnState{Version: rules.NativeTurnLifecycleVersion, RulesHash: state.Rules.ContentHash, Turn: state.Phase.Turn, Generation: 1, Stage: NativeSourceStagePlayerBegin, Actor: actor, EnteredRevision: state.Revision, EnteredSequence: state.EventSequence}
	if err := initializeNativeMapIntelligence(&candidate, runtime); err != nil {
		return err
	}
	if err := validateNativeSourceTurn(candidate, runtime); err != nil {
		return err
	}
	state.NativeMapIntelligence = candidate.NativeMapIntelligence
	state.NativeSourceTurn = candidate.NativeSourceTurn
	return nil
}
func CurrentNativeSourceExecutionFrame(state State) (NativeSourceExecutionFrame, error) {
	if state.NativeSourcePreflight {
		return NativeSourceExecutionFrame{}, ErrNativeSourceFrameUnavailable
	}
	runtime, err := runtimeRulesForState(state)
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
		runtime, err = runtimeRulesForState(*state)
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
	if state.NativeSourceTurn.Generation == math.MaxUint64 {
		return fmt.Errorf("native source frame generation exhausted")
	}
	next := *state.NativeSourceTurn
	next.Generation++
	next.Stage, next.Actor = stage, actor
	next.EnteredRevision, next.EnteredSequence = state.Revision, state.EventSequence
	candidate := *state
	candidate.NativeSourceTurn = &next
	if err := validateNativeSourceTurn(candidate, runtime); err != nil {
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
		runtime, err = runtimeRulesForState(state)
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
