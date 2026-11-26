package service

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
	"testing"
)

func TestCommittedDecodeHintWindow(t *testing.T) {
	d := new(BatchedAIDriver)
	s, err := engine.PrepareBatchStateSnapshot(testState())
	if err != nil {
		t.Fatal(err)
	}
	a := store.Aggregate{GameID: 3, Revision: 9}
	d.retainDecodeHint(a, s, 1024)
	if d.decodeHintFor(a) == nil {
		t.Fatal("committed hint unavailable")
	}
	for _, other := range []store.Aggregate{{GameID: 4, Revision: 9}, {GameID: 3, Revision: 10}} {
		if d.decodeHintFor(other) != nil {
			t.Fatal("consulted unrelated hint")
		}
	}
	d.retainDecodeHint(a, s, 65<<20)
	if d.decodeHintFor(a) != nil {
		t.Fatal("unbounded window")
	}
}
