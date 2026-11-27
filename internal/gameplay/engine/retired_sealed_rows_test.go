package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"testing"
)

func TestRetiredPrefixOwnsSealedRowWitnesses(t *testing.T) {
	rows := matchingHistory{archiveMatchingRaw(&NativeSourceMatchingPass{Digest: "one", Checkpoint: freezePassCheckpoint([]byte{1})}), archiveMatchingRaw(&NativeSourceMatchingPass{Digest: "two", Checkpoint: freezePassCheckpoint([]byte{2})})}
	input := rows.rows()
	e := &retiredFoundingReplay{passes: cloneRetiredFoundingPrefix(input)}
	entries := [32]*retiredFoundingReplay{e}
	id := retail.ScheduleIdentity{}
	if longestRetiredPrefix(entries, id, input, nil, rows) != e || e.seals.Load() == nil {
		t.Fatal("exact match did not bind a sealed prefix")
	}
	first := e.seals.Load()
	if longestRetiredPrefix(entries, id, input, nil, rows) != e || e.seals.Load() != first {
		t.Fatal("remeasured identical sealed prefix")
	}
	old := *rows[0]
	*rows[0] = *archiveMatchingRaw(&NativeSourceMatchingPass{Digest: "one", Checkpoint: freezePassCheckpoint([]byte{9})})
	if longestRetiredPrefix(entries, id, rows.rows(), nil, rows) != nil {
		t.Fatal("accepted a replacement with the same digest")
	}
	*rows[0] = old
	if longestRetiredPrefix(entries, id, rows.rows(), []NativeSourceAgentDeath{}, rows) != nil {
		t.Fatal("sealed matching evidence admitted changed deaths")
	}
	other := cloneRetiredFoundingPrefix(input)
	other[1].Callback.Actor = "foreign"
	if longestRetiredPrefix(entries, id, other, nil, rows) != nil {
		t.Fatal("applied receipt to an unbound input")
	}
}
