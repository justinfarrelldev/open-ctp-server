package engine

import (
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const NativeAdvanceKnowledgeVersion = rules.NativeAdvanceKnowledgeVersion

// Advances::m_total_cost counts raw DB costs at acquisition, not science paid,
// current discovery count, or a reconstructed sum over current owned IDs.
// No revocation subtracts from this historical total (Advances.cpp398–433).
type NativeAdvanceKnowledgeHistory struct {
	Version string `json:"version"`
	Total   int32  `json:"total"`
}

func (h *NativeAdvanceKnowledgeHistory) UnmarshalJSON(raw []byte) error {
	type plain NativeAdvanceKnowledgeHistory
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	if next.Version != NativeAdvanceKnowledgeVersion || next.Total < 0 {
		return fmt.Errorf("invalid native advance knowledge history")
	}
	*h = NativeAdvanceKnowledgeHistory(next)
	return nil
}

func cloneNativeAdvanceKnowledge(h *NativeAdvanceKnowledgeHistory) *NativeAdvanceKnowledgeHistory {
	if h == nil {
		return nil
	}
	next := *h
	return &next
}

func nativeAdvanceKnowledgeSelected(runtime *rules.RuntimeRules) bool {
	return runtime != nil && runtime.NativeAdvanceKnowledgeVersion == rules.NativeAdvanceKnowledgeVersion
}

func validateNativeAdvanceKnowledge(nation Nation, runtime *rules.RuntimeRules) error {
	if nation.NativeEconomy == nil || nation.NativeEconomy.Knowledge == nil {
		return nil
	}
	h := nation.NativeEconomy.Knowledge
	if !nativeAdvanceKnowledgeSelected(runtime) || h.Version != NativeAdvanceKnowledgeVersion || h.Total < 0 {
		return fmt.Errorf("unbound native advance knowledge history")
	}
	return nil
}

func nativeAdvanceKnowledgeHeader(state State, nation Nation, runtime *rules.RuntimeRules) error {
	p := nation.NativeEconomy
	if p == nil || p.Knowledge == nil {
		return ErrNativeEconomyUnavailable
	}
	player, known := playerByIDValue(state, p.OwnerID)
	if !known || runtime == nil || runtime.ContentHash != state.Rules.ContentHash || player.NationID != nation.ID || p.NationID != nation.ID || p.Version != rules.NativeEconomyVersionV2 || p.RulesHash != state.Rules.ContentHash || p.CreatedTurn < 0 || p.Turn < p.CreatedTurn || p.Turn > state.Phase.Turn {
		return fmt.Errorf("unbound native advance knowledge owner/history")
	}
	return validateNativeAdvanceKnowledge(nation, runtime)
}

func addNativeAdvanceKnowledge(total int32, advance rules.RuntimeAdvanceDefinition) (int32, error) {
	if total < 0 || advance.Cost < 0 || int64(advance.Cost) > math.MaxInt32-int64(total) {
		return 0, fmt.Errorf("native advance knowledge source32 overflow")
	}
	return total + int32(advance.Cost), nil
}

// Called before the actual shared append. Duplicate GiveAdvance is a no-op;
// unknown old history is never hydrated from the current owned-ID set.
func recordNativeAdvanceKnowledge(state *State, nation *Nation, advance rules.RuntimeAdvanceDefinition, runtime *rules.RuntimeRules) error {
	if !nativeAdvanceKnowledgeSelected(runtime) {
		return nil
	}
	if state == nil || nation == nil || state.NativeSourcePreflight {
		return ErrNativeSourceFrameUnavailable
	}
	if containsString(nation.Advances, advance.ID) {
		return nil
	}
	if nation.NativeEconomy == nil || nation.NativeEconomy.Knowledge == nil {
		return ErrNativeEconomyUnavailable
	}
	if err := nativeAdvanceKnowledgeHeader(*state, *nation, runtime); err != nil {
		return err
	}
	pinned, known := runtime.Advance(advance.ID)
	if !known || pinned.Cost != advance.Cost {
		return fmt.Errorf("native advance acquisition outside pinned DB")
	}
	total, err := addNativeAdvanceKnowledge(nation.NativeEconomy.Knowledge.Total, advance)
	if err != nil {
		return err
	}
	// Own only the changed path; unrelated city/year histories remain read-only.
	next := *nation.NativeEconomy
	next.Knowledge = cloneNativeAdvanceKnowledge(next.Knowledge)
	next.Knowledge.Total = total
	nation.NativeEconomy = &next
	return nil
}

// A read of retained own history only. Missing history remains unknown even if
// every currently owned advance and its immutable current price is available.
func SourceAdvanceKnowledgeCost(state State, actor string) (int32, bool, error) {
	if state.NativeSourcePreflight {
		return 0, false, ErrNativeSourceFrameUnavailable
	}
	runtime, err := readOnlyRuntimeForState(state)
	if err != nil {
		return 0, false, err
	}
	nation := nationForID(&state, nationForPlayer(state, actor))
	if nation == nil {
		return 0, false, ErrNativeEconomyUnavailable
	}
	if !nativeAdvanceKnowledgeSelected(runtime) || nation.NativeEconomy == nil || nation.NativeEconomy.Knowledge == nil {
		return 0, false, nil
	}
	if err := nativeAdvanceKnowledgeHeader(state, *nation, runtime); err != nil {
		return 0, false, err
	}
	return nation.NativeEconomy.Knowledge.Total, true, nil
}
