package rules

import (
	"strings"
	"testing"
)

func TestNativeTurnLifecycleRejectsMalformedRootWithoutPanic(t *testing.T) {
	for _, raw := range []string{`[1]`, `true`, `42`} {
		t.Run(raw, func(t *testing.T) {
			defer func() {
				if value := recover(); value != nil {
					t.Fatal("malformed native runtime root panicked", value)
				}
			}()
			if _, err := CompileRuntime([]byte(raw), strings.Repeat("a", 64)); err == nil {
				t.Fatal("non-object native runtime admitted")
			}
		})
	}
}
func TestNativeTurnLifecycleJSONRequiresExactClosedVersionDeclaration(t *testing.T) {
	for _, raw := range []string{`{"native_turn_lifecycle_version":null}`, `{"native_turn_lifecycle_version":"unknown"}`, `{"NATIVE_TURN_LIFECYCLE_VERSION":"` + NativeTurnLifecycleVersion + `"}`, `{"native_turn_lifecycle_version":"` + NativeTurnLifecycleVersion + `","native_turn_lifecycle_version":"` + NativeTurnLifecycleVersion + `"}`} {
		if err := validateNativeTurnLifecycleJSON([]byte(raw)); err == nil {
			t.Fatal("ambiguous native source profile admitted", raw)
		}
	}
}
