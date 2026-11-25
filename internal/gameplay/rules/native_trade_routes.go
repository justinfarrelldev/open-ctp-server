package rules

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
)

const NativeTradeRoutesVersion = "ctp2-source-trade-routes-v1"

// Source-direction identities projected onto RECT; not raw MapPoint parity.
const NativeTradeRoutesGeometry = "ctp2-source-direction-rect-trade-grid-v1"

// Explicit compatibility projection, NOT raw MapPoint screen/wrap coordinates.
// Normalized distance is unit-hop distance in this declared eight-direction
// RECT lattice; source tradeutil float/cast arithmetic is retained separately.
// Absent old pins do not select a guessed metric or accurate A* fallback.
const NativeTradeGovernorDistanceVersion = "ctp2-source-rect-projected-governor-distance-v1"

type RuntimeNativeTradeRoutes struct {
	GovernorDistanceVersion string                       `json:"governor_distance_version,omitempty"`
	Lifecycle               *RuntimeNativeTradeLifecycle `json:"lifecycle,omitempty"`
	Version                 string                       `json:"version"`
	Geometry                string                       `json:"geometry"`
	ConstSourceHash         string                       `json:"const_source_hash"`
	CaravanCoefficient      float64                      `json:"caravan_coefficient"`
}

func (p *RuntimeNativeTradeRoutes) UnmarshalJSON(raw []byte) error {
	type plain RuntimeNativeTradeRoutes
	var next plain
	if err := nativeJSONShape(raw, reflect.TypeOf(next)); err != nil {
		return err
	}
	if err := json.Unmarshal(raw, &next); err != nil {
		return err
	}
	value := RuntimeNativeTradeRoutes(next)
	if err := validateNativeTradeRouteProfile(&value); err != nil {
		return err
	}
	*p = value
	return nil
}
func validateNativeTradeRouteProfile(p *RuntimeNativeTradeRoutes) error {
	if p == nil {
		return nil
	}
	if p.Version != NativeTradeRoutesVersion || p.Geometry != NativeTradeRoutesGeometry || !validOriginalAIHash(p.ConstSourceHash) || p.CaravanCoefficient < 0 || math.IsNaN(p.CaravanCoefficient) || math.IsInf(p.CaravanCoefficient, 0) {
		return fmt.Errorf("invalid native trade route source profile")
	}
	if p.GovernorDistanceVersion != "" && p.GovernorDistanceVersion != NativeTradeGovernorDistanceVersion {
		return fmt.Errorf("unsupported native governor distance projection")
	}
	return validateNativeTradeLifecycle(p.Lifecycle)
}
func ImportNativeTradeRoutes(directory string) (*RuntimeNativeTradeRoutes, error) {
	raw, err := os.ReadFile(filepath.Join(directory, "Const.txt"))
	if err != nil {
		return nil, err
	}
	tokens, err := lexOriginalAI("Const.txt", raw)
	if err != nil {
		return nil, err
	}
	seen := false
	p := &RuntimeNativeTradeRoutes{Version: NativeTradeRoutesVersion, Geometry: NativeTradeRoutesGeometry}
	sum := sha256.Sum256(raw)
	p.ConstSourceHash = hex.EncodeToString(sum[:])
	for n, t := range tokens {
		if t.value != "CARAVAN_COEF" {
			continue
		}
		if seen || n+1 >= len(tokens) || tokens[n+1].line != t.line || n+2 < len(tokens) && tokens[n+2].line == t.line {
			return nil, fmt.Errorf("missing/ambiguous native caravan coefficient")
		}
		seen = true
		p.CaravanCoefficient, err = strconv.ParseFloat(tokens[n+1].value, 64)
		if err != nil {
			return nil, err
		}
	}
	if !seen {
		return nil, fmt.Errorf("native caravan coefficient unknown")
	}
	if err := validateNativeTradeRouteProfile(p); err != nil {
		return nil, err
	}
	return p, nil
}
func validateNativeTradeRoutesRuntime(runtime RuntimeRules) error {
	p := runtime.NativeTradeRoutes
	if err := validateNativeTradeRouteProfile(p); err != nil {
		return err
	}
	if p == nil {
		return nil
	}
	if p.Lifecycle != nil {
		if runtime.NativeGoods == nil || runtime.NativeCellObjectsVersion != NativeCellObjectsVersion {
			return fmt.Errorf("native route lifecycle requires retained goods and actual cell objects")
		}
		caps := map[string]bool{}
		for _, row := range p.Lifecycle.Governments {
			caps[row.ID] = true
		}
		for _, government := range runtime.Governments {
			if !caps[government.ID] {
				return fmt.Errorf("native route lifecycle lacks source government cap")
			}
		}
		for _, id := range p.Lifecycle.FreeTradeWonderIDs {
			definition, known := runtime.ProductionDefinition(id)
			if !known || definition.Kind != "wonder" {
				return fmt.Errorf("native route lifecycle free-route wonder outside pinned DB")
			}
		}
	}
	if runtime.NativeEconomy == nil || runtime.NativeEconomy.WorldEcology == nil || runtime.NativeEconomy.PipelineVersion != NativeEconomicPipelineV1 || runtime.NativePhysicalOrderVersion != NativePhysicalOrderVersion || runtime.NativeArmyRosterVersion != NativeArmyRosterVersion || runtime.NativeUnitHealthVersion != NativeUnitHealthVersion || runtime.NativeUnitMovementVersion != NativeUnitMovementVersion {
		return fmt.Errorf("native trade routes require genuine world/pool/army/health/movement construction")
	}
	return nil
}
func validateNativeTradeRoutesJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil {
		return err
	}
	if token != json.Delim('{') {
		return nil
	}
	seen, records := false, false
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		records = records || strings.EqualFold(key.(string), "records")
		if !strings.EqualFold(key.(string), "native_trade_routes") {
			continue
		}
		if seen || key != "native_trade_routes" || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("ambiguous native route profile")
		}
		seen = true
	}
	if seen && records {
		return fmt.Errorf("native trade routes require explicit runtime projection")
	}
	return nil
}
