package engine

import (
	"context"
	"fmt"
	"math"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Gold's retained statistics only. Nation.Gold is the SOLE m_level; Income is
// the distinct actual paid-city receipt and is never cleared/reconstructed here.
type NativeGoldStatsState struct {
	Version             string                         `json:"version"`
	IncomeThisTurn      int32                          `json:"income_this_turn"`
	GrossIncome         int32                          `json:"gross_income"`
	LostToCleric        int32                          `json:"lost_to_cleric"`
	LostToCrime         int32                          `json:"lost_to_crime"`
	LostToRushBuy       int32                          `json:"lost_to_rushbuy"`
	MaintenanceThisTurn int32                          `json:"maintenance_this_turn"`
	WagesThisTurn       int32                          `json:"wages_this_turn"`
	ScienceThisTurn     int32                          `json:"science_this_turn"`
	LevelLastTurn       int32                          `json:"level_last_turn"`
	DeltaLastTurn       int32                          `json:"delta_last_turn"`
	LastClear           *NativeSourceCallbackReference `json:"last_clear,omitempty"`
	LastSavings         *NativeSourceCallbackReference `json:"last_savings,omitempty"`
}

func (p *NativeGoldStatsState) UnmarshalJSON(raw []byte) error {
	type plain NativeGoldStatsState
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	*p = NativeGoldStatsState(next)
	return nil
}
func cloneNativeGoldStats(p *NativeGoldStatsState) *NativeGoldStatsState {
	if p == nil {
		return nil
	}
	next := *p
	if p.LastClear != nil {
		ref := *p.LastClear
		next.LastClear = &ref
	}
	if p.LastSavings != nil {
		ref := *p.LastSavings
		next.LastSavings = &ref
	}
	return &next
}
func validateNativeGoldStats(state State, nation Nation, runtime *rules.RuntimeRules) error {
	read := participantValidationRead{state: &state, runtime: runtime}
	return read.validateNativeGoldStats(nation)
}

func (read *participantValidationRead) validateNativeGoldStats(nation Nation) error {
	state, runtime := *read.state, read.runtime
	if nation.NativeEconomy == nil || nation.NativeEconomy.GoldStats == nil {
		return nil
	}
	p := nation.NativeEconomy.GoldStats
	if runtime == nil || runtime.NativeEconomy == nil || runtime.NativeEconomy.GoldStatsVersion != rules.NativeGoldStatsVersion || p.Version != rules.NativeGoldStatsVersion {
		return fmt.Errorf("unbound native Gold statistics")
	}
	if p.LastClear != nil {
		ref := p.LastClear
		if runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || ref.Version != rules.NativeSourceEventsVersion || ref.RulesHash != state.Rules.ContentHash || ref.Actor != nation.NativeEconomy.OwnerID || ref.EventActor != ref.Actor || ref.EventKind != NativeSourceEventBeginTurn || ref.Callback != NativeSourceCallbackPlayerBegin || ref.CallbackOrdinal != 0 || ref.FrameStage != NativeSourceStageCallback || ref.EventSerial == 0 || ref.FrameGeneration == 0 || ref.PlayerRound < 1 || ref.FrameTurn < nation.NativeEconomy.CreatedTurn || ref.FrameTurn > state.Phase.Turn {
			return fmt.Errorf("invalid native Gold clear invocation")
		}
		cursor, err := read.cursor(ref.Actor)
		if err != nil || cursor == nil || cursor.SourceRound == nil || ref.PlayerRound > *cursor.SourceRound {
			return ErrNativeSourceFrameUnavailable
		}
	}
	return read.validateNativeGoldSavingsHistory(nation)
}

// Called after the enclosing Gold statistics compartment has been validated.
// Saved references are retained history, never execution authority.
func (read *participantValidationRead) validateNativeGoldSavingsHistory(nation Nation) error {
	state, runtime := *read.state, read.runtime
	p := nation.NativeEconomy.GoldStats
	ref := p.LastSavings
	if ref == nil {
		return nil
	}
	if p.LevelLastTurn < 0 {
		return fmt.Errorf("native Gold savings baseline is negative")
	}
	if runtime.NativeReadiness == nil || runtime.NativeReadiness.Version != rules.NativeReadinessAllCitiesVersion || runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion {
		return fmt.Errorf("unselected native Gold savings callback")
	}
	if ref.Version != rules.NativeSourceEventsVersion || ref.Actor != nation.NativeEconomy.OwnerID || ref.EventActor != ref.Actor || ref.RulesHash != state.Rules.ContentHash || ref.EventKind != NativeSourceEventBeginAllCities || ref.Callback != NativeSourceCallbackBeginAllCities || ref.FrameStage != NativeSourceStageCallback || ref.PlayerRound < 1 || ref.FrameTurn < nation.NativeEconomy.CreatedTurn || ref.FrameTurn > state.Phase.Turn || ref.EventSerial == 0 || ref.FrameGeneration == 0 {
		return fmt.Errorf("invalid native Gold savings invocation")
	}
	cursor, err := read.cursor(ref.Actor)
	if err != nil || cursor == nil || cursor.SourceRound == nil || ref.PlayerRound > *cursor.SourceRound {
		return ErrNativeSourceFrameUnavailable
	}
	if err := validateNativeAllCitiesReferenceHistory(state.NativeSourceTurn, runtime, cursor, ref); err != nil {
		return err
	}
	return validateGoldSavingsPriorClear(p.LastClear, *ref)
}

func validateGoldSavingsPriorClear(clear *NativeSourceCallbackReference, ref NativeSourceCallbackReference) error {
	if clear == nil || clear.Actor != ref.Actor || clear.EventActor != ref.EventActor || clear.FrameTurn != ref.FrameTurn || clear.PlayerRound != ref.PlayerRound || clear.ProgramHash != ref.ProgramHash || clear.NativeIdentityHash != ref.NativeIdentityHash || clear.RulesHash != ref.RulesHash || clear.EventSerial >= ref.EventSerial || clear.FrameGeneration >= ref.FrameGeneration || clear.ParticipantInvocation > ref.ParticipantInvocation {
		return fmt.Errorf("native Gold savings lacks preceding actual player clear")
	}
	return nil
}

func nativeGoldSavingsTarget(state State, ref NativeSourceCallbackReference) (*Nation, error) {
	if err := ValidateNativeSourceCallbackReference(state, ref, NativeSourceCallbackBeginAllCities, ref.Actor); err != nil {
		return nil, err
	}
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		return nil, err
	}
	if runtime.NativeReadiness == nil || runtime.NativeReadiness.Version != rules.NativeReadinessAllCitiesVersion {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	nation := nationForID(&state, nationForPlayer(state, ref.Actor))
	if nation == nil || nation.NativeEconomy == nil || nation.NativeEconomy.GoldStats == nil {
		return nil, ErrNativeEconomyUnavailable
	}
	if err := validateNativeNationEconomy(state, *nation, runtime); err != nil {
		return nil, err
	}
	if err := validateGoldSavingsPriorClear(nation.NativeEconomy.GoldStats.LastClear, ref); err != nil {
		return nil, err
	}
	return nation, nil
}

// SetNativeEconomyPlayerGoldSavings is Gold::SetSavings277 at the genuine queued
// all-cities boundary. It saves ONLY the current level, not income or a payment.
// Exact replay is idempotent even if a later callback changed the current Gold.
func SetNativeEconomyPlayerGoldSavings(ctx context.Context, state *State, ref NativeSourceCallbackReference) error {
	if ctx == nil || state == nil {
		return fmt.Errorf("native Gold savings requires context/state")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	nation, err := nativeGoldSavingsTarget(*state, ref)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// Background.Err cannot run code. Every other poll is borrowed: rebind
	// both the reference and its nation after it, even if it returned nil.
	if ctx != context.Background() {
		nation, err = nativeGoldSavingsTarget(*state, ref)
		if err != nil {
			return err
		}
	}
	if nation.Gold < 0 || nation.Gold > math.MaxInt32 {
		return fmt.Errorf("native Gold savings level is negative or exceeds source signed32")
	}
	stats := nation.NativeEconomy.GoldStats
	if stats.LastSavings != nil {
		if *stats.LastSavings == ref {
			return nil
		}
		return fmt.Errorf("native Gold savings already recorded for current player round")
	}
	saved := ref
	// Own precisely the changed retained compartment; other economic children
	// remain untouched. A caller's previously borrowed statistics stay intact.
	next := *nation.NativeEconomy
	next.GoldStats = cloneNativeGoldStats(stats)
	next.GoldStats.LevelLastTurn = int32(nation.Gold)
	next.GoldStats.LastSavings = &saved
	nation.NativeEconomy = &next
	return nil
}

// ClearNativeEconomyPlayerGoldStats is Player::BeginTurn's Gold::ClearStats,
// BEFORE inline country/map callbacks and later queued city work. The composite
// city-year callback is not a substitute. An exact repeated current invocation
// is idempotent, including after restart; an old reference is never permission.
func ClearNativeEconomyPlayerGoldStats(ctx context.Context, state *State, ref NativeSourceCallbackReference) error {
	return clearNativeEconomyPlayerGoldStats(ctx, state, ref, coldPlayerBeginReference)
}

func clearNativeEconomyPlayerGoldStats(ctx context.Context, state *State, ref NativeSourceCallbackReference, check playerBeginReferenceCheck) error {
	if ctx == nil || state == nil {
		return fmt.Errorf("native Gold clear requires context/state")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := check(*state, ref); err != nil {
		return err
	}
	runtime, err := runtimeRulesForState(*state)
	if err != nil {
		return err
	}
	if runtime.NativeEconomy == nil || runtime.NativeEconomy.GoldStatsVersion != rules.NativeGoldStatsVersion {
		return ErrNativeEconomyUnavailable
	}
	nation := nationForID(state, nationForPlayer(*state, ref.Actor))
	if nation == nil || nation.NativeEconomy == nil || nation.NativeEconomy.GoldStats == nil {
		return ErrNativeEconomyUnavailable
	}
	if err := validateNativeNationEconomy(*state, *nation, runtime); err != nil {
		return err
	}
	old := nation.NativeEconomy.GoldStats
	if old.LastClear != nil && reflect.DeepEqual(*old.LastClear, ref) {
		return ctx.Err()
	}
	if nation.Gold < math.MinInt32 || nation.Gold > math.MaxInt32 {
		return fmt.Errorf("native Gold level exceeds source signed32")
	}
	delta := int64(nation.Gold) - int64(old.LevelLastTurn)
	if delta < math.MinInt32 || delta > math.MaxInt32 {
		return fmt.Errorf("native Gold delta exceeds source signed32")
	}
	next := cloneNativeNationEconomy(nation.NativeEconomy)
	clearRef := ref
	next.GoldStats = &NativeGoldStatsState{Version: rules.NativeGoldStatsVersion, DeltaLastTurn: int32(delta), LastClear: &clearRef}
	candidate := *nation
	candidate.NativeEconomy = next
	if err := validateNativeGoldStats(*state, candidate, runtime); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	nation.NativeEconomy = next
	return nil
}
