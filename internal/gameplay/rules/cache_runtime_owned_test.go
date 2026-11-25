package rules

import (
	"reflect"
	"testing"
)

var ownedRuntimeBenchmarkSink RuntimeRules

func TestOwnedRuntimeCloneAllocationBudget(t *testing.T) {
	value := filledRulesValue(reflect.TypeOf(RuntimeRules{}), "original").Interface().(RuntimeRules)
	clone := testing.AllocsPerRun(20, func() { ownedRuntimeBenchmarkSink = cloneRuntime(value) })
	reflective := testing.AllocsPerRun(20, func() { ownedRuntimeBenchmarkSink = cloneRulesValue(reflect.ValueOf(value)).Interface().(RuntimeRules) })
	if clone >= reflective*0.85 {
		t.Fatalf("closed runtime clone uses %.0f allocations, reflective baseline %.0f", clone, reflective)
	}
}

func TestOwnedRuntimeCloneOwnsEmptyCollections(t *testing.T) {
	units := []RuntimeUnitDefinition{{ID: "tail-canary"}}
	source := RuntimeRules{
		Units:               units[:0],
		NativeActionContext: &RuntimeNativeActionContext{Floats: map[string]float64{}},
	}
	copied := cloneRuntime(source)
	if copied.Units == nil || copied.NativeActionContext.Floats == nil {
		t.Fatal("flattened non-nil empty collection")
	}
	copied.Units = append(copied.Units, RuntimeUnitDefinition{ID: "appended"})
	copied.NativeActionContext.Floats["new"] = 1
	if units[0].ID != "tail-canary" || len(source.NativeActionContext.Floats) != 0 {
		t.Fatal("empty cloned collection shared writable backing storage")
	}
}

func BenchmarkOwnedRuntimeClone(b *testing.B) {
	value := filledRulesValue(reflect.TypeOf(RuntimeRules{}), "original").Interface().(RuntimeRules)
	b.Run("typed", func(b *testing.B) {
		b.ReportAllocs()
		for n := 0; n < b.N; n++ {
			ownedRuntimeBenchmarkSink = cloneRuntime(value)
		}
	})
	b.Run("reflective-migration-baseline", func(b *testing.B) {
		b.ReportAllocs()
		for n := 0; n < b.N; n++ {
			ownedRuntimeBenchmarkSink = cloneRulesValue(reflect.ValueOf(value)).Interface().(RuntimeRules)
		}
	})
}
