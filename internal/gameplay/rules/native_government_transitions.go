package rules

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
)

const NativeGovernmentTransitionsVersion = "ctp2-source-government-transitions-v1"

type RuntimeNativeGovernmentTransitions struct {
	Version         string `json:"version"`
	ConstSourceHash string `json:"const_source_hash"`
	MaxChangeTurns  int    `json:"max_change_turns"`
}

func (p *RuntimeNativeGovernmentTransitions) UnmarshalJSON(raw []byte) error {
	type plain RuntimeNativeGovernmentTransitions
	var next plain
	if err := nativeJSONShape(raw, reflect.TypeOf(next)); err != nil {
		return err
	}
	if err := json.Unmarshal(raw, &next); err != nil {
		return err
	}
	value := RuntimeNativeGovernmentTransitions(next)
	if err := ValidateNativeGovernmentTransitions(&value); err != nil {
		return err
	}
	*p = value
	return nil
}
func ValidateNativeGovernmentTransitions(p *RuntimeNativeGovernmentTransitions) error {
	if p == nil {
		return nil
	}
	hash, err := hex.DecodeString(p.ConstSourceHash)
	if p.Version != NativeGovernmentTransitionsVersion || err != nil || len(hash) != sha256.Size || hex.EncodeToString(hash) != p.ConstSourceHash || p.MaxChangeTurns < 1 || int64(p.MaxChangeTurns) > math.MaxInt32 {
		return fmt.Errorf("invalid source government transition profile")
	}
	return nil
}
func validateNativeGovernmentTransitionsRuntime(r RuntimeRules) error {
	if r.NativeGovernmentTransitions == nil {
		return nil
	}
	if err := ValidateNativeGovernmentTransitions(r.NativeGovernmentTransitions); err != nil {
		return err
	}
	if r.NativeSourceEventsVersion != NativeSourceEventsVersion || r.NativeController == nil || r.NativeController.Version != NativeParticipantLifecycleVersion || len(r.NativeController.GovernmentOrder) < 2 || r.NativeEconomy == nil || r.NativeEconomy.Version != NativeEconomyVersionV2 || r.NativeEconomy.PipelineVersion != NativeEconomicPipelineV1 {
		return fmt.Errorf("source government transitions require genuine participant and economic pipeline")
	}
	return nil
}
func validateNativeGovernmentTransitionsJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil {
		return err
	}
	if token != json.Delim('{') {
		return fmt.Errorf("source government profile requires object")
	}
	seen := false
	for d.More() {
		token, err = d.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err = d.Decode(&value); err != nil {
			return err
		}
		key := token.(string)
		if !strings.EqualFold(key, "native_government_transitions") {
			continue
		}
		var p RuntimeNativeGovernmentTransitions
		if seen || key != "native_government_transitions" || json.Unmarshal(value, &p) != nil {
			return fmt.Errorf("ambiguous source government transition profile")
		}
		seen = true
	}
	return nil
}

func CompileNativeGovernmentTransitions(raw []byte) (*RuntimeNativeGovernmentTransitions, error) {
	tokens, err := lexOriginalAI("Const.txt", raw)
	if err != nil {
		return nil, err
	}
	hash := sha256.Sum256(raw)
	p := &RuntimeNativeGovernmentTransitions{Version: NativeGovernmentTransitionsVersion, ConstSourceHash: hex.EncodeToString(hash[:])}
	seen := false
	for i, t := range tokens {
		if t.value != "MAX_GOVERNMENT_CHANGE_TURNS" {
			continue
		}
		if seen || i+1 >= len(tokens) || tokens[i+1].line != t.line || i+2 < len(tokens) && tokens[i+2].line == t.line {
			return nil, fmt.Errorf("missing/duplicate source government delay constant")
		}
		value, err := strconv.ParseInt(tokens[i+1].value, 10, 32)
		if err != nil {
			return nil, fmt.Errorf("invalid source government delay constant")
		}
		p.MaxChangeTurns = int(value)
		seen = true
	}
	if !seen {
		return nil, fmt.Errorf("missing source government delay constant")
	}
	if err := ValidateNativeGovernmentTransitions(p); err != nil {
		return nil, err
	}
	return p, nil
}
