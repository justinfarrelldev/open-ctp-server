package rules

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestOriginalGovernmentEligibilityClosedDecoderAndCacheOwnership(t *testing.T) {
	for _, raw := range []string{`{"version":"ctp2-source-government-eligibility-v1"}`, `{"version":"ctp2-source-government-eligibility-v1","obsolete_by":null}`, `{"version":"ctp2-source-government-eligibility-v1","obsolete_by":[],"future":1}`, `{"version":"ctp2-source-government-eligibility-v1","obsolete_by":[],"obsolete_by":[]}`} {
		var p RuntimeGovernmentEligibility
		if err := json.Unmarshal([]byte(raw), &p); err == nil {
			t.Fatal("unknown/missing/null/duplicate government metadata admitted")
		}
	}
	runtime := settlementRuntimeFixture()
	runtime.Advances = []RuntimeAdvanceDefinition{{ID: "A", Cost: 1}}
	runtime.Governments = []RuntimeGovernmentDefinition{{ID: "G", Eligibility: &RuntimeGovernmentEligibility{Version: OriginalGovernmentEligibilityVersion, ObsoleteBy: []string{"A"}}}}
	raw, hash, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	first, err := CompileRuntime(raw, hash)
	if err != nil {
		t.Fatal(err)
	}
	first.Governments[0].Eligibility.ObsoleteBy[0] = "changed"
	second, err := CompileRuntime(raw, hash)
	if err != nil || second.Governments[0].Eligibility.ObsoleteBy[0] != "A" {
		t.Fatal("mutable caller corrupted government profile cache", err)
	}
}

func TestOriginalGovernmentEligibilityProjectsCompleteObsoleteListWithoutLegacyDefault(t *testing.T) {
	db := RetailRules{Governments: []RetailGovernment{{ID: "G", RawFields: []RetailRawField{{Key: "ObsoleteAdvance", Values: []string{"A"}}, {Key: "ObsoleteAdvance", Values: []string{"B"}}}}}}
	projected := ProjectRetailRuntime(db)
	profile := projected.Governments[0].Eligibility
	if profile == nil || profile.Version != OriginalGovernmentEligibilityVersion || len(profile.ObsoleteBy) != 2 || profile.ObsoleteBy[0] != "A" || profile.ObsoleteBy[1] != "B" {
		t.Fatal("native government obsolete list lost", profile)
	}
	legacy := settlementRuntimeFixture()
	legacy.Governments = []RuntimeGovernmentDefinition{{ID: "G"}}
	raw, hash, err := CanonicalRuntimeDefinitions(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("eligibility")) {
		t.Fatal("old government pin migrated")
	}
	if _, err := CompileRuntime(raw, hash); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"version", "missing", "duplicate"} {
		t.Run(kind, func(t *testing.T) {
			copy := legacy
			copy.Governments = append([]RuntimeGovernmentDefinition(nil), legacy.Governments...)
			p := &RuntimeGovernmentEligibility{Version: OriginalGovernmentEligibilityVersion, ObsoleteBy: []string{}}
			switch kind {
			case "version":
				p.Version = "future"
			case "missing":
				p.ObsoleteBy = nil
			case "duplicate":
				p.ObsoleteBy = []string{"A", "A"}
			}
			copy.Governments[0].Eligibility = p
			raw, hash, err := CanonicalRuntimeDefinitions(copy)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := CompileRuntime(raw, hash); err == nil {
				t.Fatal("invalid government eligibility metadata admitted")
			}
		})
	}
	var decoded RuntimeGovernmentEligibility
	if err := json.Unmarshal([]byte(`{"version":"ctp2-source-government-eligibility-v1","obsolete_by":[]}`), &decoded); err != nil {
		t.Fatal(err)
	}
}
