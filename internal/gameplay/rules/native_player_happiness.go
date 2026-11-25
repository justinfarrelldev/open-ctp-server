package rules

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"strconv"
)

const NativePlayerHappinessVersion = "ctp2-source-player-happiness-v1"

// Optional exact ordinary player coefficients; missing legacy metadata is not
// an implicit zero duration/effect. This profile grants no mission or callback.
type RuntimeNativePlayerHappiness struct {
	Version               string `json:"version"`
	ConstSourceHash       string `json:"const_source_hash"`
	AssassinationModifier int    `json:"assassination_modifier"`
	AssassinationTimer    int    `json:"assassination_timer"`
}

func (p *RuntimeNativePlayerHappiness) UnmarshalJSON(raw []byte) error {
	type plain RuntimeNativePlayerHappiness
	var next plain
	if err := nativeJSONShape(raw, reflect.TypeOf(next)); err != nil {
		return err
	}
	if err := json.Unmarshal(raw, &next); err != nil {
		return err
	}
	value := RuntimeNativePlayerHappiness(next)
	if err := ValidateNativePlayerHappiness(&value); err != nil {
		return err
	}
	*p = value
	return nil
}
func ValidateNativePlayerHappiness(p *RuntimeNativePlayerHappiness) error {
	if p == nil {
		return nil
	}
	decoded, err := hex.DecodeString(p.ConstSourceHash)
	if p.Version != NativePlayerHappinessVersion || err != nil || len(decoded) != sha256.Size || hex.EncodeToString(decoded) != p.ConstSourceHash || int64(p.AssassinationModifier) < math.MinInt32 || int64(p.AssassinationModifier) > math.MaxInt32 || p.AssassinationTimer < 0 || int64(p.AssassinationTimer) > math.MaxInt32 {
		return fmt.Errorf("invalid source player happiness profile")
	}
	return nil
}
func CompileNativePlayerHappiness(raw []byte) (*RuntimeNativePlayerHappiness, error) {
	tokens, err := lexOriginalAI("Const.txt", raw)
	if err != nil {
		return nil, err
	}
	hash := sha256.Sum256(raw)
	p := &RuntimeNativePlayerHappiness{Version: NativePlayerHappinessVersion, ConstSourceHash: hex.EncodeToString(hash[:])}
	fields := map[string]*int{"ASSASINATION_HAPPINESS_EFFECT": &p.AssassinationModifier, "ASSASINATION_HAPPINESS_EFFECT_TIMER": &p.AssassinationTimer}
	seen := map[string]bool{}
	for n, t := range tokens {
		target := fields[t.value]
		if target == nil {
			continue
		}
		if seen[t.value] || n+1 >= len(tokens) || tokens[n+1].line != t.line || n+2 < len(tokens) && tokens[n+2].line == t.line {
			return nil, fmt.Errorf("missing/duplicate source assassination constant")
		}
		value, err := strconv.ParseInt(tokens[n+1].value, 10, 32)
		if err != nil {
			return nil, err
		}
		*target = int(value)
		seen[t.value] = true
	}
	if len(seen) != len(fields) {
		return nil, fmt.Errorf("incomplete source assassination constants")
	}
	if err := ValidateNativePlayerHappiness(p); err != nil {
		return nil, err
	}
	return p, nil
}
