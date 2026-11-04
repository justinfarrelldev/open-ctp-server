package engine

import "testing"

// These are malformed wire units, not legal legacy values. Canonical admission
// must return an error rather than panicking while scanning optional history.
func TestPreparedSourceJSONMalformedUnitShapesRemainRejected(t *testing.T) {
	for _, unit := range []string{`[1]`, `["native_transit",{}]`, `true`, `42`, `"native_transit"`, `null`} {
		t.Run(unit, func(t *testing.T) {
			raw := []byte(`{"units":[` + unit + `]}`)
			if _, err := DecodeCanonicalStateJSON(raw); err == nil {
				t.Fatal("malformed unit accepted")
			}
		})
	}
}
