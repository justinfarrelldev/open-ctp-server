package visibility

import (
	"bytes"
	"crypto/sha256"
	"sync"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/events"
)

func TestSnapshotMemoBoundsCollisionSafetyAndDisabledFallback(t *testing.T) {
	memo := newSnapshotMemo(2, 12)
	key := snapshotMemoKey{viewer: events.Viewer{GameID: 1}, digest: sha256.Sum256([]byte("one"))}
	raw, out := []byte("one"), []byte("view")
	memo.store(key, raw, out)
	raw[0] = '!'
	out[0] = '!'
	if got, ok := memo.load(key, []byte("one")); !ok || string(got) != "view" {
		t.Fatal("memo borrowed input/output", got, ok)
	}
	if _, ok := memo.load(key, []byte("two")); ok {
		t.Fatal("digest alone admitted different bytes")
	}
	wrong := key
	wrong.digest[0]++
	if _, ok := memo.load(wrong, []byte("one")); ok {
		t.Fatal("raw alone admitted wrong key")
	}
	for n := int64(2); n <= 4; n++ {
		next := key
		next.viewer.GameID = n
		memo.store(next, []byte("x"), []byte("y"))
	}
	if len(memo.entries) > 2 || memo.bytes > 12 {
		t.Fatal("memo exceeded bound", len(memo.entries), memo.bytes)
	}
	if _, ok := memo.load(key, []byte("one")); ok {
		t.Fatal("oldest payload not evicted")
	}
	count, size := len(memo.entries), memo.bytes
	memo.store(key, []byte("oversized canonical"), []byte("v"))
	if count != len(memo.entries) || size != memo.bytes {
		t.Fatal("oversized admission evicted valid cache")
	}
	if newSnapshotMemo(0, 12).eligible([]byte("x"), "") || newSnapshotMemo(2, 0).eligible([]byte("x"), "") {
		t.Fatal("disabled memo admitted")
	}
	state, err := Update(fixtureState())
	if err != nil {
		t.Fatal(err)
	}
	canonical, err := engine.CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	p := NewProjector("a")
	want, err := p.projectSnapshotUncached(events.Viewer{}, canonical)
	if err != nil {
		t.Fatal(err)
	}
	got, err := p.projectSnapshotWithMemo(events.Viewer{}, canonical, newSnapshotMemo(1, 1))
	if err != nil || !bytes.Equal(got, want) {
		t.Fatal("capacity changed request availability", err)
	}
}
func TestSnapshotMemoConcurrentReadersOwnBytesAndErrorsRemainUncached(t *testing.T) {
	state, err := Update(fixtureState())
	if err != nil {
		t.Fatal(err)
	}
	canonical, err := engine.CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	memo := newSnapshotMemo(4, 8<<20)
	p := NewProjector("a")
	viewer := events.Viewer{GameID: 9, PlayerID: 1}
	for _, raw := range [][]byte{nil, []byte(`[]`), []byte(`{"schema_version":999}`)} {
		if _, err := p.projectSnapshotWithMemo(viewer, raw, memo); err == nil {
			t.Fatal("bad canonical state admitted")
		}
	}
	if len(memo.entries) != 0 {
		t.Fatal("error cached as a snapshot")
	}
	want, err := p.projectSnapshotUncached(viewer, canonical)
	if err != nil {
		t.Fatal(err)
	}
	var group sync.WaitGroup
	for worker := 0; worker < 16; worker++ {
		group.Add(1)
		go func() {
			defer group.Done()
			got, err := p.projectSnapshotWithMemo(viewer, canonical, memo)
			if err != nil || !bytes.Equal(got, want) {
				t.Error("concurrent snapshot differs", err)
				return
			}
			got[0] = '!'
		}()
	}
	group.Wait()
	got, err := p.projectSnapshotWithMemo(viewer, canonical, memo)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatal("concurrent caller mutated cached output", err)
	}
	if len(memo.entries) != 1 {
		t.Fatal("duplicate canonical payload retained", len(memo.entries))
	}
}
