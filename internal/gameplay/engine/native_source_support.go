package engine

import (
	"context"
	"fmt"
	"math"
	"reflect"
	"strconv"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const nativeSourceSupportVersion = "ctp2-source-empty-support-v1"

// BeginSupport records the owned wonder queue mask and, until consumed,
// the identity of the one deferred discovery paid for by this callback.
type NativeSourceSupportState struct {
	GrantSerial     uint64                        `json:"grant_serial,omitempty"`
	GrantAdvanceID  string                        `json:"grant_advance_id,omitempty"`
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
	if next.Version != nativeSourceSupportVersion || (next.GrantSerial == 0) != (next.GrantAdvanceID == "") {
		return fmt.Errorf("unsupported source support history")
	}
	*p = NativeSourceSupportState(next)
	return nil
}
func validateNativeSourceSupport(state State, n Nation, r *rules.RuntimeRules) error {
	read := participantValidationRead{state: &state, runtime: r}
	return read.validateNativeSourceSupport(n)
}

func (read *participantValidationRead) validateNativeSourceSupport(n Nation) error {
	state, r := *read.state, read.runtime
	if n.NativeEconomy == nil || n.NativeEconomy.SourceSupport == nil {
		return nil
	}
	p := n.NativeEconomy.SourceSupport
	ref := p.Callback
	cursor, err := read.cursor(n.NativeEconomy.OwnerID)
	if err != nil || cursor == nil || cursor.SourceRound == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if r == nil || r.NativeEconomy == nil || r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || p.Version != nativeSourceSupportVersion || (len(r.NativeEconomy.Wonders) < 64 && p.BuildingWonders>>len(r.NativeEconomy.Wonders) != 0) || ref.Version != rules.NativeSourceEventsVersion || ref.RulesHash != state.Rules.ContentHash || ref.Actor != n.NativeEconomy.OwnerID || ref.EventActor != ref.Actor || ref.EventKind != NativeSourceEventBeginSupport || ref.Callback != NativeSourceCallbackBeginSupport || ref.FrameStage != NativeSourceStageCallback || ref.FrameTurn < n.NativeEconomy.CreatedTurn || ref.FrameTurn > state.Phase.Turn || ref.PlayerRound < 1 || ref.PlayerRound > *cursor.SourceRound || ref.EventSerial == 0 || ref.FrameGeneration == 0 || ref.ParticipantInvocation == 0 {
		return fmt.Errorf("unbound source support history")
	}
	if err := validateNativeAllCitiesReferenceHistory(state.NativeSourceTurn, r, cursor, &ref); err != nil {
		return err
	}
	if (p.GrantSerial == 0) != (p.GrantAdvanceID == "") {
		return ErrNativeSourceFrameUnavailable
	}
	if p.GrantSerial != 0 {
		q := state.NativeSourceTurn.Events
		if q == nil {
			return ErrNativeSourceFrameUnavailable
		}
		matches := func(e NativeSourceEvent) bool {
			return e.Kind == NativeSourceEventGrantAdvance && e.Serial == p.GrantSerial && validateNativeScienceGrant(state, e, r) == nil
		}
		if q.Current != nil && matches(*q.Current) {
			return nil
		}
		for _, e := range q.Queue {
			if matches(e) {
				return nil
			}
		}
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}

func nativeSourceSupportInputs(state State, actor string, r *rules.RuntimeRules) error {
	_, _, err := nativeSourceActualSupportScience(state, actor, r)
	return err
}

func nativeSourceSupportPrice(state State, actor string, r *rules.RuntimeRules) (int32, error) {
	if r == nil || r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion {
		return 0, ErrNativeSourceFrameUnavailable
	}
	if !nativeSourceScriptsExcludeEvent(r, "BeginTurnSupport") {
		return 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	player, known := playerByIDValue(state, actor)
	if !known || (player.Controller != ControllerHuman && player.Controller != ControllerAI) {
		return 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	if (r.DiplomaticCommandsVersion != "" && state.DiplomaticProtocol == nil && len(state.Cities) > 0) || validateDiplomaticProtocol(state) != nil {
		return 0, ErrNativeSourceTurnCallbacksUnavailable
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
	if n.ResearchProgress < 0 || n.ResearchProgress > math.MaxInt32 {
		return 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	if n.ResearchTargetID == "" {
		return 0, nil
	} // No active research: record output, never grant an invalid DB row.
	advance, known := r.Advance(n.ResearchTargetID)
	d := r.DifficultyEffects()
	if !known || containsString(n.Advances, advance.ID) || advance.Cost <= 0 || advance.Cost > math.MaxInt32 || d == nil || d.ScienceHandicap < 0 || math.IsNaN(d.HumanScienceBonus) || math.IsInf(d.HumanScienceBonus, 0) || d.HumanScienceBonus <= -1 {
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
// science plus active treaty contributions in the authoritative economy only.
func nativeSourceActualSupportScience(state State, actor string, r *rules.RuntimeRules) (int32, int32, error) {
	ids, err := SourceActorCityRoster(state, actor)
	if err != nil {
		return 0, 0, err
	}
	price, err := nativeSourceSupportPrice(state, actor, r)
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
		science += int64(city.NativeEconomy.Science)
		if science > math.MaxInt32 {
			return 0, 0, fmt.Errorf("source city science aggregate overflow")
		}
	}
	// A treaty improves domestic research productivity. Its dividend uses the
	// same pre-treaty base for every partner, never a hidden foreign city census.
	domestic := science
	if state.DiplomaticProtocol != nil {
		for _, pact := range state.DiplomaticProtocol.Pacts {
			if pact.Kind == "research-pact" && pact.EndedTurn == nil && (pact.A == actor || pact.B == actor) {
				science += domestic / 20
				if science > math.MaxInt32 {
					return 0, 0, ErrNativeEconomyUnavailable
				}
			}
		}
	}
	if price == 0 {
		return int32(science), price, nil
	}
	n := nationForID(&state, nationForPlayer(state, actor))
	_, grant, err := nativeSourceScienceBalance(int32(n.ResearchProgress), int32(science), price, false)
	if err != nil {
		return 0, 0, err
	}
	if grant && !nativeSourceScriptsExcludeEvent(r, "GrantAdvance") {
		return 0, 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	return int32(science), price, nil
}

func (s *nativeSourceResolutionSession) runSupportEvent(read callbackInputRead) error {
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing || (s.state.AIObservationTrace != nil && s.state.AIObservationTrace.nuclearExecution != nil) {
		return ErrNativeSourceFrameUnavailable
	}
	trial, unchanged, err := s.localEventTrial(actorNations, func() (*nativeSourceResolutionSession, error) {
		return s.cloneActorRecordTrial(actorNations, s.nationRecordSet())
	})
	if err != nil {
		return err
	}
	delta, price, err := nativeSourceActualSupportScience(*trial.state, s.actor, s.runtime)
	if err != nil {
		return err
	}
	ref, err := trial.dispatchReference(NativeSourceCallbackBeginSupport)
	if err != nil {
		return err
	}
	if err := read.compareOriginal(s, ref, NativeSourceCallbackBeginSupport, s.actor); err != nil {
		return err
	}
	n := nationForID(trial.state, nationForPlayer(*trial.state, s.actor))
	randomGrant := false
	if price > 0 {
		randomGrant, err = rollNativeSupportDiscovery(trial.state, s.actor, s.runtime)
		if err != nil {
			return err
		}
	}
	next, grant, err := nativeSourceScienceBalance(int32(n.ResearchProgress), delta, price, randomGrant)
	if err != nil {
		return err
	}
	if n.ResearchTargetID == "" {
		grant = false
		next = 0
	}
	n.ResearchProgress = int(next)
	gold := wonderGoldForPlayerWithRules(*trial.state, s.actor, s.runtime)
	if gold < 0 || gold > math.MaxInt32-n.Gold {
		return ErrNativeEconomyUnavailable
	}
	n.Gold += gold
	n.NativeEconomy.GoldStats.ScienceThisTurn = delta
	n.NativeEconomy.SourceSupport = &NativeSourceSupportState{Version: nativeSourceSupportVersion, Callback: ref}
	for _, city := range trial.state.Cities {
		if city.OwnerID != s.actor || len(city.Queue) == 0 || city.Queue[0].Kind != ProductionWonder {
			continue
		}
		found := false
		for i, w := range trial.runtime.NativeEconomy.Wonders {
			if w.ID == city.Queue[0].ID && i < 64 {
				n.NativeEconomy.SourceSupport.BuildingWonders |= 1 << uint(i)
				found = true
				break
			}
		}
		if !found {
			return ErrNativeEconomyUnavailable
		}
	}
	if grant {
		if !nativeSourceScriptsExcludeEvent(trial.runtime, "GrantAdvance") {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		n.NativeEconomy.SourceSupport.GrantSerial = trial.state.NativeSourceTurn.Events.NextSerial
		n.NativeEconomy.SourceSupport.GrantAdvanceID = n.ResearchTargetID
		if err := trial.insert(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventGrantAdvance, Actor: s.actor, SubjectID: n.ResearchTargetID}); err != nil {
			return err
		}
	}
	finish := trial.finishCurrentSourceEvent
	if grant && unchanged == nil {
		// insert just produced an independent, manually normalized writer.
		// A codec savepoint alone is not such a writer.
		finish = trial.finishPrivateInsertedEvent
	}
	if err := finish(); err != nil {
		return err
	}
	if err := validateNativeSourceSupport(*trial.state, *n, s.runtime); err != nil {
		return err
	}
	if err := s.pollContext(); err != nil {
		return err
	}
	if err := s.checkRoots(); err != nil {
		return err
	}
	if unchanged != nil {
		if err := unchanged(); err != nil {
			return err
		}
	}
	if !reflect.DeepEqual(s.runtime, trial.runtime) {
		return ErrNativeSourceFrameUnavailable
	}
	*s.state = *trial.state
	return nil
}

// Both wonder chances accelerate the selected domestic target. Never select
// an advance from a foreign inventory. At most one grant can be queued.
func rollNativeSupportDiscovery(s *State, actor string, r *rules.RuntimeRules) (bool, error) {
	assets, err := nativeSourceOwnedActiveWonders(context.Background(), *s, actor, r)
	if err != nil {
		return false, err
	}
	chance := 0
	for _, asset := range assets {
		fields, err := asset.Fields()
		if err != nil {
			return false, err
		}
		for _, f := range fields {
			if f.Key != "RandomAdvanceChance" && f.Key != "OtherCivRandomAdvanceChance" {
				continue
			}
			if len(f.Values) != 1 || len(f.Fields) != 0 {
				return false, ErrNativeEconomyUnavailable
			}
			n, err := strconv.Atoi(f.Values[0])
			if err != nil || n < 0 || n > 100 {
				return false, ErrNativeEconomyUnavailable
			}
			chance = min(100, chance+n)
		}
	}
	if chance == 0 {
		return false, nil
	}
	if s.RetailRNG == nil || s.RetailRNG.Validate() != nil || s.RetailRNG.Calls == math.MaxUint64 {
		return false, ErrNativeEconomyUnavailable
	}
	return s.RetailRNG.Next(100) < chance, nil
}
