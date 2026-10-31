package engine

import "testing"

func TestNativeSourceFrameRootDecoderRejectsNonObjectsWithoutPanic(t *testing.T) {
	for _, raw := range []string{`[1]`, `["native_source_turn"]`, `42`, `true`, `null`} {
		t.Run(raw, func(t *testing.T) {
			defer func() {
				if value := recover(); value != nil {
					t.Fatal("malformed source state panicked before admission", value)
				}
			}()
			if _, err := DecodeCanonicalStateJSON([]byte(raw)); err == nil {
				t.Fatal("non-object canonical source state admitted")
			}
		})
	}
}
