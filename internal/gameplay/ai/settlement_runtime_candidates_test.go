package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

func TestSettlementRuntimeRawCandidatesAreOwnedAndNeverSelectionBoosted(t *testing.T) {
	in, p, _ := schedulerRuntimeBirth(t)
	ctx := context.Background()
	memory, err := SettlementHistoryFromWork(ctx, in)
	if err != nil || memory == nil {
		t.Fatal(err)
	}
	inputBefore, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	historyBefore, err := json.Marshal(memory)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := PlanSettlementFromEventMemory(ctx, in, *memory, p.settlement)
	if err != nil || len(plan.Selection.Targets) == 0 {
		t.Fatal(err)
	}
	target := plan.Selection.Targets[0]
	index := -1
	for i, c := range plan.Candidates {
		if c.ID == target.ID {
			index = i
			break
		}
	}
	if index < 0 || plan.Candidates[index].Value == nil || *plan.Candidates[index].Value != 1300 || target.Value != 1302 {
		t.Fatal("source raw score and continent selection boost conflated", plan.Candidates, target)
	}
	*plan.Candidates[index].Value = -999
	*plan.Candidates[index].ContinentID = 999
	plan.Candidates[index].ID = "mutated-result"
	// Mutating caller-owned raw result must not change current observer facts,
	// accepted historical memory, independent target scalars or another query.
	inputAfter, _ := json.Marshal(in)
	historyAfter, _ := json.Marshal(memory)
	if !bytes.Equal(inputBefore, inputAfter) || !bytes.Equal(historyBefore, historyAfter) || plan.Selection.Targets[0].Value != 1302 {
		t.Fatal("raw candidate result aliases observer/history/selection")
	}
	again, err := PlanObservedSettlement(ctx, in, &memory.State, retail.SettlementPolicy{MinimumScore: 1, MinimumDistance: 2})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range again.Candidates {
		if c.ID == target.ID {
			found = c.Value != nil && *c.Value == 1300 && c.ContinentID != nil && *c.ContinentID != 999
		}
	}
	if !found {
		t.Fatal("mutated result contaminated subsequent native score")
	}
}
