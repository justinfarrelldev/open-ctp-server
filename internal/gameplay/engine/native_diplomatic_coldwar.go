package engine

import (
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// NativeDiplomaticColdwarHistory stores only the victim's admitted incoming
// observations. The bit mask distinguishes unknown from the exact source
// "never" stamp (-1). Unknown slots carry no dates or attribution.
type NativeDiplomaticColdwarHistory struct {
	Version string                          `json:"version"`
	Known   uint32                          `json:"known"`
	Attacks [rules.OriginalMaxPlayers]int32 `json:"attacks"`
}

func newNativeDiplomaticColdwarHistory() *NativeDiplomaticColdwarHistory {
	h := &NativeDiplomaticColdwarHistory{Version: rules.NativeColdwarHistoryVersion, Known: ^uint32(0)}
	for i := range h.Attacks {
		h.Attacks[i] = -1
	}
	return h
}

func (p *NativeDiplomaticColdwarHistory) UnmarshalJSON(raw []byte) error {
	type wire struct {
		Version string   `json:"version"`
		Known   uint32   `json:"known"`
		Attacks []*int32 `json:"attacks"`
	}
	var decoded wire
	if len(raw) > 8<<10 {
		return fmt.Errorf("source coldwar history exceeds bound")
	}
	if err := decodeNativeGenesisObject(raw, &decoded); err != nil {
		return err
	}
	if len(decoded.Attacks) != rules.OriginalMaxPlayers {
		return fmt.Errorf("source coldwar attack roster requires %d slots", rules.OriginalMaxPlayers)
	}
	next := NativeDiplomaticColdwarHistory{Version: decoded.Version, Known: decoded.Known}
	for i, stamp := range decoded.Attacks {
		if stamp == nil {
			return fmt.Errorf("invalid source coldwar attack slot %d", i)
		}
		next.Attacks[i] = *stamp
	}
	if err := validateNativeDiplomaticColdwarValues(&next); err != nil {
		return err
	}
	*p = next
	return nil
}

func validateNativeDiplomaticColdwarValues(p *NativeDiplomaticColdwarHistory) error {
	if p == nil {
		return nil
	}
	if p.Version != rules.NativeColdwarHistoryVersion {
		return fmt.Errorf("unsupported source coldwar history")
	}
	for i, stamp := range p.Attacks {
		known := p.Known&(uint32(1)<<uint(i)) != 0
		if known && stamp < -1 || !known && stamp != 0 {
			return fmt.Errorf("invalid source coldwar attack date at slot %d", i)
		}
	}
	return nil
}

// Only the actual admitted special-effect branches mapped to the original
// coldwar PREs belong here. The named failures expose the acting civilization;
// successful covert effects do not get attribution from server audit fields.
func observeNativeSpecialColdwarOutcome(state *State, r *rules.RuntimeRules, victim, attacker, outcome string, populationChanged bool) {
	switch outcome {
	case EventRevolutionFailed, EventRulerAssassinationFailed, EventFranchiseCreated, EventCityConverted:
		observeNativeColdwarOutcome(state, r, victim, attacker)
	case EventRevolutionIncited, EventRulerAssassinated, EventIndulgenceSold, EventCityInjoined:
		observeNativeColdwarOutcome(state, r, victim, "")
	case EventPlagueApplied, EventNanoTerrorApplied:
		// A one-person city may suffer no observable physical effect. The
		// ordinary result label alone is not a victim-side observation.
		if populationChanged {
			observeNativeColdwarOutcome(state, r, victim, "")
		}
	}
	// City/plant nuclear effects and bio infection have no corresponding
	// source setter. The source lawsuit self-write is intentionally excluded.
}

// Record an observed ordinary outcome, not the command's nominated target
// or the raw server audit actor. The caller supplies the victim selected by
// actual mechanics and an attacker only when the victim can identify it.
func observeNativeColdwarOutcome(state *State, r *rules.RuntimeRules, victim, attacker string) {
	if r == nil || r.NativeColdwarHistoryVersion != rules.NativeColdwarHistoryVersion || state.NativeSourcePreflight || victim == attacker {
		return
	}
	row := nativeDiplomaticParticipantFor(state, victim)
	if row == nil || row.Coldwar == nil {
		return
	}
	if attacker == "" {
		// An actual visible effect with unattributed cause cannot certify any
		// old pair as still exact. Clearing only the real attacker would leak.
		*row.Coldwar = NativeDiplomaticColdwarHistory{Version: rules.NativeColdwarHistoryVersion}
		return
	}
	other, known := playerByIDValue(*state, attacker)
	if !known || other.NativeIndex == nil || *other.NativeIndex < 0 || *other.NativeIndex >= len(row.Coldwar.Attacks) {
		return
	}
	slot := *other.NativeIndex
	mask := uint32(1) << uint(slot)
	if stamp, exact := nativeDiplomaticOutcomeRound(*state, r); exact {
		row.Coldwar.Known |= mask
		row.Coldwar.Attacks[slot] = stamp
	} else {
		row.Coldwar.Known &^= mask
		row.Coldwar.Attacks[slot] = 0
	}
}

func nativeDiplomaticOutcomeRound(state State, r *rules.RuntimeRules) (int32, bool) {
	if clock, err := CurrentNativeSourceClock(state); err == nil {
		return clock.PlayerRound(), true
	}
	// The sequential ordinary driver has exactly one selected actor between
	// callbacks. Do not substitute the compatibility turn or infer a clock
	// from a simultaneous/queued action when that source bridge is absent.
	h := state.NativeSourceTurn
	if h == nil || h.Stage != NativeSourceStagePhysicalResolution || h.Events == nil || h.Events.Current != nil ||
		state.Phase.Mode != turns.ModeSequential || state.Phase.ResolutionLocked || h.Actor != h.Events.SelectedActor {
		return 0, false
	}
	c, err := nativeParticipantCursorFor(state, h.Events.SelectedActor, r)
	if err != nil || c == nil || c.SourceRound == nil || *c.SourceRound <= 0 {
		return 0, false
	}
	return *c.SourceRound, true
}

func nativeSourceLastColdwarAttackAge(state State, row NativeDiplomaticParticipant, attacker string, round int32) *int64 {
	h := row.Coldwar
	other, known := playerByIDValue(state, attacker)
	if h == nil || h.Version != rules.NativeColdwarHistoryVersion || attacker == row.PlayerID || !known || other.NativeIndex == nil || *other.NativeIndex < 0 || *other.NativeIndex >= len(h.Attacks) || round < 0 {
		return nil
	}
	slot := *other.NativeIndex
	if h.Known&(uint32(1)<<uint(slot)) == 0 {
		return nil
	}
	stamp := h.Attacks[slot]
	if stamp == -1 {
		age := int64(9999)
		return &age
	}
	age := int64(round) - int64(stamp)
	if stamp < 0 || age < math.MinInt16 || age > math.MaxInt16 {
		// Do not reproduce signed narrowing or turn a wrapped age into
		// authorization for a treaty. Wider positive ages need their own pin.
		return nil
	}
	return &age
}
