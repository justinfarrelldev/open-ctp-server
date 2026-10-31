package rules

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

const NativeNuclearAttackVersion = "ctp2-source-nuclear-flight-intent-v1"

// This explicit safe server profile uses CURRENT ordinary flight resources,
// not MAD's reset/unload grant. Target bindings are intents, not past assignments.
type RuntimeNativeNuclearAttack struct {
	Version           string  `json:"version"`
	ConstSourceSHA256 string  `json:"const_source_sha256"`
	NonSpaceFuelCost  float64 `json:"non_space_fuel_cost"`
}

func CompileNativeNuclearAttackPolicy(constSource []byte) (*RuntimeNativeNuclearAttack, error) {
	if len(constSource) == 0 || len(constSource) > 8<<20 {
		return nil, fmt.Errorf("native nuclear constant source bound")
	}
	tokens, err := lexRetailCTP2(string(constSource), "Const.txt")
	if err != nil {
		return nil, err
	}
	found := false
	var value float64
	for i, token := range tokens {
		if token.value != "NON_SPACE_FUEL_COST" {
			continue
		}
		if found || i+1 >= len(tokens) {
			return nil, fmt.Errorf("missing/ambiguous actual nuclear fuel constant")
		}
		found = true
		value, err = strconv.ParseFloat(tokens[i+1].value, 64)
		if err != nil {
			return nil, err
		}
	}
	if !found {
		return nil, fmt.Errorf("actual nuclear fuel constant unavailable")
	}
	digest := sha256.Sum256(constSource)
	p := &RuntimeNativeNuclearAttack{Version: NativeNuclearAttackVersion, ConstSourceSHA256: hex.EncodeToString(digest[:]), NonSpaceFuelCost: value}
	if err := validateNativeNuclearProfile(p); err != nil {
		return nil, err
	}
	return p, nil
}
func validateNativeNuclearProfile(p *RuntimeNativeNuclearAttack) error {
	if p == nil {
		return nil
	}
	if p.Version != NativeNuclearAttackVersion || !validOriginalOrderHash(p.ConstSourceSHA256) || math.IsNaN(p.NonSpaceFuelCost) || math.IsInf(p.NonSpaceFuelCost, 0) || p.NonSpaceFuelCost < 0 || p.NonSpaceFuelCost > math.MaxInt32 || math.Trunc(p.NonSpaceFuelCost) != p.NonSpaceFuelCost {
		return fmt.Errorf("unsupported/unsafe native nuclear flight profile")
	}
	return nil
}
func validateNativeNuclearRuntime(runtime RuntimeRules) error {
	if err := validateNativeNuclearProfile(runtime.NativeNuclearAttack); err != nil {
		return err
	}
	if runtime.NativeNuclearAttack == nil {
		return nil
	}
	if runtime.Movement.RetailMovementVersion != 1 {
		return fmt.Errorf("native nuclear flight requires native movement units")
	}
	if err := ValidateRuntimeOrders(runtime.OrderSchemaVersion, runtime.OrderSourceSHA256, runtime.Orders); err != nil {
		return err
	}
	for _, order := range runtime.Orders {
		if order.ID == "ORDER_MOVE" {
			if order.EventName != "" || order.Gold != 0 || order.Move != 100 || order.Range != nil || order.IsTeleport || len(order.UnitPretest) != 1 || order.UnitPretest[0] != "None" || len(order.TargetPretest) != 1 || order.TargetPretest[0] != "MovePosition" {
				return fmt.Errorf("native nuclear flight MOVE record does not close")
			}
			return nil
		}
	}
	return fmt.Errorf("native nuclear flight MOVE record missing")
}
func validateNativeNuclearAttackJSON(raw []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return nil
	}
	seen := false
	records := false
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return err
		}
		if strings.EqualFold(key.(string), "records") {
			records = true
		}
		if !strings.EqualFold(key.(string), "native_nuclear_attack") {
			continue
		}
		if seen || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("duplicate/null native nuclear profile")
		}
		seen = true
		d := json.NewDecoder(bytes.NewReader(value))
		token, err := d.Token()
		if err != nil || token != json.Delim('{') {
			return fmt.Errorf("native nuclear profile must be object")
		}
		fields := map[string]bool{}
		for d.More() {
			key, err := d.Token()
			if err != nil {
				return err
			}
			name := strings.ToLower(key.(string))
			var field json.RawMessage
			if err := d.Decode(&field); err != nil {
				return err
			}
			if fields[name] || bytes.Equal(bytes.TrimSpace(field), []byte("null")) {
				return fmt.Errorf("duplicate/null native nuclear coefficient")
			}
			fields[name] = true
		}
		for _, name := range []string{"version", "const_source_sha256", "non_space_fuel_cost"} {
			if !fields[name] {
				return fmt.Errorf("missing native nuclear source field")
			}
		}
		d = json.NewDecoder(bytes.NewReader(value))
		d.DisallowUnknownFields()
		var p RuntimeNativeNuclearAttack
		if err := d.Decode(&p); err != nil {
			return err
		}
		if err := validateNativeNuclearProfile(&p); err != nil {
			return err
		}
	}
	if seen && records {
		return fmt.Errorf("native nuclear flight requires explicit runtime projection")
	}
	return nil
}

func CloneNativeNuclearAttack(profile *RuntimeNativeNuclearAttack) *RuntimeNativeNuclearAttack {
	if profile == nil {
		return nil
	}
	copy := *profile
	return &copy
}
