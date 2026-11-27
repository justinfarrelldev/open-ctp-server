package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"strings"
	"testing"
)

func TestHistoricalCompletionReplayRequiresBothExactBoundaries(t *testing.T) {
	prev := &NativeSourceMatchingPass{Checkpoint: freezePassCheckpoint([]byte("before")), Digest: strings.Repeat("a", 64)}
	end := &NativeSourceMatchingPass{Checkpoint: freezePassCheckpoint([]byte("after")), Digest: strings.Repeat("b", 64), Completion: &NativeSourceMatchingCompletion{TaskIDs: []string{"task"}}}
	id := retail.ScheduleIdentity{GameID: 5}
	removed := []string{"army"}
	var c completionReplayCache
	c.remember(prev, end, id, "goal", removed)
	if !c.matches(prev, end, id, "goal", removed) {
		t.Fatal("missing proven transition")
	}
	setPassByte(&end.Checkpoint, 0, 'X')
	if c.matches(prev, end, id, "goal", removed) {
		t.Fatal("changed terminal accepted")
	}
	setPassByte(&end.Checkpoint, 0, 'a')
	removed[0] = "other"
	if c.matches(prev, end, id, "goal", removed) {
		t.Fatal("changed deaths accepted")
	}
	removed[0] = "army"
	end.Completion.TaskIDs[0] = "other"
	if c.matches(prev, end, id, "goal", removed) {
		t.Fatal("changed tasks accepted")
	}
	end.Completion.TaskIDs[0] = "task"
	setPassByte(&prev.Checkpoint, 0, 'X')
	if c.matches(prev, end, id, "goal", removed) {
		t.Fatal("changed predecessor accepted")
	}
}
