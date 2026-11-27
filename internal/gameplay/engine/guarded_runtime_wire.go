package engine

import (
	"encoding/json"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Only the immutable wire string can travel with a world guard. The comparison
// key is never published through State, even as an execution-only field.
type guardRuntimeEncoding struct {
	key  rules.RuntimeRules
	wire string
}

func guardRuntimeWire(r *rules.RuntimeRules) string {
	if r == nil {
		return ""
	}
	entry := recentValidationRules.Load()
	if entry == nil || len(entry.definitions) < 64<<10 || len(entry.definitions) > maxGuardPinBytes {
		return ""
	}
	entry.guardOnce.Do(func() {
		raw, err := json.Marshal(entry.graph)
		if err == nil && len(raw) >= 64<<10 && len(raw) <= maxGuardPinBytes {
			entry.guard = &guardRuntimeEncoding{key: rules.CloneRuntimeRules(*entry.graph), wire: string(raw)}
		}
	})
	if g := entry.guard; g != nil && rules.SameRuntimeEncodingInput(&g.key, r) {
		return g.wire
	}
	return ""
}

func matchesGuardRuntimeWire(want string, r *rules.RuntimeRules) (bool, error) {
	if wire := guardRuntimeWire(r); wire != "" {
		return wire == want, nil
	}
	// Different Go values can encode identically (omitempty, UTF-8, raw JSON).
	raw, err := json.Marshal(r)
	return err == nil && string(raw) == want, err
}
