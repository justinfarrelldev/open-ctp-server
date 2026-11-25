package game

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeProductionPinIncludesBuildingFeatSource(t *testing.T) {
	installation := os.Getenv("CTP_ORIGINAL_AI_INSTALLATION")
	if installation == "" {
		t.Skip("requires the selected original retail installation")
	}
	directory := filepath.Join(installation, "ctp2_data", "default", "gamedata")
	pin, err := nativeProductionRuntimePin(directory, nil)
	if err != nil {
		t.Fatal(err)
	}
	var runtime rules.RuntimeRules
	if err := json.Unmarshal(pin.Definitions, &runtime); err != nil {
		t.Fatal(err)
	}
	featSource, err := os.ReadFile(filepath.Join(directory, "feat.txt"))
	if err != nil {
		t.Fatal(err)
	}
	want, err := rules.CompileNativeBuildingProduction(featSource)
	if err != nil || !reflect.DeepEqual(runtime.NativeBuildingProduction, want) {
		t.Fatalf("native profile lost its building feat source: %+v (%v)", runtime.NativeBuildingProduction, err)
	}
}

func TestRetailRuntimePinRejectsUnknownNativeProfileBeforeLoadingRules(t *testing.T) {
	t.Setenv("OPEN_CTP_NATIVE_PROFILE", "unsupported")
	if _, err := retailRuntimePin(t.TempDir()); err == nil || !strings.Contains(err.Error(), `unsupported OPEN_CTP_NATIVE_PROFILE "unsupported"`) {
		t.Fatalf("unknown native profile must not select legacy retail: %v", err)
	}
}
