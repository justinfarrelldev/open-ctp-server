package stateparts

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestPostgresWorldUsesOnlyCanonicalArchiveLayout(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		d := Document{}
		row := func(k, s string, m bool) { d[Key{sourceTurnSection, k}] = Value{JSON: json.RawMessage(s), Manifest: m} }
		row("header", `{"scheduler": {}}`, false)
		if legacy {
			row("", `["header", "slot:0"]`, true)
			row("slot:0", `{"work": {"matching": {"n": 123}}}`, false)
		} else {
			row("", `["header", "archive-slot:0", "pass:0:m:0"]`, true)
			row("archive-slot:0", `[{"work": {}}, -1, 0]`, false)
			row("pass:0:m:0", `{"n": 123}`, false)
		}
		w, err := ReadPostgresWorld(d)
		if err != nil {
			t.Fatal(err)
		}
		if (w.schedulerRows == nil) != legacy {
			t.Fatalf("physical index legacy=%v", legacy)
		}
		fresh, err := ReadWorld(w.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		v, _, _ := SchedulerSection([]byte(`"native_source_turn":{"scheduler":{"slots":null}}`), []SlotWire{ArchivedSlot(nil, []SlotWorkField{{Name: "matching", Records: []RecordWire{{[]byte(`{"n":124}`)}}}}, nil)})
		next := EncodeWorld([]Section{v})
		p, e := fresh.PatchJSON(next)
		if e != nil {
			t.Fatal(e)
		}
		for _, v := range d {
			v.JSON[0] = '!'
		}
		got, e := w.PatchJSON(next)
		if e != nil || !bytes.Equal(p, got) {
			t.Fatal(string(p), string(got), e)
		}
	}
}
