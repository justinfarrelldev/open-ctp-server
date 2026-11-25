package engine

import (
	"bytes"
	"fmt"
	"math"
	"reflect"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const nativeSourceSupportVersion = "ctp2-source-empty-support-v1"

// The actual WonderTracker::RecomputeIsBuilding assignment at BeginSupport.
// The historical version string remains readable. Supported callbacks have no
// owned wonder/queued-wonder contribution and zero pact science; owned cities
// must have completed their real CityBegin/BuildFront, not forecast values.
// This state is never inferred on load or used as whole-turn admission.
type NativeSourceSupportState struct {
	Version         string                        `json:"version"`
	BuildingWonders uint64                        `json:"building_wonders"`
	Callback        NativeSourceCallbackReference `json:"callback"`
}

func (p *NativeSourceSupportState) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceSupportState
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	if next.Version != nativeSourceSupportVersion || next.BuildingWonders != 0 {
		return fmt.Errorf("unsupported source support history")
	}
	*p = NativeSourceSupportState(next)
	return nil
}
func validateNativeSourceSupport(state State, n Nation, r *rules.RuntimeRules) error {
	if n.NativeEconomy == nil || n.NativeEconomy.SourceSupport == nil {
		return nil
	}
	p := n.NativeEconomy.SourceSupport
	ref := p.Callback
	cursor, err := nativeParticipantCursorFor(state, n.NativeEconomy.OwnerID, r)
	if err != nil || cursor == nil || cursor.SourceRound == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if r == nil || r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || p.Version != nativeSourceSupportVersion || p.BuildingWonders != 0 || ref.Version != rules.NativeSourceEventsVersion || ref.RulesHash != state.Rules.ContentHash || ref.Actor != n.NativeEconomy.OwnerID || ref.EventActor != ref.Actor || ref.EventKind != NativeSourceEventBeginSupport || ref.Callback != NativeSourceCallbackBeginSupport || ref.FrameStage != NativeSourceStageCallback || ref.FrameTurn < n.NativeEconomy.CreatedTurn || ref.FrameTurn > state.Phase.Turn || ref.PlayerRound < 1 || ref.PlayerRound > *cursor.SourceRound || ref.EventSerial == 0 || ref.FrameGeneration == 0 || ref.ParticipantInvocation == 0 {
		return fmt.Errorf("unbound source support history")
	}
	return validateNativeAllCitiesReferenceHistory(state.NativeSourceTurn, r, cursor, &ref)
}

// Prove the source's real closed branch BEFORE publishing Current. No current
// foreign science exists when the world is cityless, or when the actor has no
// active research pact. No wonder modifier can draw RNG. The shared
// controller-neutral price (or retained legacy human price)
// is strictly positive, so zero bank+zero income cannot enqueue GrantAdvance.
// Positive own science is accepted only after real source city callbacks and
// only when no deferred grant is needed. Foreign pacts, legacy AI multipliers,
// wonder RNG and GrantAdvance still require their actual producers.
func nativeSourceSupportInputs(state State, actor string, r *rules.RuntimeRules) error {
	_, _, err := nativeSourceActualSupportScience(state, actor, r)
	return err
}

func nativeSourceEmptySupportPrice(state State, actor string, r *rules.RuntimeRules) (int32, error) {
	return nativeSourceSupportPrice(state, actor, r, false)
}

func nativeSourceSupportPrice(state State, actor string, r *rules.RuntimeRules, completedCities bool) (int32, error) {
	if r == nil || r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion {
		return 0, ErrNativeSourceFrameUnavailable
	}
	if r.CombatModifierAbsence == nil || rules.ValidateCombatModifierAbsence(r.CombatModifierAbsence) != nil {
		return 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	for _, f := range r.CombatModifierAbsence.Files {
		if strings.Contains(strings.ToLower(f.Source), "beginturnsupport") {
			return 0, ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	player, known := playerByIDValue(state, actor)
	if !known || (player.Controller != ControllerHuman && player.Controller != ControllerAI) {
		return 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	cities, err := SourceActorCityRoster(state, actor)
	if err != nil || (!completedCities && len(cities) != 0) {
		return 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	if len(state.Cities) != 0 {
		// WonderTracker::RecomputeIsBuilding and Player::BeginTurnScience
		// traverse OWN cities. Foreign city science is read only behind an
		// active AgreementMatrix research pact (Sci.cpp71–97). Prove the
		// negative from complete current protocol history, never from absent
		// diplomacy data or a foreign-city census projected to the AI.
		if state.DiplomaticProtocol == nil || validateDiplomaticProtocol(state) != nil {
			return 0, ErrNativeSourceTurnCallbacksUnavailable
		}
		for _, pact := range state.DiplomaticProtocol.Pacts {
			if pact.Kind == "research-pact" && pact.EndedTurn == nil && (pact.A == actor || pact.B == actor) {
				return 0, ErrNativeSourceTurnCallbacksUnavailable
			}
		}
	}
	n := nationForID(&state, nationForPlayer(state, actor))
	if n == nil || n.NativeEconomy == nil || n.NativeEconomy.Knowledge == nil || n.NativeEconomy.GoldStats == nil {
		return 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	if err := nativeAdvanceKnowledgeHeader(state, *n, r); err != nil {
		return 0, err
	}
	if err := validateNativeGoldStats(state, *n, r); err != nil {
		return 0, err
	}
	if n.ResearchProgress < 0 || n.ResearchProgress > math.MaxInt32 || (!completedCities && n.ResearchProgress != 0) {
		return 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	for _, w := range state.Wonders {
		if w.OwnerID == actor {
			return 0, ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	advance, known := r.Advance(n.ResearchTargetID)
	d := r.DifficultyEffects()
	if !known || advance.Cost <= 0 || advance.Cost > math.MaxInt32 || d == nil || d.ScienceHandicap < 0 || math.IsNaN(d.HumanScienceBonus) || math.IsInf(d.HumanScienceBonus, 0) || d.HumanScienceBonus <= -1 {
		return 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	if player.Controller == ControllerAI && d.ControllerPolicy != rules.ControllerNeutralDifficultyV1 {
		return 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	if len(n.Advances) > 0 && int64(d.ScienceHandicap) > (math.MaxInt32-int64(advance.Cost))/int64(len(n.Advances)) {
		return 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	base := int64(advance.Cost) + int64(d.ScienceHandicap)*int64(len(n.Advances))
	// Same AI-059 controller-neutral rule as shared researchCost: neither
	// side receives the source's controller-only bonus/multiplier. Legacy
	// human pins still retain their selected HumanScienceBonus arithmetic.
	price := float64(base)
	if d.ControllerPolicy != rules.ControllerNeutralDifficultyV1 {
		price += math.Ceil(float64(base) * d.HumanScienceBonus)
	}
	if price <= 0 || price > math.MaxInt32 {
		return 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	return int32(price), nil
}

// Source Player::BeginTurnScience1893 consumes actual completed OWN city
// science. No private foreign production is read through the research-pact gate.
func nativeSourceActualSupportScience(state State, actor string, r *rules.RuntimeRules) (int32, int32, error) {
	ids, err := SourceActorCityRoster(state, actor)
	if err != nil {
		return 0, 0, err
	}
	if len(ids) == 0 {
		price, err := nativeSourceEmptySupportPrice(state, actor, r)
		return 0, price, err
	}
	price, err := nativeSourceSupportPrice(state, actor, r, true)
	if err != nil {
		return 0, 0, err
	}
	cursor, err := nativeParticipantCursorFor(state, actor, r)
	if err != nil || cursor == nil || cursor.SourceRound == nil {
		return 0, 0, ErrNativeSourceFrameUnavailable
	}
	science := int64(0)
	for _, id := range ids {
		city, ok := cityByID(state, id)
		if !ok || city.OwnerID != actor || city.NativeEconomy == nil || !city.NativeEconomy.Evaluated || city.NativeEconomy.TurnState == nil || city.NativeEconomy.TurnState.LastBegin == nil || city.NativeEconomy.TurnState.LastBuildFront == nil {
			return 0, 0, ErrNativeSourceTurnCallbacksUnavailable
		}
		if err := validateNativeCityEconomy(state, *city, r); err != nil {
			return 0, 0, err
		}
		p := city.NativeEconomy.TurnState
		if p.LastBegin.PlayerRound != *cursor.SourceRound || p.LastBuildFront.PlayerRound != *cursor.SourceRound || p.LastBegin.FrameTurn != state.Phase.Turn || p.LastBuildFront.FrameGeneration >= state.NativeSourceTurn.Generation || city.NativeEconomy.Science < 0 {
			return 0, 0, ErrNativeSourceTurnCallbacksUnavailable
		}
		if len(city.Queue) != 0 && city.Queue[0].Kind == ProductionWonder {
			return 0, 0, ErrNativeSourceTurnCallbacksUnavailable
		}
		science += int64(city.NativeEconomy.Science)
		if science > math.MaxInt32 {
			return 0, 0, fmt.Errorf("source city science aggregate overflow")
		}
	}
	n := nationForID(&state, nationForPlayer(state, actor))
	_, grant, err := nativeSourceScienceBalance(int32(n.ResearchProgress), int32(science), price, false)
	if err != nil {
		return 0, 0, err
	}
	if grant {
		return 0, 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	return int32(science), price, nil
}

func (s *nativeSourceResolutionSession) runSupportEvent() error {
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing || (s.state.AIObservationTrace != nil && s.state.AIObservationTrace.nuclearExecution != nil) {
		return ErrNativeSourceFrameUnavailable
	}
	baseline, err := nativeWorldRuntimeSnapshot(*s.state, s.runtime)
	if err != nil {
		return err
	}
	trial, err := s.cloneTrial()
	if err != nil {
		return err
	}
	delta, price, err := nativeSourceActualSupportScience(*trial.state, s.actor, s.runtime)
	if err != nil {
		return err
	}
	ref, err := CurrentNativeSourceCallbackReference(*trial.state, s.actor, NativeSourceCallbackBeginSupport)
	if err != nil {
		return err
	}
	if err := ValidateNativeSourceCallbackReference(*s.state, ref, NativeSourceCallbackBeginSupport, s.actor); err != nil {
		return err
	}
	n := nationForID(trial.state, nationForPlayer(*trial.state, s.actor))
	// Player::BeginTurnWonders: CalcWonderGold=0; reset this owner's queued
	// wonder mask. BeginTurnScience sums actual completed own city science;
	// only the proved empty-pact/no-grant branch is supported here.
	next, grant, err := nativeSourceScienceBalance(int32(n.ResearchProgress), delta, price, false)
	if err != nil || grant {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	n.ResearchProgress = int(next)
	n.NativeEconomy.GoldStats.ScienceThisTurn = delta
	n.NativeEconomy.SourceSupport = &NativeSourceSupportState{Version: nativeSourceSupportVersion, Callback: ref}
	if err := trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err := validateNativeSourceSupport(*trial.state, *n, s.runtime); err != nil {
		return err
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
	if !bytes.Equal(baseline, after) || !reflect.DeepEqual(s.runtime, trial.runtime) {
		return ErrNativeSourceFrameUnavailable
	}
	*s.state = *trial.state
	return nil
}
