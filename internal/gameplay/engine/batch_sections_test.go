package engine

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/stateparts"
)

func TestBatchSectionsMatchColdDiff(t *testing.T) {
	a := richState()
	b := richState()
	b.Cities[0].Name = "changed\xff"
	b.Units[0].Movement++
	run := func(s State) (*stateparts.World, []byte) {
		t.Helper()
		snap, e := PrepareBatchStateSnapshot(s)
		if e != nil {
			t.Fatal(e)
		}
		w, e := snap.StorageWorld()
		if e != nil {
			t.Fatal(e)
		}
		raw, e := CanonicalStateJSON(s)
		if e != nil || !bytes.Equal(w.Bytes(), raw) {
			t.Fatal("not canonical", e)
		}
		return w, raw
	}
	x, raw := run(a)
	y, next := run(b)
	got, e := x.PatchJSON(y)
	if e != nil {
		t.Fatal(e)
	}
	old, _ := stateparts.Split(raw)
	after, _ := stateparts.Split(next)
	want, _ := json.Marshal(stateparts.Diff(old, after))
	if !bytes.Equal(got, want) {
		t.Fatal(got)
	}
}
