package engine

import (
	"bytes"
	"encoding/json"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// PostgreSQL JSONB reorders embedded raw objects. Only the explicitly NEW
// source lifecycle profile adopts stable embedded rule bytes; legacy hashes and
// old constructor-only saves keep their historical representation unchanged.
func normalizeNativeLifecycleRules(state *State) error {
	definition := bytes.TrimSpace(state.Rules.Definitions)
	if len(definition) == 0 || definition[0] != '{' {
		return nil
	}
	var declaration struct {
		NativeController json.RawMessage `json:"native_controller"`
	}
	if err := json.Unmarshal(state.Rules.Definitions, &declaration); err != nil {
		return err
	}
	if len(declaration.NativeController) == 0 {
		return nil
	}
	// Never infer capability from field presence or repair a foreign pin. Full
	// closed compilation verifies the actual selected source profile and hash.
	runtime, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	if err != nil {
		return err
	}
	if runtime.NativeController == nil || runtime.NativeController.Version != rules.NativeParticipantLifecycleVersion {
		return nil
	}
	canonical, err := rules.CanonicalDefinitions(state.Rules.Definitions)
	if err != nil {
		return err
	}
	state.Rules.Definitions = canonical
	return nil
}
