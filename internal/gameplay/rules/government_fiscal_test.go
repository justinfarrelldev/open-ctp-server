package rules

import (
	"encoding/json"
	"testing"
)

func TestGovernmentFiscalLimitsPreserveRawSourceCapAndLegacyOmission(t *testing.T) {
	db := RetailRules{Governments: []RetailGovernment{{ID: "G", MaxScienceRate: 0.333, RawFields: []RetailRawField{{Key: "MaxScienceRate", Values: []string{"0.333"}}}}}}
	projected := ProjectRetailRuntime(db)
	if len(projected.Governments) != 1 || projected.Governments[0].Fiscal == nil || projected.Governments[0].Fiscal.Version != OriginalGovernmentFiscalVersion || projected.Governments[0].Fiscal.MaxScienceRate != 0.333 {
		t.Fatal("native fractional source cap lost or integer rounding certified")
	}
	missing := ProjectRetailRuntime(RetailRules{Governments: []RetailGovernment{{ID: "MISSING"}}})
	if missing.Governments[0].Fiscal != nil {
		t.Fatal("absent native source rate became known fiscal zero")
	}
	old := settlementRuntimeFixture()
	old.Governments = []RuntimeGovernmentDefinition{{ID: "G"}}
	raw, hash, err := CanonicalRuntimeDefinitions(old)
	if err != nil {
		t.Fatal(err)
	}
	compiled, err := CompileRuntime(raw, hash)
	if err != nil || compiled.Governments[0].Fiscal != nil {
		t.Fatal("old government limits silently migrated", err)
	}
	for _, raw := range []string{`{}`, `{"version":"ctp2-source-government-fiscal-v1"}`, `{"version":"ctp2-source-government-fiscal-v1","max_science_rate":null}`, `{"version":"ctp2-source-government-fiscal-v1","max_science_rate":0.5,"max_science_rate":0.8}`, `{"version":"ctp2-source-government-fiscal-v1","max_science_rate":0.5,"future":0}`, `{"version":"future","max_science_rate":0.5}`} {
		var limits RuntimeGovernmentFiscal
		if err := json.Unmarshal([]byte(raw), &limits); err == nil {
			t.Fatal("missing/duplicate/null/unknown fiscal limits admitted")
		}
	}
}
