package engine

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const NativeAllCitiesStateVersion = "ctp2-source-all-cities-counters-v1"

// These are actual Player assignments, not projections or completion tokens.
// Missing old data remains unknown until the real reset body assigns it.
// Later nonzero population-science/virtual-budget writers must be joined before
// those values can be admitted; the currently implemented writer only resets0.
type NativeAllCitiesState struct {
	Version           string                        `json:"version"`
	PopulationScience int32                         `json:"population_science"`
	VirtualGoldSpent  int32                         `json:"virtual_gold_spent"`
	Begin             NativeSourceCallbackReference `json:"begin"`
}

func (p *NativeAllCitiesState) UnmarshalJSON(raw []byte) error {
	type plain NativeAllCitiesState
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	if next.Version != NativeAllCitiesStateVersion || next.PopulationScience != 0 || next.VirtualGoldSpent != 0 {
		return fmt.Errorf("unsupported source all-cities counter version/writer")
	}
	*p = NativeAllCitiesState(next)
	return nil
}
func validateNativeAllCitiesState(state State, nation Nation, r *rules.RuntimeRules) error {
	read := participantValidationRead{state: &state, runtime: r}
	return read.validateNativeAllCitiesState(nation)
}

func (read *participantValidationRead) validateNativeAllCitiesState(nation Nation) error {
	state, r := *read.state, read.runtime
	if nation.NativeEconomy == nil || nation.NativeEconomy.AllCities == nil {
		return nil
	}
	if r == nil || r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion {
		return ErrNativeSourceFrameUnavailable
	}
	p := nation.NativeEconomy.AllCities
	ref := p.Begin
	cursor, err := read.cursor(nation.NativeEconomy.OwnerID)
	if err != nil || cursor == nil || cursor.SourceRound == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if p.Version != NativeAllCitiesStateVersion || p.PopulationScience != 0 || p.VirtualGoldSpent != 0 || ref.Version != rules.NativeSourceEventsVersion || ref.RulesHash != state.Rules.ContentHash || ref.Actor != nation.NativeEconomy.OwnerID || ref.EventActor != ref.Actor || ref.EventKind != NativeSourceEventBeginAllCities || ref.Callback != NativeSourceCallbackBeginAllCities || ref.FrameStage != NativeSourceStageCallback || ref.PlayerRound < 1 || ref.PlayerRound > *cursor.SourceRound || ref.FrameTurn < nation.NativeEconomy.CreatedTurn || ref.FrameTurn > state.Phase.Turn || ref.EventSerial == 0 || ref.FrameGeneration == 0 || ref.ParticipantInvocation == 0 {
		return fmt.Errorf("unbound source all-cities counters")
	}
	return validateNativeAllCitiesReferenceHistory(state.NativeSourceTurn, r, cursor, &ref)
}

// CTP-TURN-001: CanStartCountdown is a pure predicate. When the COMPLETE pinned
// script closure lacks BOTH announcement segments, checking for their existence
// first safely excludes the original NULL dereference. This does NOT manufacture
// a false countdown result, start a countdown, or skip an available script body.
func nativeAllCitiesScriptsAvailable(r *rules.RuntimeRules) bool {
	if r == nil || r.CombatModifierAbsence == nil || rules.ValidateCombatModifierAbsence(r.CombatModifierAbsence) != nil {
		return false
	}
	for _, file := range r.CombatModifierAbsence.Files {
		text := strings.ToLower(file.Source)
		if strings.Contains(text, "beginturnallcities") || strings.Contains(text, "gcreadytoactivateus") || strings.Contains(text, "gcreadytoactivatethem") {
			return false
		}
	}
	return true
}

// PlayerEvent.cpp138–188, entered only through the actual private dispatcher.
// Capital distance uses the retained actual Player::m_capitol identity and
// its real constructor/insertion/build/loss writers, never a last-effect guess.
// No annual/year simulation is called; subsequent global tails keep their order.
func (s *nativeSourceResolutionSession) runAllCitiesEvent(read callbackInputRead) error {
	if s == nil || s.state == nil || s.runtime == nil {
		return ErrNativeSourceFrameUnavailable
	}
	baseline, err := captureGuardedWorld(*s.state, s.runtime)
	if err != nil {
		return err
	}
	if s.state.AIObservationTrace != nil && s.state.AIObservationTrace.nuclearExecution != nil {
		return ErrNativeSourceFrameUnavailable
	}
	// Own the ENTIRE dependency graph BEFORE the first borrowed Err callback.
	// Otherwise a transient context mutation/restoration could influence physics
	// while still matching a final equality snapshot.
	var privateBefore State
	copyAIObservationTrace(&privateBefore, *s.state)
	copied, err := copyJSONValue(reflect.ValueOf(*s.state))
	if err != nil {
		return err
	}
	trial := *s
	owned := copied.Interface().(State)
	copyAIObservationTrace(&owned, *s.state)
	actualRuntime, err := runtimeRulesForState(owned)
	if err != nil {
		return err
	}
	if actualRuntime == nil || !reflect.DeepEqual(*actualRuntime, *s.runtime) {
		return ErrNativeSourceFrameUnavailable
	}
	// The compiler returns an owned graph, including non-JSON derived fields.
	// Rechecking the actual pin also rejects a runtime poisoned by an earlier
	// borrowed outer-dispatch context before this handler began.
	prepared := *actualRuntime
	trial.state, trial.runtime = &owned, &prepared
	actor := s.actor
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing || s.actor != actor || s.state.NativePhysicalOrderError != nil {
		if s.state.NativePhysicalOrderError != nil {
			return s.state.NativePhysicalOrderError
		}
		return ErrNativeSourceFrameUnavailable
	}
	current := owned.NativeSourceTurn.Events.Current
	if current == nil || current.Kind != NativeSourceEventBeginAllCities || current.Actor != actor || owned.NativeSourceTurn.Events.SelectedActor != actor || owned.NativeSourceTurn.Events.Pause != "" {
		return ErrNativeSourceFrameUnavailable
	}
	ref, err := CurrentNativeSourceCallbackReference(owned, actor, NativeSourceCallbackBeginAllCities)
	if err != nil {
		return err
	}
	if err := read.compareOriginal(s, ref, NativeSourceCallbackBeginAllCities, actor); err != nil {
		return err
	}
	if prepared.NativeReadiness == nil || prepared.NativeReadiness.Version != rules.NativeReadinessAllCitiesVersion {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if !nativeAllCitiesScriptsAvailable(&prepared) {
		// Available announcement segments are unreachable only when the
		// ACTUAL retained source predicate is false. Never infer that from
		// a missing wonder/city, source age or an absent old cache.
		if prepared.CombatModifierAbsence == nil || rules.ValidateCombatModifierAbsence(prepared.CombatModifierAbsence) != nil {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		for _, file := range prepared.CombatModifierAbsence.Files {
			if strings.Contains(strings.ToLower(file.Source), "beginturnallcities") {
				return ErrNativeSourceTurnCallbacksUnavailable
			}
		}
		ready, err := nativeGaiaCanStartCountdown(owned, actor, &prepared)
		if err != nil {
			return err
		}
		if ready {
			// Positive available-script execution is not a fabricated no-op.
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	nation := nationForID(&owned, nationForPlayer(owned, actor))
	if nation == nil || nation.NativeEconomy == nil {
		return ErrNativeEconomyUnavailable
	}
	if err := validateNativeNationEconomy(owned, *nation, &prepared); err != nil {
		return err
	}
	if nation.NativeEconomy.CapitalIdentity == nil {
		return fmt.Errorf("%w: actual source capital identity unavailable", ErrNativeSourceTurnCallbacksUnavailable)
	}
	if nation.NativeEconomy.AllCities != nil && nation.NativeEconomy.AllCities.Begin.PlayerRound >= ref.PlayerRound {
		return fmt.Errorf("source all-cities body already executed")
	}
	nation.NativeEconomy = cloneNativeNationEconomy(nation.NativeEconomy)
	// Source's function-local static `dead` list is never read or appended by any
	// other statement; clearing that empty private list has no canonical effect.
	nation.NativeEconomy.AllCities = &NativeAllCitiesState{Version: NativeAllCitiesStateVersion, Begin: ref}
	if err := SetNativeEconomyPlayerGoldSavings(s.ctx, &owned, ref); err != nil {
		return err
	}
	if err := BeginNativeReadiness(&owned, actor); err != nil {
		return err
	}
	// The context builder only prepares indexes and refreshes weighted capital
	// distances. For selected source clocks it now requires the actual retained
	// pointer. No production/support/growth/year phase is invoked here. A known
	// null capital preserves old costs exactly, as the source conditional does.
	if nation.NativeEconomy.CapitalIdentity.CityID != "" {
		if _, err := newNativeAnnualContext(s.ctx, &owned, &prepared, actor); err != nil {
			return err
		}
	}
	if err := trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err := validateNativeAllCitiesState(owned, *nationForID(&owned, nationForPlayer(owned, actor)), &prepared); err != nil {
		return err
	}
	if err := s.ctx.Err(); err != nil {
		return err
	}
	if err := s.checkRoots(); err != nil {
		return err
	}
	same, err := baseline.matches(*s.state, s.runtime)
	if err != nil {
		return err
	}
	if s.actor != actor || !same || !reflect.DeepEqual(prepared, *s.runtime) || !reflect.DeepEqual(privateBefore.AIObservationTrace, s.state.AIObservationTrace) || s.state.NativePhysicalOrderError != nil {
		return ErrNativeSourceFrameUnavailable
	}
	*s.state = owned
	return nil
}
