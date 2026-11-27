package engine

import (
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const nativePlayerTurnFlagsVersion = "ctp2-source-player-turn-flags-v1"

// Actual Player fields. Nil old history is unknown, never inferred from server
// Ready, Phase, current rosters or the absence of a turn-end receipt.
type NativePlayerTurnFlags struct {
	Version          string                         `json:"version"`
	IsTurnOver       bool                           `json:"is_turn_over"`
	EndTurnSoon      bool                           `json:"end_turn_soon"`
	TerrainPollution bool                           `json:"terrain_pollution"`
	LastBegin        *NativeSourceCallbackReference `json:"last_begin,omitempty"`
	LastEnd          *NativeSourceCallbackReference `json:"last_end,omitempty"`
}

func (p *NativePlayerTurnFlags) UnmarshalJSON(raw []byte) error {
	type plain NativePlayerTurnFlags
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	if next.Version != nativePlayerTurnFlagsVersion {
		return fmt.Errorf("unknown source player turn flags")
	}
	*p = NativePlayerTurnFlags(next)
	return nil
}

func cloneNativePlayerTurnFlags(p *NativePlayerTurnFlags) *NativePlayerTurnFlags {
	if p == nil {
		return nil
	}
	next := *p
	next.LastBegin = copyMapValue(p.LastBegin)
	next.LastEnd = copyMapValue(p.LastEnd)
	return &next
}

func validateNativePlayerTurnFlags(state State, actor string, p *NativePlayerTurnFlags, runtime *rules.RuntimeRules) error {
	read := participantValidationRead{state: &state, runtime: runtime}
	return read.validateNativePlayerTurnFlags(actor, p)
}

func (read *participantValidationRead) validateNativePlayerTurnFlags(actor string, p *NativePlayerTurnFlags) error {
	state, runtime := *read.state, read.runtime
	if p == nil {
		return nil
	}
	if p.Version != nativePlayerTurnFlagsVersion || runtime == nil || runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || runtime.NativeController == nil {
		return fmt.Errorf("unselected source player turn flags")
	}
	if p.LastBegin == nil && p.LastEnd == nil {
		if p.IsTurnOver || p.EndTurnSoon || p.TerrainPollution {
			return fmt.Errorf("source constructor turn flags changed without callbacks")
		}
		return nil
	}
	cursor, err := read.cursor(actor)
	if err != nil || cursor == nil {
		return ErrNativeSourceFrameUnavailable
	}
	for _, item := range []struct {
		ref      *NativeSourceCallbackReference
		event    NativeSourceEventKind
		callback NativeSourceCallbackKind
	}{
		{p.LastBegin, NativeSourceEventBeginTurn, NativeSourceCallbackPlayerBegin},
		{p.LastEnd, NativeSourceEventEndTurn, NativeSourceCallbackPlayerEnd},
	} {
		if item.ref == nil {
			continue
		}
		r := *item.ref
		if state.NativeSourceTurn == nil || state.NativeSourceTurn.Events == nil || cursor.SourceRound == nil || r.Version != rules.NativeSourceEventsVersion || r.RulesHash != state.Rules.ContentHash || r.ProgramHash != runtime.NativeController.CatalogHash || r.NativeIdentityHash != cursor.NativeIdentityHash || r.Actor != actor || r.EventActor != actor || r.EventKind != item.event || r.Callback != item.callback || r.CallbackOrdinal != 0 || r.MatchCycle != 0 || r.SubjectID != "" || r.FrameStage != NativeSourceStageCallback || r.PlayerRound < 1 || r.PlayerRound > *cursor.SourceRound || r.FrameTurn < cursor.Genesis.Turn || r.FrameTurn > state.Phase.Turn || r.EventSerial == 0 || r.EventSerial >= state.NativeSourceTurn.Events.NextSerial || r.FrameGeneration == 0 || r.FrameGeneration > state.NativeSourceTurn.Generation || r.ParticipantInvocation == 0 || r.ParticipantInvocation > cursor.Invocation {
			return fmt.Errorf("source player turn flags lost actual callback binding")
		}
	}
	if p.LastBegin == nil || p.IsTurnOver != (p.LastEnd != nil && p.LastEnd.EventSerial > p.LastBegin.EventSerial) {
		return fmt.Errorf("source turn flags disagree with actual begin/end order")
	}
	return nil
}

func beginNativePlayerTurnFlags(state *State, ref NativeSourceCallbackReference) error {
	n := nationForID(state, nationForPlayer(*state, ref.Actor))
	if n == nil || n.NativeEconomy == nil || n.NativeEconomy.TurnFlags == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if err := ValidateNativeSourceCallbackReference(*state, ref, NativeSourceCallbackPlayerBegin, ref.Actor); err != nil {
		return err
	}
	p := cloneNativePlayerTurnFlags(n.NativeEconomy.TurnFlags)
	if p.LastBegin != nil && (p.LastEnd == nil || p.LastEnd.EventSerial <= p.LastBegin.EventSerial || p.LastBegin.PlayerRound >= ref.PlayerRound) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	p.IsTurnOver, p.EndTurnSoon = false, false
	p.LastBegin = &ref
	n.NativeEconomy = cloneNativeNationEconomy(n.NativeEconomy)
	n.NativeEconomy.TurnFlags = p
	return nil
}
