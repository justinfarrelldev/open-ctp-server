package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Player.m_sent_requests_this_turn is a sint32 array over ALL source slots,
// including self/0/absent slots. It counts LEGACY DiplomaticRequestPool::Create,
// not modern Diplomat::ExecuteNewProposal/GEV_NewProposal. Nil old history is
// unknown; neither a read nor a modern proposal initializes/increments it.
type NativeDiplomaticPlayerRequests struct {
	Sent      [rules.OriginalMaxPlayers]int32 `json:"sent"`
	LastReset *NativeSourceCallbackReference  `json:"last_reset,omitempty"`
}

func (p *NativeDiplomaticPlayerRequests) UnmarshalJSON(raw []byte) error {
	type plain NativeDiplomaticPlayerRequests
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	var slots []json.RawMessage
	if err := json.Unmarshal(fields["sent"], &slots); err != nil {
		return err
	}
	if len(slots) != rules.OriginalMaxPlayers {
		return fmt.Errorf("player requests require exact source32 slots")
	}
	for n, slot := range slots {
		var value *int32
		if err := json.Unmarshal(slot, &value); err != nil || value == nil || *value < 0 {
			return fmt.Errorf("invalid source request count at slot%d", n)
		}
	}
	*p = NativeDiplomaticPlayerRequests(next)
	return nil
}

func cloneNativeDiplomaticPlayerRequests(p *NativeDiplomaticPlayerRequests) *NativeDiplomaticPlayerRequests {
	if p == nil {
		return nil
	}
	next := *p
	next.LastReset = copyMapValue(p.LastReset)
	return &next
}

func validateNativeDiplomaticPlayerRequests(s State, row NativeDiplomaticParticipant, admitted ...*rules.RuntimeRules) error {
	p := row.PlayerRequests
	if p == nil {
		return nil
	}
	for _, count := range p.Sent {
		if count < 0 {
			return fmt.Errorf("negative source diplomatic request count")
		}
	}
	if ref := p.LastReset; ref != nil {
		if s.NativeSourceTurn == nil || s.NativeSourceTurn.Events == nil || ref.EventSerial >= s.NativeSourceTurn.Events.NextSerial || ref.MatchCycle != 0 {
			return fmt.Errorf("impossible diplomatic request reset frontier")
		}
		runtime, err := nativeValidationRuntime(s, admitted)
		if err != nil {
			return err
		}
		cursor, err := nativeParticipantCursorFor(s, row.PlayerID, runtime)
		if err != nil {
			return err
		}
		if cursor == nil || cursor.SourceRound == nil || ref.Version != rules.NativeSourceEventsVersion || ref.Callback != NativeSourceCallbackPlayerBegin || ref.EventKind != NativeSourceEventBeginTurn || ref.Actor != row.PlayerID || ref.EventActor != row.PlayerID || ref.RulesHash != s.Rules.ContentHash || ref.NativeIdentityHash != row.NativeIdentityHash || ref.ProgramHash != s.NativeDiplomacy.CatalogHash || ref.FrameStage != NativeSourceStageCallback || ref.FrameGeneration == 0 || s.NativeSourceTurn == nil || ref.FrameGeneration > s.NativeSourceTurn.Generation || ref.EventSerial == 0 || ref.CallbackOrdinal != 0 || ref.PlayerRound < 0 || ref.PlayerRound > *cursor.SourceRound || ref.FrameTurn < row.BirthTurn || ref.FrameTurn > s.Phase.Turn || ref.ParticipantInvocation == 0 || ref.ParticipantInvocation > cursor.Invocation {
			return fmt.Errorf("unbound diplomatic request reset receipt")
		}
	}
	return nil
}

// ResetNativeDiplomaticPlayerRequests is only Player::BeginTurn's own array
// reset, before CtpAi. It neither completes the callback nor runs robot choices.
// An already applied reference is rejected, never replay-cleared after a send.
func ResetNativeDiplomaticPlayerRequests(ctx context.Context, s *State, ref NativeSourceCallbackReference) error {
	if ctx == nil || s == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := ValidateNativeSourceCallbackReference(*s, ref, NativeSourceCallbackPlayerBegin, ref.Actor); err != nil {
		return err
	}
	clock, err := CurrentNativeSourceClock(*s)
	if err != nil {
		return err
	}
	if err := ValidateNativeSourceClock(*s, clock, NativeSourceCallbackPlayerBegin, ref.Actor); err != nil {
		return err
	}
	if err := validateNativeDiplomaticParticipants(*s); err != nil {
		return err
	}
	row := nativeDiplomaticParticipantFor(s, ref.Actor)
	if row == nil || row.PlayerRequests == nil {
		return ErrNativeDiplomaticParticipantUnavailable
	}
	if row.PlayerRequests.LastReset != nil && reflect.DeepEqual(*row.PlayerRequests.LastReset, ref) {
		return fmt.Errorf("diplomatic player requests already reset for this callback")
	}
	candidate := cloneNativeDiplomacyState(s.NativeDiplomacy)
	for n := range candidate.Actors {
		if candidate.Actors[n].PlayerID == ref.Actor {
			copy := ref
			candidate.Actors[n].PlayerRequests = &NativeDiplomaticPlayerRequests{LastReset: &copy}
			break
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	s.NativeDiplomacy = candidate
	return nil
}

// OwnNativeDiplomaticPlayerRequests returns an owned value; nil means unknown,
// never source zero. The retained reference is data, not callback permission.
func OwnNativeDiplomaticPlayerRequests(s State, actor string) (*NativeDiplomaticPlayerRequests, error) {
	row, err := OwnNativeDiplomaticParticipant(s, actor)
	if err != nil {
		return nil, err
	}
	if row == nil || row.PlayerRequests == nil {
		return nil, ErrNativeDiplomaticParticipantUnavailable
	}
	return cloneNativeDiplomaticPlayerRequests(row.PlayerRequests), nil
}
