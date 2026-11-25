package rules

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func playerFiscalRuntimeFixture() RuntimeRules {
	cap0, cap73 := 0, 73
	r := RuntimeRules{Family: "test", CompatibilityVersion: CTP2CompatibilityVersion, Governments: []RuntimeGovernmentDefinition{{ID: "zero", Fiscal: &RuntimeGovernmentFiscal{Version: OriginalGovernmentFiscalVersion, MaxScienceRate: 0}, MaxSciencePercent: &cap0}, {ID: "one", Fiscal: &RuntimeGovernmentFiscal{Version: OriginalGovernmentFiscalVersion, MaxScienceRate: .73}, MaxSciencePercent: &cap73}}, PlayerFiscalInitialization: &RuntimePlayerFiscalInitialization{Version: PlayerFiscalInitializationVersion, GovernmentOrder: []string{"zero", "one"}, PublicWorksPercent: 37}}
	sortRuntimeProjection(&r)
	return r
}
func TestPlayerFiscalInitializationClosedRulesAndExactCaps(t *testing.T) {
	r := playerFiscalRuntimeFixture()
	if err := validatePlayerFiscalInitialization(r); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(r.PlayerFiscalInitialization)
	if err != nil {
		t.Fatal(err)
	}
	var next RuntimePlayerFiscalInitialization
	if err := json.Unmarshal(raw, &next); err != nil || !reflect.DeepEqual(next, *r.PlayerFiscalInitialization) {
		t.Fatal("profile changed", err)
	}
	for _, invalid := range []string{`null`, `{}`, strings.Replace(string(raw), `"version":`, `"unknown":`, 1), strings.Replace(string(raw), `"public_works_percent":37`, `"public_works_percent":null`, 1), strings.Replace(string(raw), `"public_works_percent":37`, `"public_works_percent":101`, 1), strings.Replace(string(raw), `"government_order":["zero","one"]`, `"government_order":null`, 1), strings.Replace(string(raw), `"version":`, `"version":"bad","version":`, 1)} {
		var got RuntimePlayerFiscalInitialization
		if err := json.Unmarshal([]byte(invalid), &got); err == nil {
			t.Fatal("invalid initial fiscal profile accepted", invalid)
		}
	}
	for _, mutate := range []func(*RuntimeRules){
		func(r *RuntimeRules) { r.PlayerFiscalInitialization.GovernmentOrder[1] = "zero" },
		func(r *RuntimeRules) { r.PlayerFiscalInitialization.GovernmentOrder[1] = "absent" },
		func(r *RuntimeRules) { r.Governments[1].Fiscal = nil },
		func(r *RuntimeRules) { r.Governments[1].Fiscal.MaxScienceRate = .333 },
		func(r *RuntimeRules) { r.Governments[1].MaxSciencePercent = nil },
		func(r *RuntimeRules) { v := 60; r.Governments[1].MaxSciencePercent = &v },
		func(r *RuntimeRules) {
			r.NativeController = &RuntimeNativeController{GovernmentOrder: []string{"one", "zero"}}
		},
	} {
		r := playerFiscalRuntimeFixture()
		mutate(&r)
		if err := validatePlayerFiscalInitialization(r); err == nil {
			t.Fatal("incomplete/inconsistent source caps/order accepted", r)
		}
	}
}
func TestRetailFiscalProjectionPreservesSourceOrderAndRequiresUnambiguousCaps(t *testing.T) {
	cap := func(rate string) RetailRawField { return RetailRawField{Key: "MaxScienceRate", Values: []string{rate}} }
	db := RetailRules{Governments: []RetailGovernment{
		{ID: "z-fallback", RawFields: []RetailRawField{cap("0")}},
		{ID: "a-first", MaxScienceRate: .73, RawFields: []RetailRawField{cap("0.73")}},
	}}
	r := ProjectRetailRuntime(db)
	if r.PlayerFiscalInitialization != nil {
		t.Fatal("generic catalog unexpectedly activated new-game constructor")
	}
	var err error
	r.PlayerFiscalInitialization, err = ProjectPlayerFiscalInitialization(db)
	if err != nil {
		t.Fatal(err)
	}
	if got := r.PlayerFiscalInitialization; !reflect.DeepEqual(got.GovernmentOrder, []string{"z-fallback", "a-first"}) || got.PublicWorksPercent != 20 {
		t.Fatalf("unexpected projected source fiscal defaults: %+v", got)
	}
	if err := validatePlayerFiscalInitialization(r); err != nil {
		t.Fatal(err)
	}
	for _, fields := range [][]RetailRawField{nil, {cap("0.73"), cap("0.42")}} {
		db.Governments[1].RawFields = fields
		if _, err := ProjectPlayerFiscalInitialization(db); err == nil {
			t.Fatalf("missing or ambiguous source cap accepted: %v", fields)
		}
	}
}

func TestPlayerFiscalInitializationRootCannotBeAliasedNulledOrDiscarded(t *testing.T) {
	r := playerFiscalRuntimeFixture()
	child, err := json.Marshal(r.PlayerFiscalInitialization)
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{
		`{"player_fiscal_initialization":null}`,
		`{"Player_Fiscal_Initialization":` + string(child) + `}`,
		`{"player_fiscal_initialization":` + string(child) + `,"player_fiscal_initialization":` + string(child) + `}`,
		`{"records":[],"player_fiscal_initialization":` + string(child) + `}`,
	} {
		canonical, err := CanonicalDefinitions([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256(canonical)
		if _, err := CompileRuntime([]byte(raw), hex.EncodeToString(digest[:])); err == nil || !strings.Contains(err.Error(), "player fiscal initialization") {
			t.Fatalf("root admission failed to identify malformed fiscal selector: %v (%s)", err, raw)
		}
	}
}
