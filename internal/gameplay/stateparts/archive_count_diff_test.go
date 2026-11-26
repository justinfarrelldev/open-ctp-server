package stateparts

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
)

func TestIndexedPassAppendDoesNotDecodeSlotShell(t *testing.T) {
	shell := append([]byte(`{"goals":[`), bytes.Repeat([]byte(`{"id":1},`), 2048)...)
	shell = append(shell, []byte(`null],"work":{}}`)...)
	mk := func(passes ...json.RawMessage) Document {
		a := passArchives{shell: shell}
		a.rows[0] = passes
		a.current[0] = true
		d := Document{}
		a.appendRows(d, 0, nil)
		return d
	}
	old := mk(json.RawMessage(`{"a":1}`))
	next := mk(json.RawMessage(`{"a":1}`), json.RawMessage(`{"a":2}`))
	want := Diff(old, next)
	a, b := map[string]rawSection{sourceTurnSection: rawSection(`{"old":1}`)}, map[string]rawSection{sourceTurnSection: rawSection(`{"new":1}`)}
	run := func() Patch {
		p, e := diffSections(a, b, old, next, nil, nil)
		if e != nil {
			t.Fatal(e)
		}
		return p
	}
	if got := run(); !reflect.DeepEqual(want, got) {
		t.Fatalf("wrong patch keys")
	}
	alloc := testing.AllocsPerRun(5, func() { run() })
	if alloc > 100 {
		t.Fatalf("%.0f allocations decoding an already changed shell", alloc)
	}
	// Equal counts are never an equality witness. Reordering object members
	// is semantically equal; changing a nested value must still write the row.
	for _, replacement := range []string{`{"work":{},"goals":[]}`, `{"goals":[],"work":{"x":true}}`} {
		shell = []byte(`{"goals":[],"work":{}}`)
		old = mk(json.RawMessage(`{"a":1}`))
		shell = []byte(replacement)
		next = mk(json.RawMessage(`{"a":1}`))
		if !reflect.DeepEqual(run(), Diff(old, next)) {
			t.Fatal("same-count fallback changed patch")
		}
	}
	if len(old) != 2 || len(next) != 2 {
		t.Fatal("modified indexed documents")
	}
}
