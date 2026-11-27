package engine

import (
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"math"
)

// NativeReadinessState is the retained raw HP/interpolation portion of the
// actual MilitaryReadiness object, never desired-level or integer-effect HP.
type NativeReadinessState struct {
	SourceBegin *NativeSourceCallbackReference `json:"source_begin,omitempty"`
	Material    *NativeReadinessMaterial       `json:"material,omitempty"`
	Version     string                         `json:"version"`
	OwnerID     string                         `json:"owner_id"`
	NationID    string                         `json:"nation_id"`
	RulesHash   string                         `json:"rules_hash"`
	CreatedTurn int                            `json:"created_turn"`
	Turn        int                            `json:"turn"`
	Level       string                         `json:"level"`
	HPModifier  float64                        `json:"hp_modifier"`
	Delta       float64                        `json:"delta"`
	TurnStarted int32                          `json:"turn_started"`
	Begun       bool                           `json:"begun"`
}

func (p *NativeReadinessState) UnmarshalJSON(raw []byte) error {
	type plain NativeReadinessState
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	*p = NativeReadinessState(next)
	return nil
}
func cloneNativeReadiness(p *NativeReadinessState) *NativeReadinessState {
	if p == nil {
		return nil
	}
	next := *p
	if p.SourceBegin != nil {
		ref := *p.SourceBegin
		next.SourceBegin = &ref
	}
	if p.Material != nil {
		material := *p.Material
		next.Material = &material
	}
	return &next
}
func nativeReadinessBeginBoundary(runtime *rules.RuntimeRules) (NativeSourceEventKind, NativeSourceCallbackKind) {
	if runtime != nil && runtime.NativeReadiness != nil && runtime.NativeReadiness.Version == rules.NativeReadinessAllCitiesVersion {
		return NativeSourceEventBeginAllCities, NativeSourceCallbackBeginAllCities
	}
	return NativeSourceEventBeginTurn, NativeSourceCallbackPlayerBegin
}

// Retained history integrity only, never permission to execute a callback.
func validateNativeAllCitiesReferenceHistory(header *NativeSourceTurnState, runtime *rules.RuntimeRules, cursor *NativeParticipantCursor, ref *NativeSourceCallbackReference) error {
	if header == nil || header.Events == nil || runtime == nil || runtime.NativeController == nil || cursor == nil || ref == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if ref.ProgramHash != runtime.NativeController.CatalogHash || ref.NativeIdentityHash != cursor.NativeIdentityHash {
		return fmt.Errorf("all-cities callback history has foreign source identity")
	}
	if ref.FrameGeneration > header.Generation || ref.EventSerial >= header.Events.NextSerial || ref.ParticipantInvocation > cursor.Invocation {
		return fmt.Errorf("all-cities callback history exceeds current source frontier")
	}
	if ref.CallbackOrdinal != 0 || ref.MatchCycle != 0 {
		return fmt.Errorf("all-cities callback history has unsupported event fields")
	}
	return nil
}
func validateNativeReadinessState(state State, nation Nation, runtime *rules.RuntimeRules) error {
	read := participantValidationRead{state: &state, runtime: runtime}
	return read.validateNativeReadinessState(nation)
}

func (read *participantValidationRead) validateNativeReadinessState(nation Nation) error {
	state, runtime := *read.state, read.runtime
	if nation.NativeEconomy == nil || nation.NativeEconomy.Readiness == nil {
		return nil
	}
	p := nation.NativeEconomy.Readiness
	if err := validateNativeReadinessMaterialState(p, runtime); err != nil {
		return err
	}
	sourceClock := runtime != nil && runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion
	if sourceClock {
		cursor, err := read.cursor(p.OwnerID)
		if err != nil || cursor == nil || cursor.SourceRound == nil {
			return ErrNativeSourceFrameUnavailable
		}
		if p.TurnStarted > *cursor.SourceRound {
			return fmt.Errorf("readiness starts after actual source round")
		}
		if p.Begun {
			eventKind, callback := nativeReadinessBeginBoundary(runtime)
			ref := p.SourceBegin
			if ref == nil || ref.Version != rules.NativeSourceEventsVersion || ref.Actor != p.OwnerID || ref.EventActor != p.OwnerID || ref.RulesHash != state.Rules.ContentHash || ref.Callback != callback || ref.EventKind != eventKind || ref.PlayerRound < 1 || ref.PlayerRound > *cursor.SourceRound || ref.FrameTurn != p.Turn || ref.EventSerial == 0 || ref.FrameGeneration == 0 || ref.FrameStage != NativeSourceStageCallback {
				return fmt.Errorf("readiness missing actual source Begin reference")
			}
			if runtime.NativeReadiness != nil && runtime.NativeReadiness.Version == rules.NativeReadinessAllCitiesVersion {
				if err := validateNativeAllCitiesReferenceHistory(state.NativeSourceTurn, runtime, cursor, ref); err != nil {
					return err
				}
			}
		} else if runtime.NativeReadiness != nil && runtime.NativeReadiness.Version == rules.NativeReadinessAllCitiesVersion && p.SourceBegin != nil {
			return fmt.Errorf("unbegun all-cities readiness carries a begin reference")
		}
	} else if p.SourceBegin != nil {
		return fmt.Errorf("unselected readiness source reference")
	}
	if runtime == nil || runtime.NativeReadiness == nil || p.Version != runtime.NativeReadiness.Version || p.OwnerID != nation.NativeEconomy.OwnerID || p.NationID != nation.ID || p.RulesHash != state.Rules.ContentHash || p.CreatedTurn != nation.NativeEconomy.CreatedTurn || p.CreatedTurn < 1 || !p.Begun && p.HPModifier != 1 || p.Turn < p.CreatedTurn || p.Turn > state.Phase.Turn || p.Turn > math.MaxInt32 || !p.Begun && p.Turn != p.CreatedTurn || !sourceClock && p.TurnStarted >= 0 && int(p.TurnStarted) < p.CreatedTurn || p.TurnStarted < -1 || !sourceClock && int(p.TurnStarted) > state.Phase.Turn || !supportedReadiness(p.Level) || nation.Readiness != p.Level || math.IsNaN(p.HPModifier) || math.IsInf(p.HPModifier, 0) || math.IsNaN(p.Delta) || math.IsInf(p.Delta, 0) {
		return fmt.Errorf("invalid retained native readiness binding/chronology/scalar")
	}
	return nil
}
func nativeReadinessForActor(state State, actor string) (*Nation, *NativeReadinessState, *rules.RuntimeRules, error) {
	if state.Phase.Turn < 1 || state.Phase.Turn > math.MaxInt32 {
		return nil, nil, nil, ErrNativeEconomyUnavailable
	}
	player, known := playerByIDValue(state, actor)
	if !known {
		return nil, nil, nil, ErrNativeEconomyUnavailable
	}
	nation := nationForID(&state, player.NationID)
	if nation == nil || nation.NativeEconomy == nil || nation.NativeEconomy.Readiness == nil {
		return nil, nil, nil, ErrNativeEconomyUnavailable
	}
	runtime, err := readOnlyRuntimeForState(state)
	if err != nil {
		return nil, nil, nil, err
	}
	if runtime == nil || runtime.NativeEconomy == nil || runtime.NativeEconomy.Version != rules.NativeEconomyVersionV2 {
		return nil, nil, nil, ErrNativeEconomyUnavailable
	}
	if nation.NativeEconomy.Version != rules.NativeEconomyVersionV2 || nation.NativeEconomy.OwnerID != actor || nation.NativeEconomy.NationID != nation.ID || nation.NativeEconomy.RulesHash != state.Rules.ContentHash {
		return nil, nil, nil, ErrNativeEconomyUnavailable
	}
	if err := validateNativeReadinessState(state, *nation, runtime); err != nil {
		return nil, nil, nil, err
	}
	return nation, nation.NativeEconomy.Readiness, runtime, nil
}

// InitializeNativeReadiness belongs only to actual Player.Init before that
// player's physical units/cities/groups. Missing old state is NEVER initialized
// by queries/loading/SetLevel. A real later participant birth needs its genuine
// current canonical genesis frontier, not an empty sorted snapshot.
func InitializeNativeReadiness(state *State, actor string) error {
	if state == nil || state.Phase.Turn < 1 || state.Phase.Turn > math.MaxInt32 {
		return ErrNativeEconomyUnavailable
	}
	player, known := playerByIDValue(*state, actor)
	if !known {
		return ErrNativeEconomyUnavailable
	}
	nation := nationForID(state, player.NationID)
	if nation == nil || nation.NativeEconomy == nil || nation.NativeEconomy.Readiness != nil {
		return ErrNativeEconomyUnavailable
	}
	p := nation.NativeEconomy
	runtime, err := runtimeRulesForState(*state)
	if err != nil {
		return err
	}
	if runtime == nil || runtime.NativeReadiness == nil || p.Version != rules.NativeEconomyVersionV2 || p.OwnerID != actor || p.NationID != nation.ID || p.RulesHash != state.Rules.ContentHash || p.CreatedTurn != state.Phase.Turn || p.Turn != state.Phase.Turn || p.Evaluated || p.Year != nil || p.Income != nil || nation.Readiness != "" && nation.Readiness != "war" {
		return ErrNativeEconomyUnavailable
	}
	fresh := state.Revision == 0 && state.EventSequence == 0 && state.Phase.Turn == 1
	if !fresh {
		if err := physicalBirthAtCurrent(*state, actor); err != nil {
			return err
		}
	}
	for _, city := range state.Cities {
		if city.OwnerID == actor {
			return ErrNativeEconomyUnavailable
		}
	}
	for _, unit := range state.Units {
		if unit.OwnerID == actor {
			return ErrNativeEconomyUnavailable
		}
	}
	for _, army := range state.Armies {
		if army.OwnerID == actor {
			return ErrNativeEconomyUnavailable
		}
	}
	// Source ctor sets WAR/HP1/Started-1. AI084 fixes its uninitialized delta
	// ONLY here at genuine birth; nil loaded history never acquires that zero.
	p.Readiness = nativeReadinessConstructorState(*state, actor, nation.ID, runtime)
	nation.Readiness = "war"
	return nil
}

// Used only by the genuine Player.Init body or the fully admitted explicit
// constructor above. It needs no later diplomatic/physical birth callback: source
// Readiness is created before those objects exist, including for late players.
func nativeReadinessConstructorState(state State, actor, nationID string, runtime *rules.RuntimeRules) *NativeReadinessState {
	born := &NativeReadinessState{Version: runtime.NativeReadiness.Version, OwnerID: actor, NationID: nationID, RulesHash: state.Rules.ContentHash, CreatedTurn: state.Phase.Turn, Turn: state.Phase.Turn, Level: "war", HPModifier: 1, Delta: 0, TurnStarted: -1}
	if nativeMaterialEnabled(runtime) {
		born.Material = &NativeReadinessMaterial{}
	}
	return born
}

// SourceReadinessHPModifier reads ONLY the actual retained CURRENT raw value.
// Professional/special-force damage bypasses must avoid requesting it at all.
func SourceReadinessHPModifier(state State, actor string) (float64, error) {
	_, p, _, err := nativeReadinessForActor(state, actor)
	if err != nil {
		return 0, err
	}
	if p.HPModifier <= 0 {
		return 0, fmt.Errorf("native readiness HP modifier is not strictly positive")
	}
	return p.HPModifier, nil
}
func nativeReadinessTarget(row rules.NativeReadinessGovernment, level string) (float64, error) {
	switch level {
	case "peace":
		return row.PeaceHP, nil
	case "alert":
		return row.AlertHP, nil
	case "war":
		return row.WarHP, nil
	}
	return 0, ErrNativeEconomyUnavailable
}
func nativeReadinessRank(level string) int {
	switch level {
	case "peace":
		return 0
	case "alert":
		return 1
	case "war":
		return 2
	}
	return -1
}

// SetNativeReadinessLevel is the real source SetLevel HP-state callback.
// HP does NOT change here. Material-support RecalcCost is a distinct consumer.
func SetNativeReadinessLevel(state *State, actor, level string, immediate bool) error {
	if state == nil || !supportedReadiness(level) {
		return ErrNativeEconomyUnavailable
	}
	nation, p, runtime, err := nativeReadinessForActor(*state, actor)
	if err != nil {
		return err
	}
	if level == p.Level {
		return nil
	}
	row, known := runtime.NativeReadiness.Government(nation.GovernmentID)
	if !known {
		return ErrNativeEconomyUnavailable
	}
	oldTarget, err := nativeReadinessTarget(row, p.Level)
	if err != nil {
		return err
	}
	newTarget, err := nativeReadinessTarget(row, level)
	if err != nil {
		return err
	}
	turns := row.TurnsToNewReadiness
	started := int32(state.Phase.Turn)
	if runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion && nativeReadinessRank(level) >= nativeReadinessRank(p.Level) && !immediate {
		clock, err := CurrentNativeSourceClock(*state)
		if err != nil {
			return err
		}
		if clock.Actor() != actor {
			return ErrNativeSourceFrameUnavailable
		}
		started = clock.PlayerRound()
	}
	if nativeReadinessRank(level) < nativeReadinessRank(p.Level) || immediate {
		turns = 1
		started = -1
	}
	if turns == 0 {
		return fmt.Errorf("native readiness SetLevel divides by zero turns")
	}
	delta := (newTarget - oldTarget) / float64(turns)
	if math.IsNaN(delta) || math.IsInf(delta, 0) {
		return fmt.Errorf("nonfinite native readiness delta")
	}
	var materialCost float64
	if nativeMaterialEnabled(runtime) {
		materialCost, err = recalculateNativeReadinessMaterial(*state, actor, level, runtime)
		if err != nil {
			return err
		}
	}
	p.Level = level
	p.Delta = delta
	p.TurnStarted = started
	if nativeMaterialEnabled(runtime) {
		p.Material.Cost = materialCost
	}
	nation.Readiness = level
	return nil
}

// BeginNativeReadiness is the readiness leaf of PlayerEvent::BeginTurnAllCities,
// before separately queued city work. Explicit v2 uses that actual event; v1
// retains its historical PlayerBegin/legacy phase-clock binding, not source parity.
// Source tests the threshold BEFORE addition; real overshoot is
// retained until a later callback, not rounded/clamped into a desired target.
func BeginNativeReadiness(state *State, actor string) error {
	if state == nil {
		return ErrNativeEconomyUnavailable
	}
	nation, p, runtime, err := nativeReadinessForActor(*state, actor)
	if err != nil {
		return err
	}
	var sourceBegin *NativeSourceCallbackReference
	if runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion {
		_, callback := nativeReadinessBeginBoundary(runtime)
		ref, err := CurrentNativeSourceCallbackReference(*state, actor, callback)
		if err != nil {
			return err
		}
		if ref.PlayerRound < 1 {
			return ErrNativeSourceFrameUnavailable
		}
		if p.SourceBegin != nil && ref.PlayerRound != p.SourceBegin.PlayerRound+1 || p.SourceBegin == nil && ref.PlayerRound != 1 {
			return fmt.Errorf("native readiness repeated/missing actual source Begin")
		}
		sourceBegin = &ref
	} else {
		if p.Begun && p.Turn >= state.Phase.Turn {
			return fmt.Errorf("native readiness BeginTurn repeated")
		}
		if p.Begun && state.Phase.Turn != p.Turn+1 || !p.Begun && state.Phase.Turn > p.CreatedTurn+1 {
			return fmt.Errorf("native readiness missing actual player year")
		}
	}
	row, known := runtime.NativeReadiness.Government(nation.GovernmentID)
	if !known {
		return ErrNativeEconomyUnavailable
	}
	target, err := nativeReadinessTarget(row, p.Level)
	if err != nil {
		return err
	}
	next := *p
	if p.Delta < 0 {
		if p.HPModifier > target {
			next.HPModifier = target
			next.TurnStarted = -1
		}
	} else {
		if p.HPModifier >= target-.0001 {
			next.HPModifier = target
			next.TurnStarted = -1
		} else {
			next.HPModifier += p.Delta
		}
	}
	if math.IsNaN(next.HPModifier) || math.IsInf(next.HPModifier, 0) {
		return fmt.Errorf("nonfinite native readiness current HP")
	}
	next.SourceBegin = sourceBegin
	next.Turn = state.Phase.Turn
	next.Begun = true
	*p = next
	return nil
}
