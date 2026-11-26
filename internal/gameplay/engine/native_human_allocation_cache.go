package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/replaycache"
)

// Cached allocation is a pure calculation, not authority for a callback,
// command, or work revision. Identity is checked separately from raw bytes.
var humanAllocationReplays replaycache.Tiered[nativeSourceHumanAllocation]

// SortAllocation and MatchResources may produce different results on the same
// input. A successful matching replay is never a validated Sort result.
var humanSortReplays replaycache.Tiered[nativeSourceHumanAllocation]

func cloneHumanAllocation(cp nativeSourceHumanAllocation) nativeSourceHumanAllocation {
	cp.Input, cp.Allocation = retail.CloneAllocationReplay(cp.Input, cp.Allocation)
	return cp
}
func cachedHumanAllocation(p *NativeSourceMatchingPass, id retail.ScheduleIdentity) (nativeSourceHumanAllocation, bool) {
	cp, ok := humanAllocationReplays.Get(p.Checkpoint, p.Digest)
	if !ok || cp.Identity != id {
		return nativeSourceHumanAllocation{}, false
	}
	return cloneHumanAllocation(cp), true
}
func rememberHumanAllocation(p *NativeSourceMatchingPass, cp nativeSourceHumanAllocation) {
	humanAllocationReplays.Put(p.Checkpoint, p.Digest, cloneHumanAllocation(cp))
}
