package rules

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	gotoken "go/token"
	"sync"
	"testing"
)

func TestEconomicPipelineMetadataCompilerBoundaryRequiresReview(t *testing.T) {
	file, err := parser.ParseFile(gotoken.NewFileSet(), "runtime.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "CompileRuntime" {
			continue
		}
		if len(fn.Body.List) != 1 {
			t.Fatal("compiler gained checks outside the validated cache: review scalar warm path")
		}
		ret, ok := fn.Body.List[0].(*ast.ReturnStmt)
		if !ok || len(ret.Results) != 1 {
			t.Fatal("compiler entry boundary changed")
		}
		call, ok := ret.Results[0].(*ast.CallExpr)
		if !ok || len(call.Args) != 3 {
			t.Fatal("compiler cache invocation changed")
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || selector.Sel.Name != "get" {
			t.Fatal("compiler cache boundary changed")
		}
		name, ok := selector.X.(*ast.Ident)
		if !ok || name.Name != "compiledRulesCache" {
			t.Fatal("scalar API no longer shares compiler cache")
		}
		loader, ok := call.Args[2].(*ast.FuncLit)
		if !ok || len(loader.Body.List) != 1 {
			t.Fatal("compiler loader boundary changed")
		}
		loadret, ok := loader.Body.List[0].(*ast.ReturnStmt)
		if !ok || len(loadret.Results) != 1 {
			t.Fatal("compiler loader changed")
		}
		loadcall, ok := loadret.Results[0].(*ast.CallExpr)
		if !ok {
			t.Fatal("compiler loader call changed")
		}
		loadname, ok := loadcall.Fun.(*ast.Ident)
		if !ok || loadname.Name != "compileRuntime" {
			t.Fatal("validated loader changed")
		}
		return
	}
	t.Fatal("compiler entry point missing")
}

func TestEconomicPipelineMetadataMatchesOriginalCompiler(t *testing.T) {
	for _, raw := range [][]byte{nil, {}, []byte(`null`), []byte(`{}`), []byte(`{"version":"future"}`), []byte(`not json`)} {
		for _, pin := range []string{"", "bad"} {
			want, we := CompileRuntime(raw, pin)
			got, ge := EconomicPipelineVersion(raw, pin)
			if (we == nil) != (ge == nil) || we != nil && we.Error() != ge.Error() {
				t.Fatal("original compiler error changed", we, ge)
			}
			if we == nil {
				version := ""
				if want.NativeEconomy != nil {
					version = want.NativeEconomy.PipelineVersion
				}
				if got != version {
					t.Fatal("static pipeline selector differs", got, version)
				}
			}
		}
	}
	fixture := settlementRuntimeFixture()
	raw, hash, err := CanonicalRuntimeDefinitions(fixture)
	if err != nil {
		t.Fatal(err)
	}
	want, err := CompileRuntime(raw, hash)
	if err != nil {
		t.Fatal(err)
	}
	for n := 0; n < 2; n++ {
		got, err := EconomicPipelineVersion(raw, hash)
		if err != nil || got != "" || want.NativeEconomy != nil {
			t.Fatal("absent metadata became native authority", got, err)
		}
	}
	corrupt := append(bytes.Clone(raw), []byte(" bad")...)
	if _, err := EconomicPipelineVersion(corrupt, hash); err == nil {
		t.Fatal("same claimed hash admitted changed full bytes")
	}
}

// Private synthetic entries exercise cache mechanics, NOT native-data admission.
// Production entries are populated only by the ordinary CompileRuntime loader.
func TestEconomicPipelineMetadataExactCacheBoundsOwnershipAndEviction(t *testing.T) {
	cache := newRulesCache[RuntimeRules](2, 32, cloneRuntime)
	raw := []byte("first")
	load := func() (RuntimeRules, error) {
		return RuntimeRules{NativeEconomy: &RuntimeNativeEconomy{PipelineVersion: NativeEconomicPipelineV1}}, nil
	}
	owned, err := cache.get(raw, "pin", load)
	if err != nil {
		t.Fatal(err)
	}
	owned.NativeEconomy.PipelineVersion = "caller-mutation"
	raw[0] = '!'
	if got, ok := cachedEconomicPipelineVersion(cache, []byte("first"), "pin"); !ok || got != NativeEconomicPipelineV1 {
		t.Fatal("owned cache graph/key mutated", got, ok)
	}
	for _, query := range []struct {
		raw []byte
		pin string
	}{{[]byte("!irst"), "pin"}, {[]byte("first"), "wrong"}, {nil, "pin"}, {[]byte{}, "pin"}} {
		if _, ok := cachedEconomicPipelineVersion(cache, query.raw, query.pin); ok {
			t.Fatal("abbreviated/pin/nil lookup matched")
		}
	}
	for _, key := range []string{"second", "third"} {
		if _, err := cache.get([]byte(key), "pin", load); err != nil {
			t.Fatal(err)
		}
	}
	if _, ok := cachedEconomicPipelineVersion(cache, []byte("first"), "pin"); ok {
		t.Fatal("eviction retained selector")
	}
	cache.maxEntries = 0
	if _, ok := cachedEconomicPipelineVersion(cache, []byte("third"), "pin"); ok {
		t.Fatal("disabled cache used retained graph")
	}
	cache.maxEntries = 2
	cache.maxBytes = 2
	if _, ok := cachedEconomicPipelineVersion(cache, []byte("third"), "pin"); ok {
		t.Fatal("oversized lookup borrowed retained graph")
	}
	empty := newRulesCache[RuntimeRules](2, 32, cloneRuntime)
	if _, err := empty.get(nil, "pin", load); err != nil {
		t.Fatal(err)
	}
	if _, ok := cachedEconomicPipelineVersion(empty, []byte{}, "pin"); ok {
		t.Fatal("nil/empty namespaces collapsed")
	}
}

func TestEconomicPipelineMetadataConcurrentEvictionNeverExposesGraph(t *testing.T) {
	cache := newRulesCache[RuntimeRules](2, 32, cloneRuntime)
	var group sync.WaitGroup
	for worker := 0; worker < 4; worker++ {
		group.Add(1)
		go func(worker int) {
			defer group.Done()
			for n := 0; n < 32; n++ {
				key := []byte(fmt.Sprint((worker + n) % 4))
				version := string(key)
				value, err := cache.get(key, "pin", func() (RuntimeRules, error) {
					return RuntimeRules{NativeEconomy: &RuntimeNativeEconomy{PipelineVersion: version}}, nil
				})
				if err != nil {
					t.Error(err)
					return
				}
				value.NativeEconomy.PipelineVersion = "mutated output"
				if got, ok := cachedEconomicPipelineVersion(cache, key, "pin"); ok && got != version {
					t.Error("eviction/caller mutation changed immutable selector", got, version)
				}
			}
		}(worker)
	}
	group.Wait()
}
