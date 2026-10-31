package engine

import (
	"context"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"math"
	"reflect"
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
	return &next
}
func validateNativeGoldStats(state State, nation Nation, runtime *rules.RuntimeRules) error {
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
		cursor, err := nativeParticipantCursorFor(state, ref.Actor, runtime)
		if err != nil || cursor == nil || cursor.SourceRound == nil || ref.PlayerRound > *cursor.SourceRound {
			return ErrNativeSourceFrameUnavailable
		}
	}
	return nil
}

// ClearNativeEconomyPlayerGoldStats is Player::BeginTurn's Gold::ClearStats,
// BEFORE inline country/map callbacks and later queued city work. The composite
// city-year callback is not a substitute. An exact repeated current invocation
// is idempotent, including after restart; an old reference is never permission.
func ClearNativeEconomyPlayerGoldStats(ctx context.Context, state *State, ref NativeSourceCallbackReference) error {
	if ctx == nil || state == nil {
		return fmt.Errorf("native Gold clear requires context/state")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := ValidateNativeSourceCallbackReference(*state, ref, NativeSourceCallbackPlayerBegin, ref.Actor); err != nil {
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
