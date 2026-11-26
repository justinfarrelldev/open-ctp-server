package engine

import (
	"bytes"
	"encoding/json"
	"os"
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

// Point these at two independently restored Huge command frontiers. Admission
// is mandatory before measurement; the timed interval is storage-only.
func BenchmarkCapturedBatchSectionPatch(b *testing.B) {
	read := func(name string) *stateparts.World {
		path := os.Getenv(name)
		if path == "" {
			b.Skipf("set %s to an admitted canonical state", name)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			b.Fatal(err)
		}
		s, err := DecodeCanonicalStateJSON(raw)
		if err != nil {
			b.Fatal(err)
		}
		snap, err := PrepareBatchStateSnapshot(s)
		if err != nil {
			b.Fatal(err)
		}
		w, err := snap.StorageWorld()
		if err != nil {
			b.Fatal(err)
		}
		return w
	}
	a, z := read("CTP_BATCH_PATCH_BEFORE"), read("CTP_BATCH_PATCH_AFTER")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p, err := a.PatchJSON(z)
		if err != nil {
			b.Fatal(err)
		}
		b.ReportMetric(float64(len(p)), "patch-B/op")
	}
}
