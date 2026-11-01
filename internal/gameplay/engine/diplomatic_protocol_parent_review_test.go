package engine

import (
	"bytes"
	"testing"
)

func TestDiplomaticProtocolParentCanonicalRootCannotBeOverridden(t *testing.T) {
	state, program := diplomaticProtocolFixture(t)
	state, err := InitializeDiplomaticProtocol(state, program)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	for _, prefix := range []string{`"diplomatic_protocol":null,"diplomatic_protocol":{`, `"DIPLOMATIC_PROTOCOL":null,"diplomatic_protocol":{`} {
		forged := bytes.Replace(raw, []byte(`"diplomatic_protocol":{`), []byte(prefix), 1)
		if bytes.Equal(raw, forged) {
			t.Fatal("test did not change root")
		}
		if _, err := DecodeCanonicalStateJSON(forged); err == nil {
			t.Fatal("duplicate/aliased protocol authority admitted", prefix)
		}
	}
}
