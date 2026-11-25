package game

import (
	"strings"
	"testing"
)

func TestRetailRuntimePinRejectsUnknownNativeProfileBeforeLoadingRules(t *testing.T) {
	t.Setenv("OPEN_CTP_NATIVE_PROFILE", "unsupported")
	if _, err := retailRuntimePin(t.TempDir()); err == nil || !strings.Contains(err.Error(), `unsupported OPEN_CTP_NATIVE_PROFILE "unsupported"`) {
		t.Fatalf("unknown native profile must not select legacy retail: %v", err)
	}
}
