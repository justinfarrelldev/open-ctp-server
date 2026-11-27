package stateparts

import (
	"bytes"
	"testing"
)

func TestFrozenSectionIdentity(t *testing.T) {
	raw := []byte(`"rules":{"x":1}`)
	sec := FreezeSection("rules", raw)
	raw[len(raw)-2] = '9'
	base := EncodeWorld([]Section{sec})
	next := EncodeWorld([]Section{sec})
	other := EncodeWorld([]Section{FreezeSection("rules", raw)})
	if !base.sameFrozenSection(next, "rules") || base.sameFrozenSection(other, "rules") || base.sameFrozenSection(other, "unused") {
		t.Fatal("writer identity not bound to section")
	}
	if string(base.Bytes()) != `{"rules":{"x":1}}` {
		t.Fatal("aliased caller bytes")
	}
	for _, w := range []*World{next, other} {
		p, e := base.PatchJSON(w)
		a, _ := ReadWorld(base.Bytes())
		want, _ := a.PatchJSON(w)
		if e != nil || !bytes.Equal(want, p) {
			t.Fatal(string(p), string(want), e)
		}
	}
}
