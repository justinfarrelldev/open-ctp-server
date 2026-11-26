package rules

import (
	"bytes"
	"testing"
)

func TestPinnedTerrainWorkVersionUsesExactCompilerResult(t *testing.T) {
	raw, pin, err := CanonicalRuntimeDefinitions(settlementRuntimeFixture())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		input []byte
		pin   string
	}{{raw, pin}, {raw, pin}, {raw, "bad pin"}, {append(bytes.Clone(raw), '!'), pin}, {nil, pin}, {[]byte{}, pin}} {
		got, ge := PinnedTerrainWorkVersion(tc.input, tc.pin)
		r, re := CompileRuntime(tc.input, tc.pin)
		if (ge == nil) != (re == nil) || ge != nil && ge.Error() != re.Error() || got != r.NativeTerrainWorkVersion {
			t.Fatalf("terrain selector (%q,%v), compiler (%q,%v)", got, ge, r.NativeTerrainWorkVersion, re)
		}
	}
}
