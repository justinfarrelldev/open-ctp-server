package rules

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

const OriginalAIRetainedStrategyVersion = "ctp2-source-retained-strategy-v1"
const MaxRetainedStrategyBytes = 1 << 20
const MaxRetainedStrategyRecords = 65536

// This is static strategy composition, NOT a game/actor-bound controller work
// checkpoint or authority to select active strategy/advance turn phases.
type OriginalAIRetainedStrategy struct {
	Version     string   `json:"version"`
	CatalogHash string   `json:"catalog_hash"`
	Base        string   `json:"base"`
	Overlays    []string `json:"overlays"`
}

func validateRetainedStrategy(state OriginalAIRetainedStrategy) error {
	hash, err := hex.DecodeString(state.CatalogHash)
	if state.Version != OriginalAIRetainedStrategyVersion || err != nil || len(hash) != 32 || state.CatalogHash != strings.ToLower(state.CatalogHash) || strings.TrimSpace(state.Base) == "" || len(state.Base) > 512 || state.Overlays == nil || len(state.Overlays) > MaxRetainedStrategyRecords {
		return fmt.Errorf("invalid retained source strategy checkpoint")
	}
	seen := make(map[string]bool, len(state.Overlays))
	for _, id := range state.Overlays {
		key := strings.ToLower(id)
		if strings.TrimSpace(id) == "" || len(id) > 512 || seen[key] {
			return fmt.Errorf("invalid/duplicate retained source overlay")
		}
		seen[key] = true
	}
	return nil
}
func EncodeRetainedStrategy(state OriginalAIRetainedStrategy) ([]byte, error) {
	if err := validateRetainedStrategy(state); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(state)
	if err != nil {
		return nil, err
	}
	if len(raw) > MaxRetainedStrategyBytes {
		return nil, fmt.Errorf("retained source strategy exceeds byte bound")
	}
	return raw, nil
}
func DecodeRetainedStrategy(raw []byte) (OriginalAIRetainedStrategy, error) {
	var state OriginalAIRetainedStrategy
	if len(raw) == 0 || len(raw) > MaxRetainedStrategyBytes {
		return state, fmt.Errorf("invalid retained source strategy bytes")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&state); err != nil {
		return OriginalAIRetainedStrategy{}, err
	}
	canonical, err := EncodeRetainedStrategy(state)
	if err != nil {
		return OriginalAIRetainedStrategy{}, err
	}
	if !bytes.Equal(raw, canonical) {
		return OriginalAIRetainedStrategy{}, fmt.Errorf("noncanonical/duplicate/unknown retained source strategy bytes")
	}
	return state, nil
}
func (p *OriginalAIProgram) NewRetainedStrategy(base string) (OriginalAIRetainedStrategy, error) {
	id, known := p.recordIdentity("Strategy", base)
	if !known {
		return OriginalAIRetainedStrategy{}, fmt.Errorf("retained source base unavailable")
	}
	state := OriginalAIRetainedStrategy{Version: OriginalAIRetainedStrategyVersion, CatalogHash: p.ContentHash(), Base: id, Overlays: []string{}}
	// Strategy(base, nil) can fail only while resolving this exact inheritance
	// chain; its subsequent field copy/merge cannot fail and is discarded here.
	// Keep the defensive missing-parent/cycle checks without materializing it.
	if _, err := p.chain("Strategy", state.Base); err != nil {
		return OriginalAIRetainedStrategy{}, err
	}
	return state, nil
}

// AdvanceRetainedStrategyIdentity computes the same retained checkpoint when
// the caller needs only its identity and not the effective field values.
func (p *OriginalAIProgram) AdvanceRetainedStrategyIdentity(previous OriginalAIRetainedStrategy, overlays []string) (OriginalAIRetainedStrategy, error) {
	next, err := p.prepareRetainedStrategyTransition(previous, overlays)
	if err != nil {
		return OriginalAIRetainedStrategy{}, err
	}
	// Strategy's only remaining error paths are inheritance lookups; preserve
	// their order without building and discarding the effective field graph.
	if _, err := p.chain("Strategy", next.Base); err != nil {
		return OriginalAIRetainedStrategy{}, err
	}
	for _, id := range next.Overlays {
		if _, err := p.chain("Strategy", id); err != nil {
			return OriginalAIRetainedStrategy{}, err
		}
	}
	return next, nil
}

// AdvanceRetainedStrategy implements NextStrategicState/ComputeCurrentStrategy:
// MERGE into previous strategy, never SetStrategy(default) each turn. The base's
// optional masks remain fixed. An empty candidate list retains every value.
//
// Generated merges overwrite independent scalar/block/keyed/prefix slots, never
// append keyed or optional arrays; Government capacity only grows to max source
// length. Thus repeating one complete inherited overlay transform erases its
// previous writes: retaining ONLY LAST occurrence preserves exact final values,
// array shapes and masks. This bounds history by distinct pinned strategy IDs,
// not game length. It is not a policy-priority sort or removal of stale effects.
func (p *OriginalAIProgram) AdvanceRetainedStrategy(previous OriginalAIRetainedStrategy, overlays []string) (OriginalAIRetainedStrategy, *OriginalAIEffectiveRecord, error) {
	next, err := p.prepareRetainedStrategyTransition(previous, overlays)
	if err != nil {
		return OriginalAIRetainedStrategy{}, nil, err
	}
	result, err := p.Strategy(next.Base, next.Overlays)
	if err != nil {
		return OriginalAIRetainedStrategy{}, nil, err
	}
	return next, result, nil
}

func (p *OriginalAIProgram) prepareRetainedStrategyTransition(previous OriginalAIRetainedStrategy, overlays []string) (OriginalAIRetainedStrategy, error) {
	var zero OriginalAIRetainedStrategy
	if p == nil || previous.CatalogHash != p.ContentHash() {
		return zero, fmt.Errorf("foreign retained source strategy catalog")
	}
	if err := validateRetainedStrategy(previous); err != nil {
		return zero, err
	}
	if len(overlays) > MaxRetainedStrategyRecords {
		return zero, fmt.Errorf("retained source overlay batch exceeds bound")
	}
	// Only canonical identity is read here. The actual composer below still
	// resolves/owns every field; cloning full records for these checks is waste.
	base, known := p.recordIdentity("Strategy", previous.Base)
	if !known || base != previous.Base {
		return zero, fmt.Errorf("noncanonical/unavailable retained source base")
	}
	combined := make([]string, 0, len(previous.Overlays)+len(overlays))
	for _, id := range previous.Overlays {
		recordID, known := p.recordIdentity("Strategy", id)
		if !known || recordID != id {
			return zero, fmt.Errorf("noncanonical/unavailable retained source overlay")
		}
		combined = append(combined, id)
	}
	for _, id := range overlays {
		recordID, known := p.recordIdentity("Strategy", id)
		if !known {
			return zero, fmt.Errorf("unavailable next source overlay")
		}
		combined = append(combined, recordID)
	}
	seen := make(map[string]bool, len(combined))
	retained := make([]string, 0, len(combined))
	for i := len(combined) - 1; i >= 0; i-- {
		if !seen[combined[i]] {
			seen[combined[i]] = true
			retained = append(retained, combined[i])
		}
	}
	for i, j := 0, len(retained)-1; i < j; i, j = i+1, j-1 {
		retained[i], retained[j] = retained[j], retained[i]
	}
	next := OriginalAIRetainedStrategy{Version: previous.Version, CatalogHash: previous.CatalogHash, Base: previous.Base, Overlays: retained}
	if _, err := EncodeRetainedStrategy(next); err != nil {
		return zero, err
	}
	return next, nil
}
