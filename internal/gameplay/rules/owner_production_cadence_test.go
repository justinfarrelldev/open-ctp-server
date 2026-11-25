package rules

import (
	"encoding/json"
	"testing"
)

func TestOwnerProductionTimingExplicitRoundTripAndOmittedPinCompatibility(t *testing.T) {
	f, err := ServerOwnedSyntheticRuleset()
	if err != nil {
		t.Fatal(err)
	}
	r, err := CompileRuntime(f.CanonicalJSON, f.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(raw, &fields)
	if _, present := fields["production_timing_version"]; present {
		t.Fatal("old runtime gained an implicit owner cadence")
	}
	r.ProductionTimingVersion = OwnerProductionCadenceVersion
	raw, hash, err := CanonicalRuntimeDefinitions(r)
	if err == nil {
		_, err = CompileRuntime(raw, hash)
	}
	if err == nil {
		t.Fatal("owner timing selected without immediate management dependency")
	}
	r.ManagementTimingVersion = OriginalManagementTimingVersion
	raw, hash, err = CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	got, err := CompileRuntime(raw, hash)
	if err != nil || got.ProductionTimingVersion != OwnerProductionCadenceVersion {
		t.Fatal("explicit timing selector lost on canonical restart", err)
	}
}

func TestProductionTimingScalarMetadataRequiresExactOwnedCacheKey(t *testing.T) {
	cache := newRulesCache(2, 4096, cloneRuntime)
	calls := 0
	load := func() (RuntimeRules, error) {
		calls++
		return RuntimeRules{ProductionTimingVersion: OwnerProductionCadenceVersion}, nil
	}
	if _, err := cache.get([]byte("first"), "pin", load); err != nil {
		t.Fatal(err)
	}
	if v, known := cachedProductionTimingVersion(cache, []byte("first"), "pin"); !known || v != OwnerProductionCadenceVersion {
		t.Fatal(v, known)
	}
	for _, query := range []struct {
		raw []byte
		pin string
	}{{[]byte("First"), "pin"}, {[]byte("first"), "other"}, {nil, "pin"}, {[]byte{}, "pin"}} {
		if _, known := cachedProductionTimingVersion(cache, query.raw, query.pin); known {
			t.Fatal("metadata key aliased unvalidated input", query)
		}
	}
	for _, key := range []string{"second", "third"} {
		if _, err := cache.get([]byte(key), "pin", load); err != nil {
			t.Fatal(err)
		}
	}
	if _, known := cachedProductionTimingVersion(cache, []byte("first"), "pin"); known {
		t.Fatal("evicted static value survived FIFO")
	}
	if calls != 3 {
		t.Fatal("metadata reader invoked mutable loader", calls)
	}
	nilCache := newRulesCache(2, 4096, cloneRuntime)
	if _, err := nilCache.get(nil, "pin", load); err != nil {
		t.Fatal(err)
	}
	if _, known := cachedProductionTimingVersion(nilCache, nil, "pin"); !known {
		t.Fatal("nil key missing")
	}
	if _, known := cachedProductionTimingVersion(nilCache, []byte{}, "pin"); known {
		t.Fatal("nil and nonnil empty input aliased")
	}
	disabled := newRulesCache(0, 4096, cloneRuntime)
	if _, known := cachedProductionTimingVersion(disabled, []byte("first"), "pin"); known {
		t.Fatal("disabled cache supplied authority")
	}
	f, err := ServerOwnedSyntheticRuleset()
	if err != nil {
		t.Fatal(err)
	}
	if v, err := ProductionTimingVersion(f.CanonicalJSON, f.ContentHash); err != nil || v != "" {
		t.Fatal(v, err)
	}
	bad := append([]byte(nil), f.CanonicalJSON...)
	bad[len(bad)/2] ^= 1
	if _, err := ProductionTimingVersion(bad, f.ContentHash); err == nil {
		t.Fatal("corrupt exact pin obtained metadata")
	}
}

func TestOwnerProductionTimingSelectionCannotDowngradeOrAlias(t *testing.T) {
	const v = `"ctp2-owner-production-cadence-v1"`
	for _, raw := range []string{`{"production_timing_version":null}`, `{"production_timing_version":""}`, `{"Production_Timing_Version":` + v + `}`, `{"production_timing_version":` + v + `,"production_timing_version":` + v + `}`, `{"records":[],"production_timing_version":` + v + `}`, `{"production_timing_version":"future"}`} {
		if err := validateRuntimePolicyProfilesJSON([]byte(raw)); err == nil {
			t.Fatal("explicit owner production policy silently discarded or downgraded", raw)
		}
	}
	if err := validateRuntimePolicyProfilesJSON([]byte(`{"production_timing_version":` + v + `}`)); err != nil {
		t.Fatal(err)
	}
	if err := validateRuntimePolicyProfilesJSON([]byte(`{}`)); err != nil {
		t.Fatal("omitted old policy rejected", err)
	}
}
