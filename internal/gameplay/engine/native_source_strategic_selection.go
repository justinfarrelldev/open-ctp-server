package engine

import (
	"context"
	"fmt"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Own Map inputs come from the Begin that scheduled this selector. Foreign
// weapons are detected lower bounds; no live force or city census is needed.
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
	cohort, err := nativeDiplomaticParticipantCohort(state, runtime)
	if err != nil {
		return result, err
	}
	frame := cursor.MapAnalysis
	if frame == nil || frame.Callback.PlayerRound != *cursor.SourceRound || frame.Callback.ParticipantInvocation != cursor.Invocation {
		return result, ErrNativeSourceTurnCallbacksUnavailable
	}
	row := nativeDiplomaticParticipantFor(&state, actor)
	if row == nil || row.PolicyCandidates == nil || row.PolicyCandidates.LastStrategicReset == nil || row.BeginCaches == nil || row.BeginCaches.MotivationEvaluation == nil {
		return result, ErrNativeSourceTurnCallbacksUnavailable
	}
	reset := *row.PolicyCandidates.LastStrategicReset
	if !nativeStrategicMapPrecedesReset(frame.Callback, reset) {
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
	result = retail.StrategicObservation{ViewerID: actor, Round: int64(*cursor.SourceRound), Personality: rules.OriginalStrategicPersonality(personality), Opponents: []retail.StrategicOpponent{}}
	result.Offense, result.Defense, result.Ranged = nativeStrategicDemandForCursor(cursor, reset)
	var incursions []retail.StrategicWarIncursion
	anyContact := false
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
		anyContact = anyContact || contact
		if contact && !barbarian {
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
	applyNativeStrategicMap(&result, frame, count != 0 || anyContact)
	return result, nil
}

// Both references have already passed their per-cursor identity and pin checks.
func nativeStrategicMapPrecedesReset(mapped, reset NativeSourceCallbackReference) bool {
	return mapped.EventKind == NativeSourceEventBeginTurn && mapped.Callback == NativeSourceCallbackMapAnalysis && reset.EventKind == mapped.EventKind && reset.Callback == NativeSourceCallbackNextStrategic && mapped.Actor == reset.Actor && mapped.EventSerial == reset.EventSerial && mapped.PlayerRound == reset.PlayerRound && mapped.FrameTurn == reset.FrameTurn && mapped.ParticipantInvocation == reset.ParticipantInvocation && mapped.FrameGeneration < reset.FrameGeneration
}

// NextStrategicState reads the completed Map, not a second, later census.
// Selection.Incomplete travels with the selected candidates when either
// numerical decision input is only an observer estimate.
func applyNativeStrategicMap(f *retail.StrategicObservation, frame *NativeParticipantMapAnalysis, foreignExposure bool) {
	f.OwnNuclearCount = copyMapValue(frame.OwnNuclearWeapons)
	f.AverageSettledContinentSize = copyMapValue(frame.AverageSettledContinentSize)
	f.SettledContinentSizeEstimate = copyMapValue(frame.ObservedSettledContinentSize)
	if foreignExposure {
		f.ThreatEstimate = copyMapValue(&frame.ObservedThreatEstimate)
	} else {
		f.MaximumThreat = new(int64)
	}
}

// BuildUnitList initializes all three strategic roles to inactive (-1). The
// first real Begin precedes the first AIFinishBegin. On later invocations
// missing history is unknown; do not synthesize a Governor Finish receipt.
func nativeStrategicDemandForCursor(cursor *NativeParticipantCursor, reset NativeSourceCallbackReference) (offense, defense, ranged *retail.StrategicUnitDemand) {
	if cursor.GovernorDemand != nil {
		return priorNativeStrategicDemand(cursor.GovernorDemand, reset)
	}
	if cursor.Invocation != 1 || cursor.SourceRound == nil || *cursor.SourceRound != 1 || cursor.Turn != cursor.Genesis.Turn || reset.ParticipantInvocation != 1 || reset.PlayerRound != 1 || reset.FrameTurn != cursor.Turn || reset.Actor != cursor.PlayerID || reset.EventActor != reset.Actor || reset.NativeIdentityHash != cursor.NativeIdentityHash || reset.EventKind != NativeSourceEventBeginTurn || reset.Callback != NativeSourceCallbackNextStrategic {
		return nil, nil, nil
	}
	inactive := retail.StrategicUnitDemand{Desired: -1, Maximum: -1}
	return copyMapValue(&inactive), copyMapValue(&inactive), copyMapValue(&inactive)
}

// The cursor already validated the retained writer. Join it only to the next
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
		previous.PlayerRound < 1 || int64(previous.PlayerRound)+1 != int64(reset.PlayerRound) ||
		reset.ParticipantInvocation < 2 || previous.ParticipantInvocation != reset.ParticipantInvocation-1 ||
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
	return validateNativeStrategicSelectionWithCatalog(state, row, validationCatalogForRuntime(runtime), cursor)
}

func validateNativeStrategicSelectionWithCatalog(state State, row NativeDiplomaticParticipant, catalog nativeValidationCatalog, cursor *NativeParticipantCursor) error {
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
	program, err := catalog.program()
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

func (s *nativeSourceResolutionSession) checkStrategicSelection(read callbackInputRead) error {
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing || (s.state.AIObservationTrace != nil && s.state.AIObservationTrace.nuclearExecution != nil) || !nativeSourcePlayerScriptsExclude(s.runtime, "NextStrategicState") {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if _, err := read.reference(s, NativeSourceCallbackStrategicDefense); err != nil {
		return err
	}
	return nil
}

func (s *nativeSourceResolutionSession) runStrategicSelectionEvent(read callbackInputRead) error {
	if err := s.checkStrategicSelection(read); err != nil {
		return err
	}
	before, err := captureGuardedWorld(*s.state, s.runtime)
	if err != nil {
		return err
	}
	trial, err := s.cloneTrial()
	if err != nil {
		return err
	}
	if err := s.applyStrategicSelection(trial); err != nil {
		return err
	}
	if err := s.check(); err != nil {
		return err
	}
	same, err := before.matches(*s.state, s.runtime)
	if err != nil {
		return err
	}
	if !same {
		return ErrNativeSourceFrameUnavailable
	}
	*s.state = *trial.state
	return nil
}

func (s *nativeSourceResolutionSession) applyStrategicSelection(trial *nativeSourceResolutionSession) error {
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
		candidate.Estimated = state.Estimated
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
	return nil
}

// Only after uninterrupted ComputeMotivations. Entry publishes independently
// of selection. Renew the turn and diplomatic envelopes written by the first
// event; detach the strategy writer (two cursor field replacements) so a
// late selection failure retains exactly the entered but unexecuted frontier.
func (trial *nativeSourceResolutionSession) continueStrategicSelection() error {
	if err := trial.beginPrivateWriterSuccessor(); err != nil {
		return err
	}
	if err := trial.checkStrategicSelection(trial.callbackReaderAfterTurnAdmission(true)); err != nil {
		return err
	}
	candidate := *trial.state
	step := *trial
	step.state = &candidate
	if err := step.renewOwnedSourceTurn(); err != nil {
		return err
	}
	if err := step.renewOwnedDiplomacy(); err != nil {
		return err
	}
	candidate.Nations = append([]Nation(nil), candidate.Nations...)
	player, _ := playerByIDValue(candidate, trial.actor)
	nation := nationForID(&candidate, player.NationID)
	if nation == nil || nation.NativeParticipant == nil {
		return ErrNativeSourceFrameUnavailable
	}
	cursor := *nation.NativeParticipant
	nation.NativeParticipant = &cursor
	if err := trial.applyStrategicSelection(&step); err != nil {
		return err
	}
	*trial.state = candidate
	return nil
}
