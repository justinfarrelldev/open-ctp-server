package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type NativeGoodValue struct {
	ID    string  `json:"id"`
	Value float64 `json:"value"`
}
type NativeWorldGoodValues struct {
	Version   string            `json:"version"`
	RulesHash string            `json:"rules_hash"`
	Values    []NativeGoodValue `json:"values"`
}

func (p *NativeGoodValue) UnmarshalJSON(raw []byte) error {
	type plain NativeGoodValue
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	*p = NativeGoodValue(next)
	return nil
}
func (p *NativeWorldGoodValues) UnmarshalJSON(raw []byte) error {
	type plain NativeWorldGoodValues
	var next plain
	if len(raw) > 8<<20 {
		return fmt.Errorf("world goods values exceed bound")
	}
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	*p = NativeWorldGoodValues(next)
	return nil
}
func cloneNativeWorldGoodValues(p *NativeWorldGoodValues) *NativeWorldGoodValues {
	if p == nil {
		return nil
	}
	next := *p
	next.Values = append([]NativeGoodValue{}, p.Values...)
	return &next
}
func validateNativeWorldGoodValues(state State) error {
	return validateNativeWorldGoodValuesPrepared(state, nil)
}

func validateNativeWorldGoodValuesPrepared(state State, prepared *stateValidationRules) error {
	p := state.NativeGoodValues
	if p == nil {
		return nil
	} // absent old history is UNKNOWN
	runtime, err := validationRuntime(state, prepared, false)
	if err != nil {
		return err
	}
	if runtime == nil || runtime.NativeGoods == nil || p.Version != rules.NativeGoodsVersion || p.RulesHash != state.Rules.ContentHash || p.Values == nil || len(p.Values) != len(runtime.NativeGoods.Records) {
		return fmt.Errorf("world goods source binding unavailable")
	}
	profile := runtime.NativeGoods
	for n, row := range p.Values {
		if row.ID != profile.Records[n].ID || math.IsNaN(row.Value) || math.IsInf(row.Value, 0) || row.Value != profile.MaximumValue+1 && (row.Value < profile.MinimumValue || row.Value > profile.MaximumValue) {
			return fmt.Errorf("invalid retained source good value")
		}
	}
	return nil
}

func prepareFreshNativeWorldGoods(ctx context.Context, state State, runtime *rules.RuntimeRules) (*NativeWorldGoodValues, error) {
	if ctx == nil {
		return nil, fmt.Errorf("world goods constructor requires context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if runtime == nil || runtime.NativeGoods == nil {
		return nil, nil
	}
	if state.NativeSourcePreflight || state.NativeGoodValues != nil || state.Revision != 0 || state.EventSequence != 0 || state.RecalculatedTurn != 0 || state.Phase.Turn != 1 || len(state.Units) != 0 || len(state.Cities) != 0 || len(state.Overlays) != 0 || len(state.TradeRoutes) != 0 || state.Topology == nil {
		return nil, fmt.Errorf("world goods values require genuine complete fresh world")
	}
	if err := state.Topology.Validate(); err != nil {
		return nil, err
	}
	width, height := state.Topology.Width, state.Topology.Height
	if width > 1<<20 || height > 1<<20 || width > (1<<20)/height || len(state.Tiles) != width*height {
		return nil, fmt.Errorf("incomplete source goods grid")
	}
	profile := runtime.NativeGoods
	if err := rules.ValidateNativeGoods(profile); err != nil {
		return nil, err
	}
	slots := make(map[string]int, len(profile.Records))
	counts := make([]int, len(profile.Records))
	for n, row := range profile.Records {
		slots[row.ID] = n
	}
	ids := make(map[string]bool, len(state.Tiles))
	positions := make(map[[2]int]bool, len(state.Tiles))
	maximum := 0
	for _, tile := range state.Tiles {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		point := [2]int{tile.X, tile.Y}
		if !physicalBodyToken(tile.ID) || ids[tile.ID] || positions[point] || tile.X < 0 || tile.Y < 0 || tile.X >= width || tile.Y >= height {
			return nil, fmt.Errorf("invalid source goods complete grid")
		}
		ids[tile.ID] = true
		positions[point] = true
		if tile.GoodID == "" {
			continue
		}
		slot, known := slots[tile.GoodID]
		if !known {
			return nil, fmt.Errorf("actual world good missing source record")
		}
		counts[slot]++
		maximum = max(maximum, counts[slot])
	}
	values := &NativeWorldGoodValues{Version: rules.NativeGoodsVersion, RulesHash: state.Rules.ContentHash, Values: make([]NativeGoodValue, len(profile.Records))}
	difference := profile.MaximumValue - profile.MinimumValue
	for n, row := range profile.Records {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		value := profile.MaximumValue + 1
		if counts[n] > 0 {
			value = profile.MinimumValue + (1-float64(counts[n])/float64(maximum))*difference
		}
		values.Values[n] = NativeGoodValue{ID: row.ID, Value: value}
	}
	return values, nil
}

// Alternative to the real fresh economy-world constructor, never a load/query
// repair. World::ComputeGoodsValues is not repeated when ClearGoods runs later.
func InitializeNativeWorldGoods(ctx context.Context, state *State) error {
	if state == nil || state.NativeSourcePreflight || state.Pollution != nil && state.Pollution.Native != nil {
		return fmt.Errorf("world goods constructor cannot repair existing history")
	}
	runtime, err := runtimeRulesForState(*state)
	if err != nil {
		return err
	}
	if runtime == nil || runtime.NativeGoods == nil {
		return ErrNativeEconomyUnavailable
	}
	values, err := prepareFreshNativeWorldGoods(ctx, *state, runtime)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	state.NativeGoodValues = values
	return nil
}

// Canonical-side scalar read only. Choosers never receive the canonical world;
// observed trade intelligence must not use this as a hidden-good census oracle.
func SourceGoodValue(state State, id string) (float64, error) {
	if state.NativeGoodValues == nil {
		return 0, ErrNativeEconomyUnavailable
	}
	if err := validateNativeWorldGoodValues(state); err != nil {
		return 0, err
	}
	for _, row := range state.NativeGoodValues.Values {
		if row.ID == id {
			return row.Value, nil
		}
	}
	return 0, ErrNativeEconomyUnavailable
}
func validateNativeWorldGoodsJSON(raw []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	if token != json.Delim('{') {
		return nil
	}
	seen := false
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return err
		}
		name := token.(string)
		if !strings.EqualFold(name, "native_good_values") {
			continue
		}
		if seen || name != "native_good_values" || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("ambiguous source world goods values")
		}
		seen = true
		var p NativeWorldGoodValues
		if err := json.Unmarshal(value, &p); err != nil {
			return err
		}
	}
	return nil
}
