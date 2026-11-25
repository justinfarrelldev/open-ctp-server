package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"sync"
)

// Retain only immutable results of the pure human Match_Resources(false)
// kernel. Nothing here admits a callback, work revision or command. Digest
// selects a bucket; only identical canonical bytes and identity can hit.
var humanAllocationReplays struct {
	sync.RWMutex
	entries [64]struct {
		raw    string
		digest string
		cp     nativeSourceHumanAllocation
	}
}

func replayBucket(digest string) int {
	return (int(digest[0])*31 + int(digest[1])) % len(humanAllocationReplays.entries)
}
func cloneHumanAllocation(cp nativeSourceHumanAllocation) nativeSourceHumanAllocation {
	cp.Input, cp.Allocation = retail.CloneAllocationReplay(cp.Input, cp.Allocation)
	return cp
}
func cachedHumanAllocation(p *NativeSourceMatchingPass, id retail.ScheduleIdentity) (nativeSourceHumanAllocation, bool) {
	humanAllocationReplays.RLock()
	entry := humanAllocationReplays.entries[replayBucket(p.Digest)]
	humanAllocationReplays.RUnlock()
	if entry.digest == p.Digest && entry.cp.Identity == id && entry.raw == string(p.Checkpoint) {
		return cloneHumanAllocation(entry.cp), true
	}
	return nativeSourceHumanAllocation{}, false
}
func rememberHumanAllocation(p *NativeSourceMatchingPass, cp nativeSourceHumanAllocation) {
	raw, owned := string(p.Checkpoint), cloneHumanAllocation(cp)
	humanAllocationReplays.Lock()
	defer humanAllocationReplays.Unlock()
	entry := &humanAllocationReplays.entries[replayBucket(p.Digest)]
	entry.raw, entry.digest, entry.cp = raw, p.Digest, owned
}
