package rules

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
)

func TestCityCenterYieldPolicyCannotBeDiscardedByRecordFormat(t *testing.T) {
	fixture, err := ServerOwnedSyntheticRuleset()
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(fixture.CanonicalJSON, &root); err != nil {
		t.Fatal(err)
	}
	root["movement"] = json.RawMessage(`{"city_center_yield_version":"ctp2-additive-city-center-v1"}`)
	raw, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CompileRuntime(raw, fmt.Sprintf("%x", sha256.Sum256(raw))); err == nil {
		t.Fatal("record-format rules silently discarded explicitly selected city yield policy")
	}
}
func TestCityCenterYieldSelectorRejectsAmbiguousNullFoldedAndRepeatedFields(t *testing.T) {
	const v = `"ctp2-additive-city-center-v1"`
	for _, raw := range []string{
		`{"movement":{"city_center_yield_version":null}}`,
		`{"movement":{"city_center_yield_version":""}}`,
		`{"movement":{"City_Center_Yield_Version":` + v + `}}`,
		`{"Movement":{"city_center_yield_version":` + v + `}}`,
		`{"movement":{"city_center_yield_version":` + v + `,"city_center_yield_version":` + v + `}}`,
		`{"movement":{"city_center_yield_version":` + v + `},"movement":{}}`,
	} {
		if err := validateRuntimePolicyProfilesJSON([]byte(raw)); err == nil {
			t.Fatal("uncertain city yield policy accepted", raw)
		}
	}
	if err := validateRuntimePolicyProfilesJSON([]byte(`{"movement":{"city_center_yield_version":` + v + `}}`)); err != nil {
		t.Fatal(err)
	}
}

func TestRetailCityCenterYieldPolicyIsExplicitAndLegacyOmitted(t *testing.T) {
	r := ProjectRetailRuntime(RetailRules{})
	if r.Movement.CityCenterYieldVersion != AdditiveCityCenterYieldVersion {
		t.Fatal("new retail imports did not select released additive terrain yield")
	}
	raw, err := json.Marshal(RuntimeMovement{})
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(raw, &fields)
	if _, present := fields["city_center_yield_version"]; present {
		t.Fatal("old movement pins silently gained a selector")
	}
}
