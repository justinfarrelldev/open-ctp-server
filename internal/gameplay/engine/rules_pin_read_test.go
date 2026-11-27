package engine

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"
)

func TestCommandPinMatchesAlreadyValidatedWorld(t *testing.T) {
	sum := sha256.Sum256([]byte(`{"n":1}`))
	h := hex.EncodeToString(sum[:])
	world := RulesPin{Version: "v", ContentHash: h, Definitions: []byte(`{"n":1}`)}
	for _, tc := range []struct{ raw, hash, version, want string }{
		{`{ "n" : 1 }`, h, "v", ""}, {`{"n":2}`, h, "v", "rules pin definitions do not match content hash"}, {`{`, h, "other", "rules pin definitions must be canonical JSON"}, {`{"n":1}`, h, "other", ErrRulesPinMismatch.Error()}, {`null`, h, "v", ErrRulesPinMismatch.Error()}, {`null`, h, " ", "rules pin requires version and SHA-256 content hash"}} {
		p := RulesPin{Version: tc.version, ContentHash: tc.hash, Definitions: []byte(tc.raw)}
		err := validateCommandRulesPin(world, p)
		if tc.want == "" {
			if err != nil {
				t.Fatal(err)
			}
		} else if err == nil || err.Error() != tc.want {
			t.Fatalf("%q: %v (want %s)", tc.raw, err, tc.want)
		}
	}
	absent := world
	absent.Definitions = nil
	p := absent
	p.Definitions = []byte("null")
	if err := validateCommandRulesPin(absent, p); err != nil {
		t.Fatal(err)
	}
	p.Version = "other"
	if err := validateCommandRulesPin(absent, p); !errors.Is(err, ErrRulesPinMismatch) {
		t.Fatal(err)
	}
}
func TestAlreadyBoundRuntimePinNoDocumentCopy(t *testing.T) {
	s := capturedBatchState(t)
	r, err := readOnlyRuntimeForState(s)
	if err != nil || r == nil {
		t.Fatal(err)
	}
	pin := s.Rules
	pin.Definitions = bytes.Clone(pin.Definitions)
	n := testing.AllocsPerRun(5, func() {
		if err := validateRulesPinRead(s.Rules, true); err != nil {
			t.Fatal(err)
		}
		if err := validateCommandRulesPin(s.Rules, pin); err != nil {
			t.Fatal(err)
		}
	})
	if n != 0 {
		t.Fatalf("copied or canonicalized a verified pin: %.0f allocations", n)
	}
	pin.Version = ""
	if err := validateRulesPinRead(pin, true); err == nil {
		t.Fatal("compiled runtime authorized missing version")
	}
}
