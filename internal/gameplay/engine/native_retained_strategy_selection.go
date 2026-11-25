package engine

import (
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func validateNativeSourcePolicyScheduleReference(state State, row NativeDiplomaticParticipant, cursor *NativeParticipantCursor, ref NativeSourceCallbackReference, kind NativeSourceCallbackKind) error {
	ordinal, known := nativeSourceCallbackOrdinal(ref.EventKind, ref.Callback)
	if ref.SubjectID != "" || ref.Version != rules.NativeSourceEventsVersion || ref.EventKind != NativeSourceEventBeginTurn || ref.Callback != kind || !known || ref.CallbackOrdinal != ordinal || ref.Actor != row.PlayerID || ref.EventActor != row.PlayerID || ref.NativeIdentityHash != row.NativeIdentityHash || ref.RulesHash != state.Rules.ContentHash || state.NativeDiplomacy == nil || ref.ProgramHash != state.NativeDiplomacy.CatalogHash {
		return fmt.Errorf("unbound source policy scheduling namespace")
	}
	if cursor == nil || cursor.SourceRound == nil || ref.FrameStage != NativeSourceStageCallback || ref.MatchCycle != 0 || ref.PlayerRound < 0 || ref.PlayerRound > *cursor.SourceRound || ref.ParticipantInvocation == 0 || ref.ParticipantInvocation > cursor.Invocation || ref.FrameTurn < row.BirthTurn || ref.FrameTurn > state.Phase.Turn || state.NativeSourceTurn == nil || state.NativeSourceTurn.Events == nil || ref.FrameGeneration == 0 || ref.FrameGeneration > state.NativeSourceTurn.Generation || ref.EventSerial == 0 || ref.EventSerial >= state.NativeSourceTurn.Events.NextSerial {
		return fmt.Errorf("unbound source policy scheduling frontier")
	}
	return nil
}

// Current strategy survives the next Begin's candidate-list clear. Its actual
// producer receipt therefore cannot live ONLY in that transient candidate list.
// Nil old history is not rebuilt from the current strategy or current census.
type NativeRetainedStrategySelection struct {
	Reset      NativeSourceCallbackReference `json:"reset"`
	Selection  NativeSourceCallbackReference `json:"selection"`
	Candidates []NativeDiplomaticAIState     `json:"candidates"`
}

func (p *NativeRetainedStrategySelection) UnmarshalJSON(raw []byte) error {
	type plain NativeRetainedStrategySelection
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	if next.Candidates == nil || next.Reset.Callback != NativeSourceCallbackNextStrategic || next.Selection.Callback != NativeSourceCallbackSelectStrategicState || next.Reset.EventSerial == 0 || next.Selection.EventSerial == 0 {
		return ErrNativeSourceFrameUnavailable
	}
	*p = NativeRetainedStrategySelection(next)
	return nil
}
func cloneNativeRetainedStrategySelection(p *NativeRetainedStrategySelection) *NativeRetainedStrategySelection {
	if p == nil {
		return nil
	}
	next := *p
	next.Candidates = append([]NativeDiplomaticAIState{}, p.Candidates...)
	return &next
}
