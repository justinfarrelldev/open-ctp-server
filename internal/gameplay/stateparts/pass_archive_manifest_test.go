package stateparts

import (
	"encoding/json"
	"testing"
)

func TestJoinMixedSchedulerArchiveManifest(t *testing.T) {
	d := Document{}
	sec := sourceTurnSection
	keys := []string{"header", "slot:0"}
	d[Key{sec, "header"}] = Value{JSON: []byte(`{"other":true,"scheduler":{"meta":12}}`)}
	d[Key{sec, "slot:0"}] = Value{JSON: []byte(`null`)}
	in := []byte(`{"work":{"matching":{"id":"unit"}}}`)
	a, e := splitPassArchives(in)
	if e != nil || a == nil {
		t.Fatal(e)
	}
	keys = a.appendRows(d, 1, keys)
	keys = append(keys, "slot:2")
	d[Key{sec, "slot:2"}] = Value{JSON: []byte(`{"x":false}`)}
	set := func(k []string) {
		p, e := json.Marshal(k)
		if e != nil {
			t.Fatal(e)
		}
		d[Key{sec, ""}] = Value{Manifest: true, JSON: p}
	}
	set(keys)
	got, e := Join(d)
	if e != nil || !sameValue(got, []byte(`{"native_source_turn":{"other":true,"scheduler":{"meta":12,"slots":[null,{"work":{"matching":{"id":"unit"}}},{"x":false}]}}}`)) {
		t.Fatal(string(got), e)
	}
	for _, k := range [][]string{keys[:len(keys)-1], {keys[0], keys[1], keys[2], keys[4], keys[3]}, {keys[0], keys[2], keys[3], keys[1], keys[4]}} {
		set(k)
		if _, e := Join(d); e == nil {
			t.Fatal("accepted malformed manifest", k)
		}
	}
}
