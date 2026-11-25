package game

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeProductionTestRuntime(t *testing.T) (rules.RuntimeRules, string) {
	t.Helper()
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
	return runtime, directory
}

func TestNativeProductionPinIncludesBuildingFeatSource(t *testing.T) {
	runtime, directory := nativeProductionTestRuntime(t)
	featSource, err := os.ReadFile(filepath.Join(directory, "feat.txt"))
	if err != nil {
		t.Fatal(err)
	}
	want, err := rules.CompileNativeBuildingProduction(featSource)
	if err != nil || !reflect.DeepEqual(runtime.NativeBuildingProduction, want) {
		t.Fatalf("native profile lost its building feat source: %+v (%v)", runtime.NativeBuildingProduction, err)
	}
}

func TestNativeProductionPinIncludesGovernorFreightDistance(t *testing.T) {
	runtime, _ := nativeProductionTestRuntime(t)
	if runtime.NativeTradeRoutes == nil || runtime.NativeTradeRoutes.GovernorDistanceVersion != rules.NativeTradeGovernorDistanceVersion {
		t.Fatal("native profile did not select its projected governor freight quote")
	}
}

func TestRetailRuntimePinRejectsUnknownNativeProfileBeforeLoadingRules(t *testing.T) {
	t.Setenv("OPEN_CTP_NATIVE_PROFILE", "unsupported")
	if _, err := retailRuntimePin(t.TempDir()); err == nil || !strings.Contains(err.Error(), `unsupported OPEN_CTP_NATIVE_PROFILE "unsupported"`) {
		t.Fatalf("unknown native profile must not select legacy retail: %v", err)
	}
}

func TestServerRuntimePinRejectsNativeSelectionWithoutRetail(t *testing.T) {
	t.Setenv(nativeProductionProfileEnv, nativeProductionProfileSourceV1)
	t.Setenv(retailRulesModeEnv, "")
	if _, err := serverRuntimePin(); err == nil || !strings.Contains(err.Error(), "requires OPEN_CTP_RULES_MODE=retail") {
		t.Fatalf("native selection must not fall back to synthetic rules: %v", err)
	}
}

func TestNativeProductionPinSelectsNoCheatDifficultyPolicy(t *testing.T) {
	runtime, directory := nativeProductionTestRuntime(t)
	if runtime.NativeDifficultyPolicy == nil || runtime.NativeDifficultyPolicy.Version != rules.NativeNoCheatDifficultyVersion || runtime.NativeDifficultyPolicy.MaxSameTiles != 4 {
		t.Fatalf("selected profile lost its no-cheat/world threshold policy: %+v", runtime.NativeDifficultyPolicy)
	}
	t.Setenv(nativeProductionProfileEnv, "")
	// The immutable policy owns its scalar; mutating a returned projection
	// cannot rewrite the policy for another read of the same pinned game.
	pinned, err := nativeProductionRuntimePin(directory, nil)
	if err != nil {
		t.Fatal(err)
	}
	first, err := rules.CompileRuntime(pinned.Definitions, pinned.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	first.NativeDifficultyPolicy.MaxSameTiles = 2
	second, err := rules.CompileRuntime(pinned.Definitions, pinned.ContentHash)
	if err != nil || second.NativeDifficultyPolicy.MaxSameTiles != 4 {
		t.Fatalf("policy did not survive owned pin read: %+v (%v)", second.NativeDifficultyPolicy, err)
	}
	classic, err := retailRuntimePin(directory)
	if err != nil {
		t.Fatal(err)
	}
	oldRuntime, err := rules.CompileRuntime(classic.Definitions, classic.ContentHash)
	if err != nil || oldRuntime.NativeDifficultyPolicy != nil || oldRuntime.DifficultyEffects().ControllerPolicy != "" {
		t.Fatalf("classic retail acquired native policy: %v %v", oldRuntime.NativeDifficultyPolicy, err)
	}
}

func TestNativeNoCheatPinRejectsMissingDifficultyValueAndAlternatePhysicalStarter(t *testing.T) {
	runtime, _ := nativeProductionTestRuntime(t)
	badStarter := runtime
	badStarter.Starter.Movement++
	definitions, hash, err := rules.CanonicalRuntimeDefinitions(badStarter)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rules.CompileRuntime(definitions, hash); err == nil {
		t.Fatal("selected startup accepted a starter movement override outside the shared unit record")
	}
	definitions, _, err = rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	var pin map[string]any
	if err := json.Unmarshal(definitions, &pin); err != nil {
		t.Fatal(err)
	}
	row := pin["starting_advances"].(map[string]any)["difficulties"].([]any)[0].(map[string]any)
	delete(row["effects"].(map[string]any), "extra_settler_threshold")
	raw, err := json.Marshal(pin)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(raw)
	if _, err := rules.CompileRuntime(raw, hex.EncodeToString(digest[:])); err == nil {
		t.Fatal("selected pin treated a missing source threshold as known zero")
	}
}

func TestNativeProductionPinSelectsActorEventRetentionOnlyAtStart(t *testing.T) {
	runtime, dir := nativeProductionTestRuntime(t)
	if runtime.NativeActorEventsVersion != rules.NativeActorEventsVersion {
		t.Fatal("new native pin did not select retained actor event policy")
	}
	// An older content pin is immutable even when this server would now start a
	// native game with actor events. Compile reads no startup environment flags.
	runtime.NativeActorEventsVersion = ""
	old, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(nativeProductionProfileEnv, nativeProductionProfileSourceV1)
	restored, err := rules.CompileRuntime(old, hash)
	if err != nil || restored.NativeActorEventsVersion != "" {
		t.Fatal("older explicit source pin repinned", err)
	}
	t.Setenv(nativeProductionProfileEnv, "")
	classic, err := retailRuntimePin(dir)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(classic.Definitions), "native_actor_events_version") {
		t.Fatal("unselected retail start acquired native event retention")
	}
}
