package rules

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestNativeEconomicPipelineExplicitPinPreservesOldImports(t *testing.T) {
	root := os.Getenv("CTP_ORIGINAL_AI_INSTALLATION")
	if root == "" {
		t.Skip("set selected installation")
	}
	dir := filepath.Join(root, "ctp2_data", "default", "gamedata")
	db, err := LoadRetailRulesFromDirectory(dir)
	if err != nil {
		t.Fatal(err)
	}
	runtime := ProjectRetailRuntime(db)
	old, err := ImportNativeEconomyV2(dir, runtime)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(old)
	full, err := ImportNativeEconomicPipeline(dir, runtime)
	if err != nil {
		t.Fatal(err)
	}
	if len(full.PipelineGovernments) != len(full.Governments) || full.PipelineGovernments[0].PollutionCoefficient != 1 {
		t.Fatal("source anarchy PollutionCoef1 missing")
	}
	if old.PipelineVersion != "" || full.PipelineVersion != NativeEconomicPipelineV1 {
		t.Fatal("pipeline silently upgraded raw v2")
	}
	after, _ := json.Marshal(old)
	if string(before) != string(after) {
		t.Fatal("old metadata changed")
	}
	full.PipelineVersion = "future"
	runtime.NativeEconomy = full
	if ValidateNativeEconomy(runtime) == nil {
		t.Fatal("future pipeline accepted")
	}
	full.PipelineVersion = NativeEconomicPipelineV1
	full.Version = NativeEconomyVersion
	if ValidateNativeEconomy(runtime) == nil {
		t.Fatal("pipeline admitted under frozen v1")
	}
}
