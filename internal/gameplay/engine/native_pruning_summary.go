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

func readNativePruningSummary[B ~[]byte | ~string](raw B, digest string) (nativePruningSummary, error) {
	if hit, ok := replaycache.LookupTiered(nativePruningSummaries, raw, digest); ok {
		return hit, nil
	}
	b := []byte(raw)
	var cp retail.ScheduleCheckpoint
	if err := json.Unmarshal(b, &cp); err != nil {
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
	nativePruningSummaries.Put(b, digest, s)
	return s, nil
}

// Match the last applicable writer. Null is not a checkpoint and must not
// select an older writer, while a present empty checkpoint must be decoded.
func (w *NativeSourceSchedulerWork) pruningSummary() (nativePruningSummary, error) {
	switch {
	case w.Matching != nil && (w.LastGoalChanges == nil || w.LastGoalChanges.FrameGeneration <= w.Matching.Callback.FrameGeneration):
		if w.Matching.Checkpoint.present {
			return readNativePruningSummary(w.Matching.Checkpoint.raw, w.Matching.Digest)
		}
	case w.Sort != nil && w.LastGoalChanges != nil && w.Sort.Callback == *w.LastGoalChanges:
		if w.Sort.Checkpoint.sealed != nil {
			return readNativePruningSummary(w.Sort.Checkpoint.value().raw, w.Sort.Digest)
		}
	case w.HumanSort != nil && w.LastGoalChanges != nil && w.HumanSort.Callback == *w.LastGoalChanges:
		if w.HumanSort.Checkpoint.present {
			return readNativePruningSummary(w.HumanSort.Checkpoint.raw, w.HumanSort.Digest)
		}
	}
	return nativePruningSummary{}, nil
}
