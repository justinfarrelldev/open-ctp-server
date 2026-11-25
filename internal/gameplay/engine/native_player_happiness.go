package engine

import (
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Player's actual timer/modifier, not city timed changes or a private AI brain.
// Nested country history supplies owner/rules/birth binding. Old nil is UNKNOWN.
type NativePlayerHappinessState struct {
	Version  string                         `json:"version"`
	Timer    int                            `json:"timer"`
	Modifier int                            `json:"modifier"`
	LastTick *NativeSourceCallbackReference `json:"last_tick,omitempty"`
}

func (p *NativePlayerHappinessState) UnmarshalJSON(raw []byte) error {
	type plain NativePlayerHappinessState
	var value plain
	if err := decodeNativeGenesisObject(raw, &value); err != nil {
		return err
	}
	next := NativePlayerHappinessState(value)
	if err := validateNativePlayerHappinessValue(&next); err != nil {
		return err
	}
	*p = next
	return nil
}
func validateNativePlayerHappinessValue(p *NativePlayerHappinessState) error {
	if p == nil {
		return nil
	}
	if p.Version != rules.NativePlayerHappinessVersion || p.Timer < 0 || int64(p.Timer) > math.MaxInt32 || int64(p.Modifier) < math.MinInt32 || int64(p.Modifier) > math.MaxInt32 || p.Timer == 0 && p.Modifier != 0 {
		return fmt.Errorf("invalid actual player happiness timer")
	}
	return nil
}
func validateNativePlayerHappinessState(state State, nation Nation, runtime *rules.RuntimeRules) error {
	if nation.NativeEconomy == nil || nation.NativeEconomy.PlayerHappiness == nil {
		return nil
	}
	p := nation.NativeEconomy.PlayerHappiness
	if runtime == nil || runtime.NativeEconomy == nil || runtime.NativeEconomy.PlayerHappiness == nil {
		return ErrNativeEconomyUnavailable
	}
	if err := validateNativePlayerHappinessValue(p); err != nil {
		return err
	}
	if r := p.LastTick; r != nil {
		owner := nation.NativeEconomy.OwnerID
		cursor := nation.NativeParticipant
		header := state.NativeSourceTurn
		if cursor == nil || header == nil || header.Events == nil || runtime.NativeController == nil || r.ProgramHash != runtime.NativeController.CatalogHash || r.NativeIdentityHash != cursor.NativeIdentityHash || r.ParticipantInvocation == 0 || r.ParticipantInvocation > cursor.Invocation || r.FrameGeneration > header.Generation || r.EventSerial >= header.Events.NextSerial || r.FrameStage != NativeSourceStageCallback {
			return fmt.Errorf("unbound actual player happiness history")
		}
		if r.Version != rules.NativeSourceEventsVersion || r.RulesHash != state.Rules.ContentHash || r.Actor != owner || r.EventActor != owner || r.EventKind != NativeSourceEventPeaceMovement || r.Callback != NativeSourceCallbackPeaceMovement || r.CallbackOrdinal != 0 || r.EventSerial == 0 || r.FrameGeneration == 0 || r.FrameTurn < nation.NativeEconomy.CreatedTurn || r.FrameTurn > state.Phase.Turn || r.PlayerRound < 1 {
			return fmt.Errorf("invalid actual player happiness callback history")
		}
	}
	return nil
}

// Exact timed component of Player::AssasinateRuler8436. Repeated success resets,
// not stacks. Zero-duration effects are corrected to expire immediately (AI121).
// No mission/RNG/government/history permission is supplied by this scalar helper.
func resetNativeAssassinationHappiness(nation *Nation, runtime *rules.RuntimeRules) error {
	if runtime == nil || runtime.NativeEconomy == nil || runtime.NativeEconomy.PlayerHappiness == nil {
		return nil
	}
	if nation == nil || nation.NativeEconomy == nil || nation.NativeEconomy.PlayerHappiness == nil {
		return ErrNativeEconomyUnavailable
	}
	p := runtime.NativeEconomy.PlayerHappiness
	if err := rules.ValidateNativePlayerHappiness(p); err != nil {
		return err
	}
	next := cloneNativeNationEconomy(nation.NativeEconomy)
	next.PlayerHappiness.Timer = p.AssassinationTimer
	next.PlayerHappiness.Modifier = p.AssassinationModifier
	if p.AssassinationTimer == 0 {
		next.PlayerHappiness.Modifier = 0
	}
	nation.NativeEconomy = next
	return nil
}
