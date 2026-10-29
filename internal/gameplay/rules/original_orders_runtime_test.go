package rules

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOriginalOrdersRuntimePinsCloseFlagsOrdinalsVersionsAndLegacyAbsence(t *testing.T) {
	catalog, err := CompileOriginalOrders([]byte(originalOrdersFixture))
	if err != nil {
		t.Fatal(err)
	}
	orders, err := ProjectOriginalOrders(catalog)
	if err != nil {
		t.Fatal(err)
	}
	runtime := settlementRuntimeFixture()
	legacy, _, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(legacy, []byte("order_schema_version")) || bytes.Contains(legacy, []byte(`"orders"`)) {
		t.Fatal("legacy pins acquired original order metadata")
	}
	runtime.OrderSchemaVersion = OriginalOrderSchemaVersion
	runtime.Orders = orders
	raw, hash, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	compiled, err := CompileRuntime(raw, hash)
	if err != nil || len(compiled.Orders) != 3 || compiled.Orders[1].Gold != 250 {
		t.Fatal("admitted original coefficients failed runtime pin roundtrip")
	}
	for _, change := range []func(*RuntimeRules){
		func(r *RuntimeRules) { r.OrderSchemaVersion = "future" },
		func(r *RuntimeRules) { r.Orders[1].SourceIndex = 0 },
		func(r *RuntimeRules) { r.Orders[1].UnitPretest = []string{"NotOriginal"} },
		func(r *RuntimeRules) { r.Orders[1].TargetPretest = []string{"EnemyCity", "EnemyCity"} },
		func(r *RuntimeRules) { r.Orders[1].Range = new(int); *r.Orders[1].Range = -1 },
	} {
		candidate := cloneRuntime(runtime)
		change(&candidate)
		raw, hash, err := CanonicalRuntimeDefinitions(candidate)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := CompileRuntime(raw, hash); err == nil {
			t.Fatal("nonclosed version/ordinal/flag/coefficient order pin admitted")
		}
	}
	compiled.Orders[1].UnitPretest[0] = "mutated"
	*compiled.Orders[1].Range = 99
	again, err := CompileRuntime(rawRuntimeOrders(t, runtime))
	if err != nil || again.Orders[1].UnitPretest[0] != "CanCreateFranchise" || *again.Orders[1].Range != 1 {
		t.Fatal("public caller changed immutable order pin/cache")
	}
}
func rawRuntimeOrders(t *testing.T, runtime RuntimeRules) ([]byte, string) {
	t.Helper()
	raw, hash, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	return raw, hash
}
func TestRetailOriginalOrdersRequireExplicitStrictImportRatherThanBreakingLegacyCatalogs(t *testing.T) {
	root := localRetailGameDataRoot(t)
	legacy, err := LoadRetailRulesFromDirectory(root)
	if err != nil || legacy.Orders != nil {
		t.Fatal("ordinary legacy retail import started reading post-retail execution orders")
	}
	if _, err := LoadRetailRulesWithOriginalOrders(root); err == nil || !strings.Contains(err.Error(), "UnitPretest_CanUpgrade") {
		t.Fatal("strict original-order import silently accepted post-retail extension")
	}
	selected := os.Getenv("CTP_ORIGINAL_AI_INSTALLATION")
	if selected == "" {
		return
	}
	data, err := LoadRetailRulesWithOriginalOrders(filepath.Join(selected, "ctp2_data", "default", "gamedata"))
	if err != nil || len(data.Orders) != 45 {
		t.Fatalf("explicit selected strict import=%d %v", len(data.Orders), err)
	}
}

func TestOptionalRetailOrderLoaderDistinguishesAbsentLegacyFromMalformedPresent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Orders.txt")
	orders, hash, err := loadRetailOrders(path)
	if err != nil || orders != nil || hash != "" {
		t.Fatal("missing legacy order file fabricated complete metadata")
	}
	if err := os.WriteFile(path, []byte(originalOrdersFixture), 0600); err != nil {
		t.Fatal(err)
	}
	orders, hash, err = loadRetailOrders(path)
	if err != nil || len(orders) != 3 || hash == "" || len(orders[1].RawFields) == 0 || orders[1].Gold != 250 {
		t.Fatal("source-preserving retail order import lost values/provenance")
	}
	projected := ProjectRetailRuntime(RetailRules{Orders: orders, OrderSourceSHA256: hash})
	if projected.OrderSchemaVersion != OriginalOrderSchemaVersion || len(projected.Orders) != 3 || projected.Orders[1].Gold != 250 {
		t.Fatal("retail projection omitted admitted execution order policy")
	}
	if err := os.WriteFile(path, []byte(`ORDER_MOVE { Unsupported }`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := loadRetailOrders(path); err == nil {
		t.Fatal("malformed present source orders silently treated as legacy absence")
	}
}
