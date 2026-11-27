package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"math"
	"strings"
)

const NativePlayerEcologyVersion = "ctp2-source-player-ecology-v1"
const NativeWorldEcologyCacheVersion = "ctp2-source-world-ecology-cache-v1"
const nativePollutionHistoryLength = 1000
const nativeEventPollutionLength = 5

type NativePlayerEcology struct {
	SourceBegin      *NativeSourceCallbackReference `json:"source_begin,omitempty"`
	Version          string                         `json:"version"`
	OwnerID          string                         `json:"owner_id"`
	RulesHash        string                         `json:"rules_hash"`
	CreatedTurn      int                            `json:"created_turn"`
	Turn             int                            `json:"turn"`
	Begun            bool                           `json:"begun"`
	Ended            bool                           `json:"ended"`
	PollutionHistory []int64                        `json:"pollution_history"`
	EventHistory     []int64                        `json:"event_history"`
}
type NativeWorldEcologyCache struct {
	SourceEnd             *NativeSourceCallbackReference `json:"source_end,omitempty"`
	Version               string                         `json:"version"`
	RulesHash             string                         `json:"rules_hash"`
	CreatedTurn           int                            `json:"created_turn"`
	BeginTurn             int                            `json:"begin_turn"`
	BeginActors           []string                       `json:"begin_actors"`
	EndTurn               int                            `json:"end_turn"`
	EventTriggered        bool                           `json:"event_triggered"`
	EventTriggerNextRound int                            `json:"event_trigger_next_round"`
	NextLevel             int                            `json:"next_level"`
}

func decodeNativeHistoryArray(raw []byte, key string, length int, min, max int64) error {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil {
		return err
	}
	var values []json.RawMessage
	if err := json.Unmarshal(object[key], &values); err != nil {
		return err
	}
	if len(values) != length {
		return fmt.Errorf("invalid source %s length", key)
	}
	for _, value := range values {
		if string(value) == "null" {
			return fmt.Errorf("null source history entry")
		}
		var n int64
		if err := json.Unmarshal(value, &n); err != nil {
			return err
		}
		if n < min || n > max {
			return fmt.Errorf("source history entry overflow")
		}
	}
	return nil
}
func (p *NativePlayerEcology) UnmarshalJSON(raw []byte) error {
	type plain NativePlayerEcology
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	// encoding/json already checked integer syntax/types/representability,
	// but silently turns a null element into zero. In that uncommon case
	// locate the actual raw entries to preserve null and source-error order.
	mayContainNull := bytes.Contains(raw, []byte("null"))
	for _, h := range [...]struct {
		key      string
		values   []int64
		length   int
		min, max int64
	}{
		{"pollution_history", next.PollutionHistory, nativePollutionHistoryLength, 0, math.MaxUint32},
		{"event_history", next.EventHistory, nativeEventPollutionLength, math.MinInt32, math.MaxInt32},
	} {
		if mayContainNull {
			if err := decodeNativeHistoryArray(raw, h.key, h.length, h.min, h.max); err != nil {
				return err
			}
			continue
		}
		if len(h.values) != h.length {
			return fmt.Errorf("invalid source %s length", h.key)
		}
		for _, v := range h.values {
			if v < h.min || v > h.max {
				return fmt.Errorf("source history entry overflow")
			}
		}
	}
	*p = NativePlayerEcology(next)
	return nil
}
func (p *NativeWorldEcologyCache) UnmarshalJSON(raw []byte) error {
	type plain NativeWorldEcologyCache
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	*p = NativeWorldEcologyCache(next)
	return nil
}

// Only protect repeated pollution envelopes when they carry the new native
// history. Legacy omission/unknown-field semantics remain unchanged.
func validateNativeWorldStateJSON(raw []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	if token != json.Delim('{') {
		return nil
	}
	count := 0
	protected := false
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return err
		}
		if !strings.EqualFold(key.(string), "pollution") {
			continue
		}
		count++
		var fields map[string]json.RawMessage
		if json.Unmarshal(value, &fields) != nil {
			continue
		}
		for name := range fields {
			protected = protected || strings.EqualFold(name, "native")
		}
	}
	if protected && count > 1 {
		return fmt.Errorf("duplicate native world pollution envelope")
	}
	return nil
}

func cloneNativeWorldPollution(p *PollutionState) *PollutionState {
	if p == nil {
		return nil
	}
	next := *p
	next.History = append([]int64(nil), p.History...)
	if p.Native != nil {
		native := *p.Native
		native.BeginActors = append([]string{}, p.Native.BeginActors...)
		if p.Native.SourceEnd != nil {
			ref := *p.Native.SourceEnd
			native.SourceEnd = &ref
		}
		next.Native = &native
	}
	return &next
}
func cloneNativePlayerEcology(p *NativePlayerEcology) *NativePlayerEcology {
	if p == nil {
		return nil
	}
	next := *p
	if p.SourceBegin != nil {
		ref := *p.SourceBegin
		next.SourceBegin = &ref
	}
	next.PollutionHistory = append([]int64{}, p.PollutionHistory...)
	next.EventHistory = append([]int64{}, p.EventHistory...)
	return &next
}
func nativeWorldEcologyEnabled(runtime *rules.RuntimeRules) bool {
	return nativePipeline(runtime) && runtime.NativeEconomy.WorldEcology != nil
}
func validateNativePlayerEcology(state State, p *NativePlayerEcology, owner string) error {
	if p == nil {
		return nil
	}
	if p.Version != NativePlayerEcologyVersion || p.OwnerID != owner || p.RulesHash != state.Rules.ContentHash || p.CreatedTurn < 0 || p.Turn < p.CreatedTurn || p.Turn > state.Phase.Turn || len(p.PollutionHistory) != nativePollutionHistoryLength || len(p.EventHistory) != nativeEventPollutionLength || (p.Ended && !p.Begun) {
		return fmt.Errorf("invalid native player ecology binding")
	}
	if ref := p.SourceBegin; ref != nil {
		if ref.Version != rules.NativeSourceEventsVersion || ref.RulesHash != state.Rules.ContentHash || ref.Actor != owner || ref.EventActor != owner || ref.EventKind != NativeSourceEventPollutionTurn || ref.Callback != NativeSourceCallbackPollutionTurn || ref.CallbackOrdinal != 0 || ref.FrameStage != NativeSourceStageCallback || ref.FrameGeneration == 0 || ref.EventSerial == 0 || ref.PlayerRound < 1 || ref.FrameTurn != p.Turn || !p.Begun {
			return fmt.Errorf("invalid actual source pollution begin")
		}
	}
	for _, v := range p.PollutionHistory {
		if v < 0 || v > math.MaxUint32 {
			return fmt.Errorf("native player pollution exceeds uint32")
		}
	}
	for _, v := range p.EventHistory {
		if v < math.MinInt32 || v > math.MaxInt32 {
			return fmt.Errorf("native event pollution exceeds sint32")
		}
	}
	return nil
}
func (p *PollutionState) UnmarshalJSON(raw []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	if token == json.Delim('{') {
		seenNative := false
		for decoder.More() {
			key, err := decoder.Token()
			if err != nil {
				return err
			}
			var value json.RawMessage
			if err := decoder.Decode(&value); err != nil {
				return err
			}
			if !strings.EqualFold(key.(string), "native") {
				continue
			}
			if seenNative || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
				return fmt.Errorf("duplicate/null native world history")
			}
			seenNative = true
		}
	}
	type plain PollutionState
	var next plain
	if err := json.Unmarshal(raw, &next); err != nil {
		return err
	}
	if next.Native != nil {
		if err := decodeNativeHistoryArray(raw, "history", 5, math.MinInt32, math.MaxInt32); err != nil {
			return err
		}
	}
	*p = PollutionState(next)
	return nil
}
func validateNativeWorldEcologyCache(state State, runtime *rules.RuntimeRules) error {
	read := participantValidationRead{state: &state, runtime: runtime}
	return read.validateNativeWorldEcologyCache()
}

func (read *participantValidationRead) validateNativeWorldEcologyCache() error {
	state, runtime := *read.state, read.runtime
	if state.Pollution == nil || state.Pollution.Native == nil {
		return nil
	}
	if runtime == nil {
		var err error
		runtime, err = runtimeRulesForState(state)
		if err != nil {
			return err
		}
		read.runtime = runtime
	}
	p := state.Pollution.Native
	if state.Pollution.Phase < 0 || state.Pollution.Phase > math.MaxInt32 || state.Pollution.GWPhase < 0 || state.Pollution.GWPhase > math.MaxInt32 {
		return fmt.Errorf("native world phase exceeds source sint32")
	}
	if !nativeWorldEcologyEnabled(runtime) || p.Version != NativeWorldEcologyCacheVersion || p.RulesHash != state.Rules.ContentHash || p.CreatedTurn < 0 || p.CreatedTurn > state.Phase.Turn || p.BeginTurn < p.CreatedTurn || p.BeginTurn > state.Phase.Turn || p.EndTurn < p.CreatedTurn-1 || p.EndTurn > state.Phase.Turn || p.BeginActors == nil || p.NextLevel < 0 || p.NextLevel > math.MaxInt32 || p.EventTriggerNextRound < math.MinInt32 || p.EventTriggerNextRound > math.MaxInt32 || len(state.Pollution.History) != 5 {
		return fmt.Errorf("invalid native world ecology binding")
	}
	if p.SourceEnd != nil {
		if err := read.validateNativeSourceWorldEndHistory(*p.SourceEnd); err != nil {
			return err
		}
	}
	seen := map[string]bool{}
	for _, id := range p.BeginActors {
		if _, known := playerByIDValue(state, id); !known || seen[id] {
			return fmt.Errorf("invalid native world ecology actor")
		}
		seen[id] = true
	}
	for _, v := range state.Pollution.History {
		if v < math.MinInt32 || v > math.MaxInt32 {
			return fmt.Errorf("native global pollution exceeds sint32")
		}
	}
	return nil
}

// InitializeNativeEconomyWorld belongs ONLY to genuine fresh world creation,
// before physical units/cities and actual yearly callbacks. Never call on load.
func InitializeNativeEconomyWorld(state *State) error {
	return InitializeNativeEconomyWorldContext(context.Background(), state)
}

func InitializeNativeEconomyWorldContext(ctx context.Context, state *State) error {
	if ctx == nil {
		return fmt.Errorf("native world constructor requires context")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if state == nil {
		return fmt.Errorf("native world constructor requires state")
	}
	runtime, err := runtimeRulesForState(*state)
	if err != nil {
		return err
	}
	if !nativeWorldEcologyEnabled(runtime) {
		return nil
	}
	if state.Pollution != nil || len(state.Cities) != 0 || len(state.Units) != 0 || state.RecalculatedTurn != 0 || state.Revision != 0 || state.EventSequence != 0 || state.Phase.Turn != 1 {
		return fmt.Errorf("native world constructor cannot backfill existing world")
	}
	for _, n := range state.Nations {
		if n.NativeEconomy != nil && (n.NativeEconomy.Evaluated || n.NativeEconomy.Income != nil) {
			return fmt.Errorf("native world constructor cannot reconstruct existing callbacks")
		}
	}
	objects, err := prepareFreshNativeCellObjects(*state, runtime)
	if err != nil {
		return err
	}
	environments, err := prepareFreshSourceCellEnvironments(*state, runtime)
	if err != nil {
		return err
	}
	tradeState, err := prepareFreshNativeTradeState(*state, runtime)
	if err != nil {
		return err
	}
	var goodsValues *NativeWorldGoodValues
	if state.NativeGoodValues != nil {
		if err := validateNativeWorldGoodValues(*state); err != nil {
			return err
		}
		goodsValues = cloneNativeWorldGoodValues(state.NativeGoodValues)
	} else {
		goodsValues, err = prepareFreshNativeWorldGoods(ctx, *state, runtime)
		if err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	for n, environment := range environments {
		state.Tiles[n].NativeEnvironment = environment
		if objects != nil {
			state.Tiles[n].NativeCellObjects = objects[n]
		}
	}
	state.NativeTradeRoutes = tradeState
	state.NativeGoodValues = goodsValues
	state.Pollution = &PollutionState{History: []int64{0, 0, 0, 0, 0}, Trend: rules.RetailPollutionTrendLevel, Native: &NativeWorldEcologyCache{Version: NativeWorldEcologyCacheVersion, RulesHash: state.Rules.ContentHash, CreatedTurn: state.Phase.Turn, BeginTurn: state.Phase.Turn, BeginActors: []string{}, EndTurn: state.Phase.Turn - 1, NextLevel: 1}}
	return nil
}
func nativePlayerEcologyForCallback(ctx context.Context, state *State, actor string) (*NativePlayerEcology, *rules.RuntimeRules, error) {
	if ctx == nil || state == nil {
		return nil, nil, fmt.Errorf("native ecology callback requires context/state")
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	runtime, err := readOnlyRuntimeForState(*state)
	if err != nil {
		return nil, nil, err
	}
	if !nativeWorldEcologyEnabled(runtime) {
		return nil, nil, ErrNativeEconomyUnavailable
	}
	nation := nationForID(state, nationForPlayer(*state, actor))
	if nation == nil || nation.NativeEconomy == nil || nation.NativeEconomy.Ecology == nil {
		return nil, nil, ErrNativeEconomyUnavailable
	}
	p := nation.NativeEconomy.Ecology
	if err := validateNativePlayerEcology(*state, p, actor); err != nil {
		return nil, nil, err
	}
	return p, runtime, nil
}

// BeginNativeEconomyPlayerEcology is actual Player::BeginTurnPollution7163:
// shift EVENT history only. Ordinary year orchestration calls once pre-cities.
func BeginNativeEconomyPlayerEcology(ctx context.Context, state *State, actor string) error {
	p, runtime, err := nativePlayerEcologyForCallback(ctx, state, actor)
	if err != nil {
		return err
	}
	if p.Turn == state.Phase.Turn && p.Begun {
		return fmt.Errorf("native player pollution begin repeated")
	}
	if p.Turn != state.Phase.Turn && (state.Phase.Turn-p.Turn != 1 || (p.Begun && !p.Ended)) {
		return fmt.Errorf("native player pollution missing source year")
	}
	var sourceBegin *NativeSourceCallbackReference
	if runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion {
		ref, err := CurrentNativeSourceCallbackReference(*state, actor, NativeSourceCallbackPollutionTurn)
		if err != nil {
			return err
		}
		if ref.PlayerRound < 1 || p.SourceBegin == nil && ref.PlayerRound != 1 || p.SourceBegin != nil && int64(ref.PlayerRound) != int64(p.SourceBegin.PlayerRound)+1 {
			return fmt.Errorf("source pollution begin missing/repeated actual player round")
		}
		sourceBegin = &ref
	}
	next := cloneNativePlayerEcology(p)
	next.SourceBegin = sourceBegin
	copy(next.EventHistory[1:], next.EventHistory[:len(next.EventHistory)-1])
	next.EventHistory[0] = 0
	next.Turn = state.Phase.Turn
	next.Begun = true
	next.Ended = false
	if err := ctx.Err(); err != nil {
		return err
	}
	*p = *next
	return nil
}

// EndNativeEconomyPlayerEcology is actual Player::EndTurnPollution2817.
// It uses retained actual SURVIVING owned City.GetPollution, never tile amounts.
func EndNativeEconomyPlayerEcology(ctx context.Context, state *State, actor string) error {
	p, runtime, err := nativePlayerEcologyForCallback(ctx, state, actor)
	if err != nil {
		return err
	}
	if p.Turn != state.Phase.Turn || !p.Begun || p.Ended {
		return fmt.Errorf("native player pollution end has no unsettled begin")
	}
	total := int64(0)
	for _, city := range state.Cities {
		if err := ctx.Err(); err != nil {
			return err
		}
		if city.OwnerID != actor {
			continue
		}
		if city.NativeEconomy == nil || city.NativeEconomy.Ecology == nil {
			return ErrNativeEconomyUnavailable
		}
		if err := validateNativeCityEcology(*state, city); err != nil {
			return err
		}
		if !runtime.PollutionDisabled {
			total += int64(city.NativeEconomy.Ecology.Total)
			if total < 0 || total > math.MaxUint32 {
				return fmt.Errorf("native player total pollution exceeds uint32")
			}
		}
	}
	next := cloneNativePlayerEcology(p)
	copy(next.PollutionHistory[1:], next.PollutionHistory[:len(next.PollutionHistory)-1])
	next.PollutionHistory[0] = total
	next.Ended = true
	if err := ctx.Err(); err != nil {
		return err
	}
	*p = *next
	return nil
}
