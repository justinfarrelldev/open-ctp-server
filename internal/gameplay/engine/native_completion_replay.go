package engine

import (
	"slices"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/replaycache"
)

// Only the deterministic retained-cycle transition is reusable. The caller
// independently validates the predecessor, callback, founding, policy and
// actual deaths before comparing these kernel inputs and outputs.
type completionReplay struct {
	identity               retail.ScheduleIdentity
	goal, terminal, digest string
	removed, tasks         []string
}
type completionReplayCache struct {
	entries replaycache.Exact[completionReplay]
}

var historicalCompletions completionReplayCache

func (c *completionReplayCache) matches(prev, end *NativeSourceMatchingPass, id retail.ScheduleIdentity, goal string, removed []string) bool {
	e, ok := c.entries.Get(prev.Checkpoint, prev.Digest)
	return ok && e.identity == id && e.goal == goal && e.digest == end.Digest && e.terminal == string(end.Checkpoint) && slices.Equal(e.removed, removed) && slices.Equal(e.tasks, end.Completion.TaskIDs)
}
func (c *completionReplayCache) remember(prev, end *NativeSourceMatchingPass, id retail.ScheduleIdentity, goal string, removed []string) {
	if !replaycache.Eligible(prev.Checkpoint, prev.Digest) || !replaycache.Eligible(end.Checkpoint, end.Digest) {
		return
	}
	c.entries.Put(prev.Checkpoint, prev.Digest, completionReplay{identity: id, goal: goal, terminal: string(end.Checkpoint), digest: end.Digest, removed: slices.Clone(removed), tasks: slices.Clone(end.Completion.TaskIDs)})
}
