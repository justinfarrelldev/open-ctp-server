package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const NativeParticipantStrengthsVersion = "ctp2-source-owned-strength-history-v1"
const nativeStrengthCategoryCount = 14

// Source order is Strengths.h STRENGTH_CAT, not lexical category order. Nil
// Value is an unavailable retained getter, never a zero or foreign estimate.
type NativeStrengthSection struct {
	Value       *int32 `json:"value,omitempty"`
	Unavailable string `json:"unavailable,omitempty"`
}
type NativeStrengthRecord struct {
	Callback NativeSourceCallbackReference                      `json:"callback"`
	Sections [nativeStrengthCategoryCount]NativeStrengthSection `json:"sections"`
	Complete bool                                               `json:"complete"`
}
type NativeParticipantStrengths struct {
	Version string                 `json:"version"`
	Records []NativeStrengthRecord `json:"records"`
}

func (p *NativeParticipantStrengths) UnmarshalJSON(raw []byte) error {
	type plain NativeParticipantStrengths
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeParticipantStrengths(next)
	return nil
}
func (p *NativeStrengthRecord) UnmarshalJSON(raw []byte) error {
	type plain NativeStrengthRecord
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	var sections []json.RawMessage
	if err := json.Unmarshal(fields["sections"], &sections); err != nil {
		return err
	}
	if len(sections) != nativeStrengthCategoryCount {
		return fmt.Errorf("source strengths require all14 sections")
	}
	*p = NativeStrengthRecord(next)
	return nil
}
func (p *NativeStrengthSection) UnmarshalJSON(raw []byte) error {
	type plain NativeStrengthSection
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeStrengthSection(next)
	return nil
}
func cloneNativeStrengths(p *NativeParticipantStrengths) *NativeParticipantStrengths {
	if p == nil {
		return nil
	}
	next := *p
	next.Records = append([]NativeStrengthRecord{}, p.Records...)
	for n := range next.Records {
		for k, section := range next.Records[n].Sections {
			if section.Value != nil {
				v := *section.Value
				next.Records[n].Sections[k].Value = &v
			}
		}
	}
	return &next
}
func validateNativeStrengths(state State, cursor *NativeParticipantCursor, runtime *rules.RuntimeRules) error {
	p := cursor.Strengths
	if p == nil {
		return nil
	}
	if cursor.SourceRound == nil || p.Version != NativeParticipantStrengthsVersion || p.Records == nil || len(p.Records) > MaxNativeSourceEvents {
		return fmt.Errorf("unbound source strengths history")
	}
	if runtime == nil || runtime.NativeController == nil {
		return ErrNativeSourceFrameUnavailable
	}
	program, err := runtime.NativeController.Program()
	if err != nil {
		return err
	}
	var generation uint64
	var round int32
	for _, record := range p.Records {
		ref := record.Callback
		ordinal, known := nativeSourceCallbackOrdinal(ref.EventKind, ref.Callback)
		if !known || ref.CallbackOrdinal != ordinal || ref.ProgramHash != program.ContentHash() || ref.EventSerial == 0 || ref.ParticipantInvocation == 0 || ref.FrameStage != NativeSourceStageCallback || ref.PlayerRound <= round {
			return fmt.Errorf("strengths source entry rebound")
		}
		round = ref.PlayerRound
		if ref.Callback != NativeSourceCallbackPlayerStrengths || ref.EventKind != NativeSourceEventBeginTurn || ref.Actor != cursor.PlayerID || ref.EventActor != ref.Actor || ref.Version != rules.NativeSourceEventsVersion || ref.NativeIdentityHash != cursor.NativeIdentityHash || ref.RulesHash != state.Rules.ContentHash || ref.PlayerRound < 1 || ref.PlayerRound > *cursor.SourceRound || ref.FrameGeneration <= generation || state.NativeSourceTurn == nil || ref.FrameGeneration > state.NativeSourceTurn.Generation || ref.ParticipantInvocation > cursor.Invocation || ref.FrameTurn < cursor.Genesis.Turn || ref.FrameTurn > state.Phase.Turn {
			return fmt.Errorf("invalid actual strengths invocation")
		}
		generation = ref.FrameGeneration
		complete := true
		for _, section := range record.Sections {
			if (section.Value == nil) == (section.Unavailable == "") || len(section.Unavailable) > 128 {
				return fmt.Errorf("invalid source strength knownness")
			}
			complete = complete && section.Value != nil
		}
		if complete != record.Complete {
			return fmt.Errorf("source strengths completeness contradiction")
		}
	}
	return nil
}

// Strengths.cpp66: run every own section once. The explicit partial-support
// policy retains unknown getter sections independently, instead of pretending a
// missing cached scalar is0 or stalling unrelated known source callbacks.
func runNativeSourcePlayerStrengths(ctx context.Context, state *State, runtime *rules.RuntimeRules) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	actor := state.NativeSourceTurn.Events.SelectedActor
	ref, err := CurrentNativeSourceCallbackReference(*state, actor, NativeSourceCallbackPlayerStrengths)
	if err != nil {
		return err
	}
	cursor, err := nativeParticipantCursorFor(*state, actor, runtime)
	if err != nil || cursor == nil || cursor.Strengths == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if len(cursor.Strengths.Records) >= MaxNativeSourceEvents {
		return fmt.Errorf("source strength history capacity exhausted")
	}
	if n := len(cursor.Strengths.Records); n > 0 && cursor.Strengths.Records[n-1].Callback.EventSerial == ref.EventSerial {
		return fmt.Errorf("source Strengths.Calculate repeated")
	}
	player, _ := playerByIDValue(*state, actor)
	nation := nationForID(state, player.NationID)
	cities, err := SourceActorCityRoster(*state, actor)
	if err != nil {
		return err
	}
	units, err := SourceActorUnitRoster(*state, actor)
	if err != nil {
		return err
	}
	record := NativeStrengthRecord{Callback: ref, Complete: true}
	unknown := func(n int, reason string) {
		record.Sections[n] = NativeStrengthSection{Unavailable: reason}
		record.Complete = false
	}
	put := func(n int, value int64) error {
		if value < math.MinInt32 || value > math.MaxInt32 {
			return fmt.Errorf("source strength signed32 overflow")
		}
		v := int32(value)
		record.Sections[n] = NativeStrengthSection{Value: &v}
		return nil
	}
	// Advances::GetCostOfWhatHeKnows reads retained m_total_cost. Current
	// discovered IDs/prices cannot reconstruct that acquisition-time ledger.
	unknown(0, "retained-advance-total-cost")
	if cost, known, err := SourceAdvanceKnowledgeCost(*state, actor); err != nil {
		return err
	} else if known {
		if err := put(0, int64(cost)); err != nil {
			return err
		}
	}
	military, totalUnits := int64(0), int64(0)
	for _, id := range units {
		if err := ctx.Err(); err != nil {
			return err
		}
		unit, ok := unitByID(*state, id)
		if !ok {
			return ErrNativePhysicalOrderUnknown
		}
		definition, ok := runtime.Unit(unit.TypeID)
		if !ok {
			return ErrNativeSourceFrameUnavailable
		}
		if int64(definition.ProductionCost) < 0 || int64(definition.ProductionCost) > math.MaxInt32-totalUnits {
			return fmt.Errorf("source unit strength cost overflow")
		}
		totalUnits += int64(definition.ProductionCost)
		if definition.Attack > 0 {
			military += int64(definition.ProductionCost)
		}
	}
	if err := put(1, military/2); err != nil {
		return err
	}
	unknown(2, "retained-player-pollution-history")
	if nation.NativeEconomy != nil && nation.NativeEconomy.Ecology != nil && len(nation.NativeEconomy.Ecology.PollutionHistory) > 0 {
		if err := put(2, nation.NativeEconomy.Ecology.PollutionHistory[0]); err != nil {
			return err
		}
	}
	// GetTradeStrength uses the PRIOR MapAnalysis total, before this invocation's
	// MapAnalysis::BeginTurn. No current route forecast can impersonate that cache.
	unknown(3, "retained-map-total-trade")
	unknown(4, "retained-gold-income")
	if nation.NativeEconomy != nil && nation.NativeEconomy.GoldStats != nil {
		if err := put(4, int64(nation.NativeEconomy.GoldStats.IncomeThisTurn)); err != nil {
			return err
		}
	}
	population, buildings, wonders, production := int64(0), int64(0), int64(0), int64(0)
	productionKnown := true
	for _, id := range cities {
		city, ok := cityByID(*state, id)
		if !ok {
			return ErrNativeEconomyUnavailable
		}
		if city.Population < 0 || int64(city.Population) > math.MaxInt32-population {
			return fmt.Errorf("source population strength overflow")
		}
		population += int64(city.Population)
		for _, built := range city.Buildings {
			definition, ok := runtime.ProductionDefinition(built.ID)
			if !ok {
				return ErrNativeSourceFrameUnavailable
			}
			if definition.Cost < 0 || int64(definition.Cost) > math.MaxInt32-buildings {
				return fmt.Errorf("source building strength overflow")
			}
			buildings += int64(definition.Cost)
		}
		if city.NativeEconomy == nil || !city.NativeEconomy.Evaluated {
			productionKnown = false
		} else {
			value := int64(city.NativeEconomy.NetProduction)
			if value > 0 && production > math.MaxInt32-value || value < 0 && production < math.MinInt32-value {
				return fmt.Errorf("source production strength overflow")
			}
			production += value
		}
	}
	difficulty := runtime.DifficultyEffects()
	sourceScore := difficulty != nil && difficulty.Score != nil
	for _, wonder := range state.Wonders {
		// Player::RemoveWonder clears the bit used by GetTotalWonderCost.
		if wonder.OwnerID == actor && (!sourceScore || !wonder.Destroyed) {
			definition, ok := runtime.ProductionDefinition(wonder.ID)
			if !ok {
				return ErrNativeSourceFrameUnavailable
			}
			if definition.Cost < 0 || int64(definition.Cost) > math.MaxInt32-wonders {
				return fmt.Errorf("source wonder strength overflow")
			}
			wonders += int64(definition.Cost)
		}
	}
	for _, section := range []struct {
		index int
		value int64
	}{{5, population}, {6, int64(len(cities))}, {8, 0}, {9, 0}, {10, totalUnits}, {11, buildings}, {12, wonders}} {
		if err := put(section.index, section.value); err != nil {
			return err
		}
	}
	// Cell::PlayerLandArea is retained Cell owner-transition accounting, not an
	// inferred count of map entries from a potentially incomplete imported world.
	unknown(7, "retained-cell-player-land-area")
	if productionKnown {
		if err := put(13, production); err != nil {
			return err
		}
	} else {
		unknown(13, "retained-city-net-production")
	}
	record.Complete = true
	for _, s := range record.Sections {
		record.Complete = record.Complete && s.Value != nil
	}
	cursor.Strengths.Records = append(cursor.Strengths.Records, record)
	cursor.Phase = NativeParticipantPhaseGovernment
	nextCallback := NativeSourceCallbackGovernment
	if player.Controller != ControllerAI {
		cursor.Phase = NativeParticipantPhaseMap
		nextCallback = NativeSourceCallbackMapAnalysis
	}
	nation.NativeParticipant = cursor
	return enterNativeSourceCallback(state, nextCallback)
}
