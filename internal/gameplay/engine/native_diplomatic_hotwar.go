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

// Literal9999 for retained source -1 is independent of any current clock. An
// absent/positive date is NOT converted using the server logical year, another
// actor's round, a combat census, or an observer estimate.
func nativeSourceLastHotwarAttackAge(state State, row NativeDiplomaticParticipant, other string) *int64 {
	player, known := playerByIDValue(state, other)
	if row.Hotwar == nil || row.Hotwar.Version != nativeDiplomaticHotwarVersion || !known || player.NativeIndex == nil || *player.NativeIndex < 0 || *player.NativeIndex >= len(row.Hotwar.Attacks) {
		return nil
	}
	round := row.Hotwar.Attacks[*player.NativeIndex]
	if round == nil || *round != -1 {
		return nil
	}
	age := int64(9999)
	return &age
}
