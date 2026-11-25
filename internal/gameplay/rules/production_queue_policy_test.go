package rules

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"
)

func queuePolicyRuntime(t *testing.T) RuntimeRules {
	t.Helper()
	catalog, err := ServerOwnedSyntheticRuleset()
	if err != nil {
		t.Fatal(err)
	}
	r, err := CompileRuntime(catalog.CanonicalJSON, catalog.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	r.ManagementTimingVersion = OriginalManagementTimingVersion
	r.ProductionTimingVersion = OwnerProductionCadenceVersion
	r.ProductionQueuePolicy = &RuntimeProductionQueuePolicy{Version: ProductionQueuePolicyVersion, SourceSHA256: strings.Repeat("a", 64), ChangePenaltyPercent: 25}
	return r
}
func TestProductionQueueSourcePenaltyPercentAndClamp(t *testing.T) {
	for _, row := range []struct {
		raw  string
		want float64
	}{{"25", .75}, {"0", 1}, {"100", 0}, {"125", 0}, {"-25", 1}, {"12.5", .875}} {
		source := []byte("# ignored\nCHANGE_CURRENTLY_BUILDING_ITEM_PENALTY " + row.raw + "\n")
		p, err := CompileProductionQueuePolicy(source)
		if err != nil || p == nil {
			t.Fatalf("known source penalty %s unavailable: %+v %v", row.raw, p, err)
		}
		if p.Version != ProductionQueuePolicyVersion || p.SourceSHA256 != fmt.Sprintf("%x", sha256.Sum256(source)) || p.RetentionCoefficient() != row.want {
			t.Fatal("wrong source loss/retention or identity", p, row.want)
		}
	}
	for _, source := range []string{"CHANGE_CURRENTLY_BUILDING_ITEM_PENALTY", "CHANGE_CURRENTLY_BUILDING_ITEM_PENALTY NaN", "CHANGE_CURRENTLY_BUILDING_ITEM_PENALTY 25\nCHANGE_CURRENTLY_BUILDING_ITEM_PENALTY 25"} {
		if _, err := CompileProductionQueuePolicy([]byte(source)); err == nil {
			t.Fatal("ambiguous/nonfinite source accepted", source)
		}
	}
	p, err := CompileProductionQueuePolicy([]byte("OTHER 25"))
	if p != nil || err != nil {
		t.Fatal("absent source must remain unknown", p, err)
	}
}

func TestProductionQueuePolicyClosedWireSelection(t *testing.T) {
	r := queuePolicyRuntime(t)
	raw, hash, err := CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CompileRuntime(raw, hash); err != nil {
		t.Fatal("valid profile", err)
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatal(err)
	}
	encoded := root["production_queue_policy"]
	for _, bad := range []string{"null", `{}`, `{"version":"future"}`, strings.Replace(string(encoded), `"version":`, `"VERSION":`, 1), strings.Replace(string(encoded), `"source_sha256":`, `"source_sha256":null,"source_sha256":`, 1), string(encoded[:len(encoded)-1]) + `,"other":1}`} {
		input := bytes.Replace(raw, encoded, []byte(bad), 1)
		canonical, err := CanonicalDefinitions(input)
		if err != nil {
			continue
		}
		sum := fmt.Sprintf("%x", sha256.Sum256(canonical))
		if _, err := CompileRuntime(input, sum); err == nil {
			t.Fatal("bad queue child accepted", bad)
		}
	}
	recordInput := append(append([]byte(nil), raw[:len(raw)-1]...), []byte(`,"records":[]}`)...)
	recordCanonical, err := CanonicalDefinitions(recordInput)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CompileRuntime(recordInput, fmt.Sprintf("%x", sha256.Sum256(recordCanonical))); err == nil {
		t.Fatal("record format discarded queue selection")
	}
	for _, key := range []string{`"Production_Queue_Policy":`, `"production_queue_policy":null,"production_queue_policy":`} {
		input := bytes.Replace(raw, []byte(`"production_queue_policy":`), []byte(key), 1)
		canonical, err := CanonicalDefinitions(input)
		if err != nil {
			continue
		}
		sum := fmt.Sprintf("%x", sha256.Sum256(canonical))
		if _, err := CompileRuntime(input, sum); err == nil {
			t.Fatal("bad queue parent accepted", key)
		}
	}
}

func TestProductionQueuePolicyCannotDiscardOrMisbindSourceSelection(t *testing.T) {
	for _, mutate := range []func(*RuntimeRules){func(r *RuntimeRules) { r.ProductionQueuePolicy.Version = "future" }, func(r *RuntimeRules) { r.ProductionQueuePolicy.SourceSHA256 = "invalid" }, func(r *RuntimeRules) { r.ProductionQueuePolicy.ChangePenaltyPercent = math.Inf(1) }, func(r *RuntimeRules) { r.ProductionTimingVersion = "" }, func(r *RuntimeRules) { r.ManagementTimingVersion = "" }} {
		r := queuePolicyRuntime(t)
		mutate(&r)
		canonical, hash, err := CanonicalRuntimeDefinitions(r)
		if err != nil {
			continue
		}
		if _, err := CompileRuntime(canonical, hash); err == nil {
			t.Fatal("unsupported/missing source/owner clock accepted", r.ProductionQueuePolicy)
		}
	}
}
