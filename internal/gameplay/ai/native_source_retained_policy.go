package ai

import (
	"fmt"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Recompute from the ONE owned canonical candidate/selection history. Later
// source callbacks must not be permanently pinned to the constructor strategy;
// neither private strategic memory nor a supplied composition is authority.
func validateOwnedNativeRetainedPolicy(in ControllerInput, program *rules.OriginalAIProgram, initial rules.OriginalAIRetainedStrategy) error {
	cursor := in.Projection.OwnNativeParticipant
	if cursor.RetainedStrategySelection == nil && reflect.DeepEqual(cursor.CurrentStrategy, initial) {
		return nil
	}
	row := in.Projection.OwnNativeDiplomaticParticipant
	current := in.SourceCallback
	if in.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || row == nil || row.PlayerID != cursor.PlayerID || row.NativeIdentityHash != cursor.NativeIdentityHash || row.PolicyCandidates == nil || current == nil || cursor.SourceRound == nil {
		return fmt.Errorf("native retained policy lacks owned source selection")
	}
	p := row.PolicyCandidates
	selected, reset := p.LastStrategicSelection, p.LastStrategicReset
	candidates := p.Strategic
	retained := cursor.RetainedStrategySelection != nil
	if saved := cursor.RetainedStrategySelection; saved != nil {
		selected, reset = &saved.Selection, &saved.Reset
		candidates = saved.Candidates
	}
	if selected == nil || reset == nil || candidates == nil || len(candidates) > 10 {
		return fmt.Errorf("native retained policy selection missing")
	}
	for _, ref := range []*engine.NativeSourceCallbackReference{selected, reset} {
		clockMatches := ref.PlayerRound == *cursor.SourceRound && ref.ParticipantInvocation == cursor.Invocation && ref.FrameTurn == in.Projection.Turn
		if retained {
			clockMatches = ref.PlayerRound >= 1 && ref.PlayerRound <= *cursor.SourceRound && ref.ParticipantInvocation >= 1 && ref.ParticipantInvocation <= cursor.Invocation && ref.FrameTurn >= cursor.Genesis.Turn && ref.FrameTurn <= in.Projection.Turn && ref.ParticipantInvocation == uint64(ref.FrameTurn-cursor.Genesis.Turn)+1
		}
		if ref.Version != rules.NativeSourceEventsVersion || ref.Actor != cursor.PlayerID || ref.EventActor != cursor.PlayerID || ref.RulesHash != in.RulesHash || ref.ProgramHash != in.CatalogHash || ref.NativeIdentityHash != cursor.NativeIdentityHash || ref.FrameStage != engine.NativeSourceStageCallback || !clockMatches || ref.MatchCycle != 0 || ref.SubjectID != "" || ref.EventSerial == 0 || ref.EventSerial >= current.EventSerial || ref.FrameGeneration == 0 || ref.FrameGeneration >= current.FrameGeneration {
			return fmt.Errorf("native retained policy selection clock/pins changed")
		}
	}
	if selected.EventKind != engine.NativeSourceEventNextStrategicState || selected.Callback != engine.NativeSourceCallbackSelectStrategicState || reset.EventKind != engine.NativeSourceEventBeginTurn || reset.Callback != engine.NativeSourceCallbackNextStrategic || selected.EventSerial <= reset.EventSerial || selected.FrameGeneration <= reset.FrameGeneration || selected.PlayerRound != reset.PlayerRound || selected.ParticipantInvocation != reset.ParticipantInvocation || selected.FrameTurn != reset.FrameTurn {
		return fmt.Errorf("native retained policy selection order changed")
	}
	switch current.Callback {
	case engine.NativeSourceCallbackGovernment, engine.NativeSourceCallbackPublicWorks, engine.NativeSourceCallbackScience, engine.NativeSourceCallbackResearch:
		if selected.ParticipantInvocation >= cursor.Invocation || selected.PlayerRound >= *cursor.SourceRound {
			return fmt.Errorf("early country work requires a prior strategy selection")
		}
	}
	overlays := []string{}
	for i, candidate := range candidates {
		id, known := program.RecordIDAtOrdinal("Strategy", int(candidate.DBIndex))
		if !known || candidate.SpyStringID != -1 || candidate.AdviceStringID != -1 || candidate.NewsStringID != -1 || i > 0 && candidates[i-1].Priority > candidate.Priority {
			return fmt.Errorf("invalid owned source strategic candidate")
		}
		overlays = append(overlays, id)
	}
	expected, err := program.AdvanceRetainedStrategyIdentity(initial, overlays)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(expected, cursor.CurrentStrategy) {
		return fmt.Errorf("native retained policy differs from actual source selection")
	}
	return nil
}
