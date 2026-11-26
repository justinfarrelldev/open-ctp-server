package engine

import (
	"encoding/json"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/replaycache"
)

// Only the numerical projection used for the live scheduler quota checks.
// Neither the quota maps nor the matching transition itself are admitted here.
type nativePruningSummary struct {
	counts  map[string]int32
	highest int64
}

// One current checkpoint per country plus the adjacent human passes. Cache
// successful decodes only; the digest selects candidates, never validates one.
var nativePruningSummaries = replaycache.NewTiered[nativePruningSummary](16, 256<<10)

func readNativePruningSummary(raw []byte, digest string) (nativePruningSummary, error) {
	if hit, ok := nativePruningSummaries.Get(raw, digest); ok {
		return hit, nil
	}
	var cp retail.ScheduleCheckpoint
	if err := json.Unmarshal(raw, &cp); err != nil {
		return nativePruningSummary{}, err
	}
	s := nativePruningSummary{highest: int64(cp.Allocation.HighestUndercommitted)}
	if len(cp.Allocation.PrunedGoalIDs) > 0 {
		s.counts = make(map[string]int32)
		for _, id := range cp.Allocation.PrunedGoalIDs {
			for _, g := range cp.Input.Goals {
				if id == g.ID {
					s.counts[g.TypeID]++
				}
			}
		}
	}
	nativePruningSummaries.Put(raw, digest, s)
	return s, nil
}
