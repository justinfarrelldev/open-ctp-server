package engine

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestGuardRawPinUsesWireEquality(t *testing.T) {
	data := strings.Repeat("pin <&>", 12000)
	encoded, _ := json.Marshal(data)
	raw := append([]byte(`{ "x" : `), encoded...)
	raw = append(raw, '}')
	s := State{Rules: RulesPin{Definitions: raw}}
	g, err := captureGuardedWorld(s, nil)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(g.rest, encoded) {
		t.Fatal("large raw definitions still in world guard")
	}
	check := func(want bool) {
		t.Helper()
		v, e := g.matches(s, nil)
		if e != nil || v != want {
			t.Fatal(v, e)
		}
	}
	check(true)
	raw[3] = 'y'
	check(false)
	raw[3] = 'x'
	s.Rules.Definitions = []byte(`{"x":"` + data + `"}`)
	check(true)
	s.Rules.Definitions = []byte(`{"x":`)
	_, expected := nativeWorldRuntimeSnapshot(s, nil)
	if _, err := g.matches(s, nil); err == nil || expected == nil || err.Error() != expected.Error() {
		t.Fatal(err, expected)
	}
	if _, err := captureGuardedWorld(s, nil); err == nil || err.Error() != expected.Error() {
		t.Fatal(err, expected)
	}
}
