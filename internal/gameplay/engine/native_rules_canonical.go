package engine

import (
	"bytes"
	"encoding/json"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// PostgreSQL JSONB reorders embedded raw objects. Only the selected source
// lifecycle profile adopts stable bytes; old constructor/legacy bytes remain.
// The bounded owned memo matches EXACT input bytes AND hash, never revision or
// field presence. First admission and unsupported/malformed errors are unchanged.
func normalizeNativeLifecycleRules(state *State) error {
	raw, hash := state.Rules.Definitions, state.Rules.ContentHash
	if canonical, known := nativeRulesNormalizationMemo.get(raw, hash); known {
		if canonical != nil {
			state.Rules.Definitions = canonical
		}
		return nil
	}
	canonical, err := normalizeNativeRuleBytes(raw, hash)
	if err != nil {
		return err
	}
	nativeRulesNormalizationMemo.put(raw, hash, canonical)
	if canonical != nil {
		state.Rules.Definitions = canonical
	}
	return nil
}

// Nil means preserve the original legacy byte representation, not a profile or
// knownness grant. This is the former selector/closed compilation exactly; newer
// profile selection must be implemented and verified as its own mechanics change.
func normalizeNativeRuleBytes(raw []byte, hash string) ([]byte, error) {
	definition := bytes.TrimSpace(raw)
	if len(definition) == 0 || definition[0] != '{' {
		return nil, nil
	}
	var declaration struct {
		NativeController json.RawMessage `json:"native_controller"`
	}
	if err := json.Unmarshal(raw, &declaration); err != nil {
		return nil, err
	}
	if len(declaration.NativeController) == 0 {
		return nil, nil
	}
	runtime, err := rules.CompileRuntime(raw, hash)
	if err != nil {
		return nil, err
	}
	if runtime.NativeController == nil || runtime.NativeController.Version != rules.NativeParticipantLifecycleVersion {
		return nil, nil
	}
	return rules.CanonicalDefinitions(raw)
}
