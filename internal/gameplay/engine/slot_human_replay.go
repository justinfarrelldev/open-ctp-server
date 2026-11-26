package engine

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

// Within one validateMatchingWork, a pass is read as predecessor, successor
// and current/history row. These exact records and their dependencies cannot
// change in that synchronous background scan. Reference and writer checks
// still run at each use. Never retain replay across slots, polls or mutations.
type slotHumanReplay struct {
	entries [4]struct {
		pass *NativeSourceMatchingPass
		read humanAllocationRead
	}
	next int
}

func (v *nativeSchedulerReferenceValidator) readHumanPass(ctx context.Context, p *NativeSourceMatchingPass, id retail.ScheduleIdentity) (humanAllocationRead, error) {
	cache := v.humanReplay
	if cache == nil || ctx != context.Background() || p == nil {
		return readHumanMatching(ctx, p, id)
	}
	for i := range cache.entries {
		entry := &cache.entries[i]
		if entry.pass == p && entry.read.replay.Identity == id {
			return entry.read, nil
		}
	}
	read, err := readHumanMatching(ctx, p, id)
	if err == nil {
		read.cached = true
		entry := &cache.entries[cache.next]
		entry.pass, entry.read = p, read
		cache.next = (cache.next + 1) % len(cache.entries)
	}
	return read, err
}
