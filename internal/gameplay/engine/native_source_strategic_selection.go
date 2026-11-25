package engine

import (
	"bytes"
	"context"
	"fmt"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Positive owned cities/arsenal use the actual current own Map result. Unknown
// settled-continent observations remain unknown. Foreign identities/contact/war membership
// come from the complete own diplomatic roster; observed foreign weapons are
// lower bounds, never complete arsenals.
func nativeSourceStrategicObservation(ctx context.Context, state State, actor string, runtime *rules.RuntimeRules) (retail.StrategicObservation, error) {
	var result retail.StrategicObservation
	if ctx == nil {
		return result, ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	cursor, err := nativeParticipantCursorFor(state, actor, runtime)
	if err != nil {
		return result, err
	}
	if cursor == nil || cursor.SourceRound == nil || *cursor.SourceRound < 1 {
		return result, ErrNativeSourceFrameUnavailable
	}
	cities, err := SourceActorCityRoster(state, actor)
	if err != nil {
		return result, err
	}
	units, err := SourceActorUnitRoster(state, actor)
	if err != nil {
		return result, err
	}
	cohort, err := nativeDiplomaticParticipantCohort(state)
	if err != nil {
		return result, err
	}
	if len(cities) != 0 && (cursor.MapAnalysis == nil || cursor.MapAnalysis.Callback.PlayerRound != *cursor.SourceRound || cursor.MapAnalysis.OwnCityCount == nil || *cursor.MapAnalysis.OwnCityCount != int64(len(cities))) {
		return result, ErrNativeSourceTurnCallbacksUnavailable
	}
	if err := nativeSourcePreMapRosterInputs(state, actor, runtime); err != nil {
		return result, err
	}
	ownNukes := int64(0)
	if len(units) > 0 {
		if cursor.MapAnalysis == nil || cursor.MapAnalysis.Callback.PlayerRound != *cursor.SourceRound || cursor.MapAnalysis.OwnNuclearWeapons == nil {
			return result, ErrNativeSourceTurnCallbacksUnavailable
		}
		ownNukes = *cursor.MapAnalysis.OwnNuclearWeapons
	}
	row := nativeDiplomaticParticipantFor(&state, actor)
	if row == nil || row.PolicyCandidates == nil || row.PolicyCandidates.LastStrategicReset == nil || row.BeginCaches == nil || row.BeginCaches.MotivationEvaluation == nil {
		return result, ErrNativeSourceTurnCallbacksUnavailable
	}
	player, _ := playerByIDValue(state, actor)
	nation := nationForID(&state, player.NationID)
	program, err := runtime.NativeController.Program()
	if err != nil {
		return result, err
	}
	personality, known := program.Record("Personality", nation.NativeIdentity.PersonalityID)
	if !known {
		return result, ErrNativeSourceFrameUnavailable
	}
	zero := int64(0)
	result = retail.StrategicObservation{ViewerID: actor, Round: int64(*cursor.SourceRound), Personality: rules.OriginalStrategicPersonality(personality), OwnNuclearCount: &ownNukes, Opponents: []retail.StrategicOpponent{}, AverageSettledContinentSize: &zero}
	if len(cities) > 0 {
		result.AverageSettledContinentSize = copyMapValue(cursor.MapAnalysis.AverageSettledContinentSize)
	}
	result.Offense, result.Defense, result.Ranged = priorNativeStrategicDemand(cursor.GovernorDemand, *row.PolicyCandidates.LastStrategicReset)
	var incursions []retail.StrategicWarIncursion
	eligibleContact := false
	for _, other := range cohort {
		if other.ID == actor {
			continue
		}
		contact, err := nativeSourceHasContactWith(ctx, state, actor, other.ID, runtime)
		if err != nil {
			return retail.StrategicObservation{}, err
		}
		barbarian := *other.NativeIndex == 0
		opponent := retail.StrategicOpponent{PlayerID: other.ID, Contact: contact, Barbarian: barbarian}
		if contact && !barbarian {
			eligibleContact = true
			opponent.NuclearCount = nativeStrategicObservedArsenal(cursor.MapAnalysis, *cursor.SourceRound, other.ID)
		}
		result.Opponents = append(result.Opponents, opponent)
		if !barbarian && playersAtWar(state, actor, other.ID) {
			fact := retail.StrategicWarIncursion{PlayerID: other.ID}
			if peer := diplomacy.ParticipantPeerFor(&row.Core, other.ID); peer != nil {
				fact.LastRound = peer.LastIncursion
			}
			incursions = append(incursions, fact)
		}
	}
	count, err := nativeSourceOwnAtWarCount(ctx, state, actor, runtime)
	if err != nil {
		return retail.StrategicObservation{}, err
	}
	result.AtWarCount = count
	if count > 0 {
		result.RecentWarIncursion, err = nativeStrategicIncursion(result.Round, incursions)
		if err != nil {
			return retail.StrategicObservation{}, err
		}
	}
	// A complete own cohort with no eligible contact/war proves no
	// qualifying enemy contribution, independent of hidden world contents.
	// Otherwise don't replace the missing maximum with observed strength.
	if count == 0 && !eligibleContact {
		result.MaximumThreat = &zero
	}
	return result, nil
}

// The cursor already validated the retained writer. Join it only to a later
// strategic reset of the same participant and immutable catalog; current and
// missing demand cannot stand in for a completed previous finish callback.
func priorNativeStrategicDemand(demand *NativeGovernorDemandState, reset NativeSourceCallbackReference) (offense, defense, ranged *retail.StrategicUnitDemand) {
	if demand == nil {
		return nil, nil, nil
	}
	previous := demand.Callback
	if previous.Callback != NativeSourceCallbackAIFinishBegin || previous.EventKind != NativeSourceEventAIFinishBegin ||
		previous.Actor != reset.Actor || previous.EventActor != reset.Actor || previous.NativeIdentityHash != reset.NativeIdentityHash ||
		previous.RulesHash != reset.RulesHash || previous.ProgramHash != reset.ProgramHash ||
		previous.PlayerRound < 1 || previous.PlayerRound >= reset.PlayerRound || previous.ParticipantInvocation >= reset.ParticipantInvocation ||
		previous.FrameGeneration >= reset.FrameGeneration || previous.EventSerial >= reset.EventSerial {
		return nil, nil, nil
	}
	role := func(key retail.UnitRole) *retail.StrategicUnitDemand {
		value := demand.Demand.Roles[key]
		return &retail.StrategicUnitDemand{BestAvailable: value.BestID != "", Desired: value.Desired, Maximum: value.Maximum}
	}
	return role(retail.RoleOffense), role(retail.RoleDefense), role(retail.RoleRanged)
}

func nativeStrategicObservedArsenal(frame *NativeParticipantMapAnalysis, round int32, peer string) *int64 {
	if frame == nil || frame.Callback.PlayerRound != round {
		return nil
	}
	for _, total := range frame.PeerTotals {
		if total.PlayerID == peer {
			return copyMapValue(total.ObservedNuclearWeapons)
		}
	}
	return nil
}

func nativeStrategicIncursion(round int64, facts []retail.StrategicWarIncursion) (*bool, error) {
	observed, err := retail.ObserveStrategicWarIncursions(round, facts)
	if err != nil || !observed.Known {
		return nil, err
	}
	return &observed.Recent, nil
}

func validateNativeStrategicSelection(state State, row NativeDiplomaticParticipant, runtime *rules.RuntimeRules, cursor *NativeParticipantCursor) error {
	p := row.PolicyCandidates
	ref := p.LastStrategicSelection
	if ref == nil {
		return nil
	}
	if p.LastStrategicReset == nil || p.Strategic == nil || len(p.Strategic) > 10 {
		return fmt.Errorf("invalid source strategic selection")
	}
	ordinal, known := nativeSourceCallbackOrdinal(ref.EventKind, ref.Callback)
	if !known || ref.CallbackOrdinal != ordinal || ref.EventKind != NativeSourceEventNextStrategicState || ref.Callback != NativeSourceCallbackSelectStrategicState || ref.Version != rules.NativeSourceEventsVersion || ref.Actor != row.PlayerID || ref.EventActor != row.PlayerID || ref.NativeIdentityHash != row.NativeIdentityHash || ref.RulesHash != state.Rules.ContentHash || ref.ProgramHash != state.NativeDiplomacy.CatalogHash || ref.FrameStage != NativeSourceStageCallback || ref.MatchCycle != 0 {
		return fmt.Errorf("unbound strategic selection")
	}
	reset := p.LastStrategicReset
	if ref.PlayerRound != reset.PlayerRound || ref.PlayerRound < 1 || ref.PlayerRound > *cursor.SourceRound || ref.ParticipantInvocation != reset.ParticipantInvocation || ref.FrameTurn != reset.FrameTurn || ref.FrameTurn > state.Phase.Turn || ref.FrameGeneration <= reset.FrameGeneration || ref.FrameGeneration > state.NativeSourceTurn.Generation || ref.EventSerial <= reset.EventSerial || ref.EventSerial >= state.NativeSourceTurn.Events.NextSerial {
		return fmt.Errorf("rebound strategic selection clock")
	}
	program, err := runtime.NativeController.Program()
	if err != nil {
		return err
	}
	overlays := []string{}
	for i, candidate := range p.Strategic {
		// Static identity only: retain every current source/clock/composition
		// check without copying the complete Strategy DB for each cursor read.
		id, known := program.RecordIDAtOrdinal("Strategy", int(candidate.DBIndex))
		if !known || candidate.SpyStringID != -1 || candidate.AdviceStringID != -1 || candidate.NewsStringID != -1 || i > 0 && p.Strategic[i-1].Priority > candidate.Priority {
			return fmt.Errorf("invalid source strategic candidate")
		}
		overlays = append(overlays, id)
	}
	player, _ := playerByIDValue(state, row.PlayerID)
	nation := nationForID(&state, player.NationID)
	base, err := program.InitialStrategicPolicy(nation.NativeIdentity.PersonalityID)
	if err != nil {
		return err
	}
	expected, err := program.AdvanceRetainedStrategyIdentity(base, overlays)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(expected, cursor.CurrentStrategy) {
		return fmt.Errorf("strategic selection lost source base/overlay composition")
	}
	return nil
}

func (s *nativeSourceResolutionSession) runStrategicSelectionEvent() error {
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing || (s.state.AIObservationTrace != nil && s.state.AIObservationTrace.nuclearExecution != nil) || !nativeSourcePlayerScriptsExclude(s.runtime, "NextStrategicState") {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	first, err := CurrentNativeSourceCallbackReference(*s.state, s.actor, NativeSourceCallbackStrategicDefense)
	if err != nil {
		return err
	}
	if err := ValidateNativeSourceCallbackReference(*s.state, first, first.Callback, s.actor); err != nil {
		return err
	}
	before, err := nativeWorldRuntimeSnapshot(*s.state, s.runtime)
	if err != nil {
		return err
	}
	trial, err := s.cloneTrial()
	if err != nil {
		return err
	}
	input, err := nativeSourceStrategicObservation(s.ctx, *trial.state, s.actor, s.runtime)
	if err != nil {
		return err
	}
	selection, err := retail.SelectStrategicStates(s.ctx, input)
	if err != nil {
		return err
	}
	program, err := s.runtime.NativeController.Program()
	if err != nil {
		return err
	}
	candidates := []NativeDiplomaticAIState{}
	overlays := []string{}
	for _, state := range selection.States {
		record, known := program.Record("Strategy", state.Strategy)
		if !known {
			return fmt.Errorf("source strategic candidate unavailable: %s", state.Strategy)
		}
		candidate := *badNativeDiplomaticAIState()
		candidate.Priority = int32(state.Priority)
		candidate.DBIndex = int32(record.Ordinal)
		candidates = append(candidates, candidate)
		overlays = append(overlays, state.Strategy)
	}
	// InitSState PRE runs last: SetStrategy REPLACES at the root (Diplomat.cpp
	// 3741), then PRIMARY merges this turn's candidates. Never accumulate stale
	// previous-turn overlays through the general MergeStrategy helper.
	base, err := program.NewRetainedStrategy(selection.Base)
	if err != nil {
		return err
	}
	composition, err := program.AdvanceRetainedStrategyIdentity(base, overlays)
	if err != nil {
		return err
	}
	for _, callback := range []NativeSourceCallbackKind{NativeSourceCallbackStrategicExploration, NativeSourceCallbackStrategicExpansion, NativeSourceCallbackStrategicIsland, NativeSourceCallbackStrategicOpening, NativeSourceCallbackStrategicNuclearStrike, NativeSourceCallbackStrategicNuclearReadiness, NativeSourceCallbackStrategicSiege, NativeSourceCallbackStrategicBuildup, NativeSourceCallbackStrategicAttack, NativeSourceCallbackStrategicInit, NativeSourceCallbackSelectStrategicState} {
		if err := s.ctx.Err(); err != nil {
			return err
		}
		if err := enterNativeSourceCallback(trial.state, callback); err != nil {
			return err
		}
	}
	ref, err := CurrentNativeSourceCallbackReference(*trial.state, s.actor, NativeSourceCallbackSelectStrategicState)
	if err != nil {
		return err
	}
	row := nativeDiplomaticParticipantFor(trial.state, s.actor)
	if row.PolicyCandidates.LastStrategicSelection != nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	row.PolicyCandidates.Strategic = candidates
	row.PolicyCandidates.LastStrategicSelection = &ref
	row.PolicyCandidates.StrategicIncomplete = selection.Incomplete
	player, _ := playerByIDValue(*trial.state, s.actor)
	cursor := nationForID(trial.state, player.NationID).NativeParticipant
	cursor.CurrentStrategy = composition
	cursor.RetainedStrategySelection = &NativeRetainedStrategySelection{Reset: *row.PolicyCandidates.LastStrategicReset, Selection: ref, Candidates: append([]NativeDiplomaticAIState{}, candidates...)}
	if err := trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err := validateNativeDiplomaticParticipants(*trial.state); err != nil {
		return err
	}
	if err := s.check(); err != nil {
		return err
	}
	after, err := nativeWorldRuntimeSnapshot(*s.state, s.runtime)
	if err != nil {
		return err
	}
	if !bytes.Equal(before, after) {
		return ErrNativeSourceFrameUnavailable
	}
	*s.state = *trial.state
	return nil
}
