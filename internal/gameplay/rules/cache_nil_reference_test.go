package rules

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

var nilReferenceCopySink reflect.Value

func TestRulesCloneNilReferenceStructNeedsNoTemporaryAllocation(t *testing.T) {
	// Records is nil, but strings/numerical fields are deliberately nonzero.
	// This is exact Go ownership copying, not JSON normalization or admission.
	source := RuntimeNativeGoods{Version: NativeGoodsVersion, GoodsSourceHash: "goods", ConstantsSourceHash: "constants", MinimumValue: .01, MaximumValue: .05}
	value := reflect.ValueOf(source)
	allocations := testing.AllocsPerRun(100, func() { nilReferenceCopySink = cloneRulesValue(value) })
	if allocations != 0 {
		t.Fatalf("nil-only rules struct allocated %g temporary objects; want0", allocations)
	}
	if !reflect.DeepEqual(nilReferenceCopySink.Interface(), source) {
		t.Fatal("copy changed scalar or nil fields")
	}
}

func BenchmarkRulesCloneNilReferenceStruct(b *testing.B) {
	value := reflect.ValueOf(RuntimeNativeGoods{Version: NativeGoodsVersion, MinimumValue: .01, MaximumValue: .05})
	b.ReportAllocs()
	for n := 0; n < b.N; n++ {
		nilReferenceCopySink = cloneRulesValue(value)
	}
}

func BenchmarkRulesCloneRetailRuntime(b *testing.B) {
	root := os.Getenv("CTP_ORIGINAL_AI_INSTALLATION")
	if root == "" {
		b.Fatal("selected installation required for actual catalog benchmark")
	}
	retail, err := LoadRetailRulesFromDirectory(filepath.Join(root, "ctp2_data", "default", "gamedata"))
	if err != nil {
		b.Fatal(err)
	}
	value := reflect.ValueOf(ProjectRetailRuntime(retail))
	b.ReportAllocs()
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		nilReferenceCopySink = cloneRulesValue(value)
	}
}

func BenchmarkRulesCloneSparseReferenceRows(b *testing.B) {
	rows := make([]NativeEconomyAsset, 128)
	for n := range rows {
		rows[n].ID = "scalar-owned-name"
		if n%16 == 0 {
			rows[n].ObsoleteBy = []string{"ADVANCE_A"}
		}
	}
	value := reflect.ValueOf(rows)
	b.ReportAllocs()
	for n := 0; n < b.N; n++ {
		nilReferenceCopySink = cloneRulesValue(value)
	}
}
