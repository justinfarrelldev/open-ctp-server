package stateparts

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestPostgresRowsRebuildExactStoredText(t *testing.T) {
	const want = `{"x": {"text": "<hello>"}, "tiles": [{"id": "a"}, {"id": "b"}], "native_source_turn": {"z": 1, "scheduler": {"n": 9, "slots": [{"id": 1, "work": {"sort": [], "matching": {"n": 2}, "matching_history": [null]}}]}}}`
	d := Document{}
	row := func(sec, member, raw string, manifest bool) {
		d[Key{sec, member}] = Value{Manifest: manifest, JSON: json.RawMessage(raw)}
	}
	row("x", "", `{"text": "<hello>"}`, false)
	row("tiles", "", `["id:a", "id:b"]`, true)
	for _, s := range []string{"a", "b"} {
		row("tiles", "id:"+s, `{"id": "`+s+`"}`, false)
	}
	row(sourceTurnSection, "", `["header", "archive-slot:0", "pass:0:m:0", "pass:0:m:1"]`, true)
	row(sourceTurnSection, "header", `{"z": 1, "scheduler": {"n": 9}}`, false)
	row(sourceTurnSection, "archive-slot:0", `[{"id": 1, "work": {"sort": []}}, -2, 0]`, false)
	row(sourceTurnSection, "pass:0:m:0", `null`, false)
	row(sourceTurnSection, "pass:0:m:1", `{"n": 2}`, false)
	got, e := JoinPostgresRows(d)
	if e != nil || !bytes.Equal(got, []byte(want)) {
		t.Fatalf("%s / %v", got, e)
	}
	delete(d, Key{sourceTurnSection, "pass:0:m:1"})
	if _, e := JoinPostgresRows(d); e == nil {
		t.Fatal("missing referenced pass")
	}
}
