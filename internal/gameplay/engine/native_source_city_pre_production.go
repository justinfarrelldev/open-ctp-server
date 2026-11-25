package engine

import (
	"bytes"
	"fmt"
	"reflect"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const NativeCityPreProductionVersion = "ctp2-source-city-pre-production-v1"

type NativeCityPreProductionState struct {
	Version  string                        `json:"version"`
	CityID   string                        `json:"city_id"`
	OwnerID  string                        `json:"owner_id"`
	Callback NativeSourceCallbackReference `json:"callback"`
}

func (p *NativeCityPreProductionState) UnmarshalJSON(raw []byte) error {
	type plain NativeCityPreProductionState
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	if next.Version != NativeCityPreProductionVersion || next.CityID == "" || next.OwnerID == "" {
		return fmt.Errorf("invalid source city first-pass identity")
	}
	*p = NativeCityPreProductionState(next)
	return nil
}
func validateNativeCityPreProduction(state State, city City, r *rules.RuntimeRules) error {
	if city.NativeEconomy == nil || city.NativeEconomy.SourcePreProduction == nil {
		return nil
	}
	p := city.NativeEconomy.SourcePreProduction
	ref := p.Callback
	if r == nil || r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion ||
		p.Version != NativeCityPreProductionVersion || p.CityID != city.ID || p.OwnerID != city.OwnerID ||
		ref.Version != rules.NativeSourceEventsVersion || ref.RulesHash != state.Rules.ContentHash ||
		ref.EventKind != NativeSourceEventCityPreProduction || ref.Callback != NativeSourceCallbackCityPreProduction ||
		ref.EventActor != ref.Actor || ref.FrameStage != NativeSourceStageCallback ||
		ref.FrameTurn < city.NativeEconomy.CreatedTurn || ref.FrameTurn > state.Phase.Turn ||
		ref.PlayerRound < 1 || ref.EventSerial == 0 || ref.FrameGeneration == 0 || ref.ParticipantInvocation == 0 {
		return fmt.Errorf("unbound source city first-pass history")
	}
	cursor, err := nativeParticipantCursorFor(state, ref.Actor, r)
	if err != nil || cursor == nil || cursor.SourceRound == nil || ref.PlayerRound > *cursor.SourceRound {
		return ErrNativeSourceFrameUnavailable
	}
	return validateNativeAllCitiesReferenceHistory(state.NativeSourceTurn, r, cursor, &ref)
}
func nativeCityPreProductionScriptsKnownAbsent(r *rules.RuntimeRules) bool {
	if r == nil || r.CombatModifierAbsence == nil || rules.ValidateCombatModifierAbsence(r.CombatModifierAbsence) != nil {
		return false
	}
	for _, file := range r.CombatModifierAbsence.Files {
		text := strings.ToLower(file.Source)
		// Happy::CalcHappiness also calls mod_CityHappiness AFTER CalcCrime.
		// Event-handler absence alone does not prove that modifier unavailable.
		if strings.Contains(text, "cityturnpreproduction") || strings.Contains(text, "cityhappiness") {
			return false
		}
	}
	return true
}

// CityEvent.cpp119–129. Only genuine private dispatch owns execution. Current
// owner is resolved at execution, not relabelled from the producer's actor.
func (s *nativeSourceResolutionSession) runCityPreProductionEvent() error {
	if s == nil || s.state == nil || s.runtime == nil {
		return ErrNativeSourceFrameUnavailable
	}
	baseline, err := nativeWorldRuntimeSnapshot(*s.state, s.runtime)
	if err != nil {
		return err
	}
	if s.state.AIObservationTrace != nil && s.state.AIObservationTrace.nuclearExecution != nil {
		return ErrNativeSourceFrameUnavailable
	}
	var privateBefore State
	copyAIObservationTrace(&privateBefore, *s.state)
	copied, err := copyJSONValue(reflect.ValueOf(*s.state))
	if err != nil {
		return err
	}
	owned := copied.Interface().(State)
	copyAIObservationTrace(&owned, *s.state)
	actual, err := runtimeRulesForState(owned)
	if err != nil {
		return err
	}
	if actual == nil || !reflect.DeepEqual(*actual, *s.runtime) {
		return ErrNativeSourceFrameUnavailable
	}
	trial := *s
	trial.state, trial.runtime = &owned, actual
	actor := s.actor
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing || s.actor != actor || s.state.NativePhysicalOrderError != nil {
		return ErrNativeSourceFrameUnavailable
	}
	if owned.NativeSourceTurn == nil || owned.NativeSourceTurn.Events == nil {
		return ErrNativeSourceFrameUnavailable
	}
	event := owned.NativeSourceTurn.Events.Current
	if event == nil || event.Kind != NativeSourceEventCityPreProduction || event.SubjectID == "" || event.Actor != actor || owned.NativeSourceTurn.Events.SelectedActor != actor || owned.NativeSourceTurn.Events.Pause != "" {
		return ErrNativeSourceFrameUnavailable
	}
	ref, err := CurrentNativeSourceCallbackReference(owned, actor, NativeSourceCallbackCityPreProduction)
	if err != nil {
		return err
	}
	if err := ValidateNativeSourceCallbackReference(*s.state, ref, NativeSourceCallbackCityPreProduction, actor); err != nil {
		return err
	}
	if !nativeCityPreProductionScriptsKnownAbsent(actual) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	city, exists := cityByID(owned, event.SubjectID)
	if exists {
		if city.NativeEconomy == nil {
			return ErrNativeEconomyUnavailable
		}
		if err := validateNativeCityEconomy(owned, *city, actual); err != nil {
			return err
		}
		if city.NativeEconomy.SourcePreProduction != nil && city.NativeEconomy.SourcePreProduction.Callback == ref {
			return fmt.Errorf("source city first pass already executed")
		}
		inspector, err := newNativeEconomicInspectorContext(s.ctx, owned, actual, nil)
		if err != nil {
			return err
		}
		if err := refreshNativePipelineHappiness(&owned, inspector, city, true); err != nil {
			return err
		}
		// CheckRiot resets FALSE before flag/tutorial checks. Above/equal threshold
		// has this SAME no-draw result regardless of those otherwise required facts.
		// Below threshold needs actual city flag/tutorial, RNG, SLIC and score writers;
		// never replace an unavailable positive branch with a fabricated no-riot.
		if city.NativeEconomy.Happiness < float64(actual.NativeEconomy.Constants.RiotLevel) {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		city.Rioting = false
		city.NativeEconomy.SourcePreProduction = &NativeCityPreProductionState{Version: NativeCityPreProductionVersion, CityID: city.ID, OwnerID: city.OwnerID, Callback: ref}
	}
	if err := trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if exists {
		if err := validateNativeCityPreProduction(owned, *city, actual); err != nil {
			return err
		}
	}
	if err := s.ctx.Err(); err != nil {
		return err
	}
	if err := s.checkRoots(); err != nil {
		return err
	}
	after, err := nativeWorldRuntimeSnapshot(*s.state, s.runtime)
	if err != nil {
		return err
	}
	if actor != s.actor || !bytes.Equal(baseline, after) || !reflect.DeepEqual(*actual, *s.runtime) || !reflect.DeepEqual(privateBefore.AIObservationTrace, s.state.AIObservationTrace) || s.state.NativePhysicalOrderError != nil {
		return ErrNativeSourceFrameUnavailable
	}
	*s.state = owned
	return nil
}
