package engine

import (
	"bytes"
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func BenchmarkGuardedRuntimePG97(b *testing.B) {
	s := capturedBatchState(b)
	p, e := readOnlyRuntimeForState(s)
	if e != nil {
		b.Fatal(e)
	}
	r := rules.CloneRuntimeRules(*p)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		g, e := captureGuardedWorld(s, &r)
		if e != nil {
			b.Fatal(e)
		}
		if ok, e := g.matches(s, &r); !ok || e != nil {
			b.Fatal(ok, e)
		}
	}
}

func TestGuardedRuntimeWire(t *testing.T) {
	r := rules.RuntimeRules{
		Family:              strings.Repeat("x", 64<<10),
		NativeActionContext: &rules.RuntimeNativeActionContext{Version: "\xff", Floats: map[string]float64{"k": 0}},
		NativeEconomy:       &rules.RuntimeNativeEconomy{Buildings: []rules.NativeEconomyAsset{{RawFields: json.RawMessage(`{"x":1}`)}}},
	}
	p := rules.CloneRuntimeRules(r)
	// Even if the caller has an alias to a descendant used to seed the wire
	// cache, mutating it after capture must never mutate the comparison key.
	r.NativeActionContext.Floats = p.NativeActionContext.Floats
	old := recentValidationRules.Swap(&validationRulesEntry{definitions: r.Family, graph: &p})
	defer recentValidationRules.Store(old)
	s := State{}
	base, err := nativeWorldRuntimeSnapshot(s, &r)
	if err != nil {
		t.Fatal(err)
	}
	g, e := captureGuardedWorld(s, &r)
	if e != nil {
		t.Fatal(e)
	}
	if bytes.Contains(g.rest, []byte(r.Family)) {
		t.Fatal("guard retained inline runtime")
	}
	check := func() {
		t.Helper()
		raw, want := nativeWorldRuntimeSnapshot(s, &r)
		ok, e := g.matches(s, &r)
		if (want == nil) != (e == nil) || e != nil && e.Error() != want.Error() || ok != bytes.Equal(raw, base) {
			t.Fatal(ok, e, want)
		}
	}
	check()
	r.NativeActionContext.Floats["k"] = math.Copysign(0, -1)
	check()
	r.NativeActionContext.Floats["k"] = 0
	check()
	r.NativeActionContext.Version = "\xfe"
	check()
	r.Orders = []rules.RuntimeOrderDefinition{}
	check()
	r.NativeActionContext.Floats["k"] = math.Copysign(0, -1)
	check()
	r.NativeActionContext.Floats["k"] = 0
	r.NativeEconomy.Buildings[0].RawFields = json.RawMessage(`{ "x" : 1 }`)
	check()
	r.NativeEconomy.Buildings[0].RawFields = json.RawMessage(`{`)
	check()
	r.NativeEconomy.Buildings[0].RawFields = json.RawMessage(`{"x":1}`)
	entry := recentValidationRules.Swap(nil) // eviction must preserve exact wire comparisons
	check()
	recentValidationRules.Store(entry)
	r.NativeActionContext.Floats["k"] = math.NaN()
	check()
	s.Rules.Definitions = json.RawMessage(`{`)
	check()
	_, want := nativeWorldRuntimeSnapshot(s, &r)
	if _, err := captureGuardedWorld(s, &r); err == nil || err.Error() != want.Error() {
		t.Fatal(err, want)
	}
}

func TestGuardRuntimeWireBounds(t *testing.T) {
	old := recentValidationRules.Swap(nil)
	defer recentValidationRules.Store(old)
	r := rules.RuntimeRules{Family: strings.Repeat("a", 64<<10)}
	if guardRuntimeWire(&r) != "" {
		t.Fatal("created key without a verified entry")
	}
	for _, tc := range []struct {
		name                string
		definitions, family int
		want                bool
	}{
		{"small input", (64 << 10) - 1, 64 << 10, false},
		{"large input", maxGuardPinBytes + 1, 64 << 10, false},
		{"small runtime", 64 << 10, 3, false},
		{"large runtime", 64 << 10, maxGuardPinBytes, false},
		{"admitted", 64 << 10, 64 << 10, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r.Family = strings.Repeat("a", tc.family)
			recentValidationRules.Store(&validationRulesEntry{definitions: strings.Repeat("b", tc.definitions), graph: &r})
			if got := guardRuntimeWire(&r) != ""; got != tc.want {
				t.Fatalf("admitted=%v, want %v", got, tc.want)
			}
		})
	}
}
