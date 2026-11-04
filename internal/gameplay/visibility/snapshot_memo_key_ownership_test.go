package visibility

import (
	"crypto/sha256"
	"strings"
	"testing"
	"unsafe"
)

func TestSnapshotMemoOwnsOverrideStringPayloadInsteadOfRetainingCallerBacking(t *testing.T) {
	// StringData is used only for allocation-identity comparison; no pointer is
	// dereferenced/converted/written. A short substring must not retain its caller's
	// arbitrarily large backing string outside the declared payload budget.
	backing := strings.Repeat("unused backing", 1<<16)
	override := backing[31:39]
	memo := newSnapshotMemo(1, 128)
	raw, output := []byte("canonical"), []byte("viewer")
	key := snapshotMemoKey{override: override, digest: sha256.Sum256(raw)}
	memo.store(key, raw, output)
	if len(memo.entries) != 1 {
		t.Fatal("eligible exact key not retained")
	}
	retained := memo.entries[0].key.override
	if retained != override {
		t.Fatal("owned key changed exact bytes")
	}
	if unsafe.StringData(retained) == unsafe.StringData(override) {
		t.Fatal("bounded memo retained arbitrary caller backing through override substring")
	}
	if memo.bytes != len(raw)+len(output)+len(override) {
		t.Fatal("key bytes not included in memo budget")
	}
}
