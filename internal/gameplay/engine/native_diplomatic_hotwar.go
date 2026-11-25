package engine

import (
	"encoding/json"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const nativeDiplomaticHotwarVersion = "ctp2-source-hotwar-history-v1"

// Foreigner::m_hotwarAttackedMe is history, not a callback-owned numeric Core
// cache. Every source slot starts at -1 during genuine Diplomat construction.
// A missing compartment/slot remains unknown. Signed16 date narrowing is not
// copied; positive dates require the actual global NewTurnCount reader.
type NativeDiplomaticHotwarHistory struct {
	Version string                           `json:"version"`
	Attacks [rules.OriginalMaxPlayers]*int32 `json:"attacks"`
}

func newNativeDiplomaticHotwarHistory() *NativeDiplomaticHotwarHistory {
	p := &NativeDiplomaticHotwarHistory{Version: nativeDiplomaticHotwarVersion}
	for i := range p.Attacks {
		never := int32(-1)
		p.Attacks[i] = &never
	}
	return p
}

func cloneNativeDiplomaticHotwarHistory(p *NativeDiplomaticHotwarHistory) *NativeDiplomaticHotwarHistory {
	if p == nil {
		return nil
	}
	next := *p
	for i := range next.Attacks {
		next.Attacks[i] = copyMapValue(p.Attacks[i])
	}
	return &next
}

func (p *NativeDiplomaticHotwarHistory) UnmarshalJSON(raw []byte) error {
	type plain NativeDiplomaticHotwarHistory
	var next plain
	if len(raw) > 8<<10 {
		return fmt.Errorf("source hotwar history exceeds bound")
	}
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	var slots []json.RawMessage
	if err := json.Unmarshal(fields["attacks"], &slots); err != nil || len(slots) != rules.OriginalMaxPlayers {
		return fmt.Errorf("source hotwar history requires32 slots")
	}
	if err := validateNativeDiplomaticHotwarValues((*NativeDiplomaticHotwarHistory)(&next)); err != nil {
		return err
	}
	*p = NativeDiplomaticHotwarHistory(next)
	return nil
}

func validateNativeDiplomaticHotwarValues(p *NativeDiplomaticHotwarHistory) error {
	if p == nil {
		return nil
	}
	if p.Version != nativeDiplomaticHotwarVersion {
		return fmt.Errorf("unsupported source hotwar history")
	}
	for _, round := range p.Attacks {
		if round != nil && *round < -1 {
			return fmt.Errorf("invalid source hotwar attack date")
		}
	}
	return nil
}

// The accepted hostile body identifies the victim and attacker. Without a
// selected source date, only that victim's incoming date becomes unknown.
func observeNativeHotwarAttack(s *State, victim, attacker string) {
	row := nativeDiplomaticParticipantFor(s, victim)
	if s.NativeSourcePreflight || row == nil || row.Hotwar == nil {
		return
	}
	target, ok := playerByIDValue(*s, victim)
	if !ok || target.NativeIndex == nil || *target.NativeIndex <= 0 {
		return
	}
	p, ok := playerByIDValue(*s, attacker)
	if !ok || p.NativeIndex == nil || *p.NativeIndex <= 0 || *p.NativeIndex >= len(row.Hotwar.Attacks) {
		return
	}
	var stamp *int32
	if r, err := runtimeRulesForState(*s); err == nil {
		if round, known := nativeDiplomaticOutcomeRound(*s, r); known {
			stamp = &round
		}
	}
	row.Hotwar.Attacks[*p.NativeIndex] = stamp
}

// Literal9999 for retained source -1 is independent of the current clock.
// Dated attacks use the selected GLOBAL source actor, not the victim's local
// turn, the server logical year, a combat census, or an observer estimate.
func nativeSourceLastHotwarAttackAge(state State, row NativeDiplomaticParticipant, other string) *int64 {
	player, known := playerByIDValue(state, other)
	if row.Hotwar == nil || row.Hotwar.Version != nativeDiplomaticHotwarVersion || !known || player.NativeIndex == nil || *player.NativeIndex < 0 || *player.NativeIndex >= len(row.Hotwar.Attacks) {
		return nil
	}
	stamp := row.Hotwar.Attacks[*player.NativeIndex]
	if stamp == nil {
		return nil
	}
	if *stamp == -1 {
		age := int64(9999)
		return &age
	}
	source := state.NativeSourceTurn
	if source == nil || source.Events == nil || state.NativeSourcePreflight {
		return nil
	}
	actor := source.Events.SelectedActor
	n := nationForID(&state, nationForPlayer(state, actor))
	if n == nil || n.NativeParticipant == nil || n.NativeParticipant.PlayerID != actor || n.NativeParticipant.SourceRound == nil {
		return nil
	}
	round := *n.NativeParticipant.SourceRound
	if round < *stamp || *stamp < 0 || source.Events.Current != nil && source.Events.Current.PlayerRound != round {
		return nil
	}
	age := int64(round) - int64(*stamp)
	return &age
}
