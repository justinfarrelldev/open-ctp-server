package engine

import (
	"bytes"
	"testing"
)

func TestHintGuardFieldsKeepOrderAndSharedBytes(t *testing.T) {
	a, b := []byte(`{"units":[{"Native_Vision":null}]}`), []byte(`{"native_trade_routes":null}`)
	locked := []byte(`"units":[{"Native_Vision":null}],"native_trade_routes":null}`)
	s := hintFieldScan{rest: locked, guards: make([][]byte, len(canonicalSourceJSONGuards))}
	if !s.field("units", a) || !s.field("native_trade_routes", b) {
		t.Fatal("failed exact fields")
	}
	for i, g := range canonicalSourceJSONGuards {
		for _, name := range g.fields {
			if name != "units" {
				continue
			}
			want := a
			if len(g.fields) > 1 {
				want = append([]byte{'{'}, locked...)
			}
			if !bytes.Equal(s.guards[i], want) {
				t.Fatal("wrong guard input", g.fields, string(s.guards[i]))
			}
			if g.validate(s.guards[i]) == nil && len(g.fields) > 1 {
				t.Fatal("accepted null native trade routes")
			}
		}
	}
}

func TestHintFieldsAdmitOnlyCompleteCanonicalDocument(t *testing.T) {
	s := richState()
	s.Cities[0].Name = "odd\xff,\"rules\":{}"
	raw, err := marshalCanonicalState(s, "")
	if err != nil {
		t.Fatal(err)
	}
	if !admitHintFields(s, "", raw) {
		t.Fatal("wire equal input not recognized")
	}
	for _, other := range [][]byte{append(bytes.Clone(raw), ' '), append([]byte(" "), raw...), raw[:len(raw)-1], append(bytes.Clone(raw[:len(raw)-1]), []byte(`,"units":[]}`)...)} {
		if admitHintFields(s, "", other) {
			t.Fatal("different locked document accepted")
		}
	}
	if admitHintFields(s, "other", raw) {
		t.Fatal("ignored storage-only actor")
	}
	raw, err = marshalCanonicalState(s, "other")
	if err != nil || !admitHintFields(s, "other", raw) {
		t.Fatal("storage-only actor lost", err)
	}
	s.Cities[0].Name = "changed"
	if admitHintFields(s, "other", raw) {
		t.Fatal("changed city accepted")
	}
}
