package engine

import "testing"

func FuzzNativeTransitCanonicalJSONNeverPanics(f *testing.F) {
	for _, raw := range []string{`{"units":[[1,2]]}`, `{"units":[[true,false]]}`, `{"units":[null]}`, `{}`, `{"units":[{"native_transit":null}]}`} {
		f.Add([]byte(raw))
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		if len(raw) > 65536 {
			return
		}
		_, _ = DecodeCanonicalStateJSON(raw)
	})
}

func TestNativeTransitCanonicalJSONRejectsArrayUnitsWithoutPanic(t *testing.T) {
	for _, value := range []string{`[1,2]`, `[true,false]`, `[null,{}]`, `[{},{}]`, `["native_transit",{}]`, `[1]`, `42`, `true`, `"unit"`, `null`} {
		t.Run(value, func(t *testing.T) {
			if _, err := DecodeCanonicalStateJSON([]byte(`{"units":[` + value + `]}`)); err == nil {
				t.Fatal("malformed wire unit accepted")
			}
		})
	}
}
