package rules

import (
	"bytes"
	"encoding/json"
	"math"
	"testing"
)

func TestRetailCellSettlementScoreProjectionAndSourceArithmetic(t *testing.T) {
	// Source Cell::GetScore: base + optional city + river + BASE again for good.
	// It is not a sum of food/production/gold yields or a hidden city preference.
	db := RetailRules{Terrains: []RetailTerrain{{ID: "TERRAIN_TEST", MovementTypes: []string{"Land"}, EnvBase: RetailTerrainModifiers{Score: 10, Movement: 100}, EnvRiver: RetailTerrainModifiers{Score: 3}, EnvCity: RetailTerrainModifiers{Score: 7}}}}
	movement := ProjectRetailRuntime(db).Movement
	if movement.SettlementScoreVersion != CellSettlementScoreVersion || movement.Terrains[0].CityStartScore != 7 {
		t.Fatalf("score data not projected: %+v", movement)
	}
	for _, tc := range []struct {
		city, river, good bool
		want              int64
	}{{false, false, false, 10}, {true, false, false, 17}, {false, true, false, 13}, {false, false, true, 20}, {true, true, true, 30}} {
		value, known := movement.CellSettlementScore("TERRAIN_TEST", tc.city, tc.river, tc.good)
		if !known || value != tc.want {
			t.Fatalf("cell score city%v river%v good%v=%d %v", tc.city, tc.river, tc.good, value, known)
		}
	}
	movement.SettlementScoreVersion = ""
	if _, known := movement.CellSettlementScore("TERRAIN_TEST", true, true, true); known {
		t.Fatal("legacy movement pin invented complete score data")
	}
}
func settlementRuntimeFixture() RuntimeRules {
	return RuntimeRules{CompatibilityVersion: CTP2CompatibilityVersion, Family: "retail", Starter: RuntimeStarter{Domain: "land", Movement: 1, Health: 1}, Units: []RuntimeUnitDefinition{{ID: "UNIT_TEST", Domain: "land", Movement: 1, Health: 1}}, Production: []RuntimeProduction{{ID: "UNIT_TEST", Kind: "unit"}}, Movement: RuntimeMovement{Configured: true, SettlementScoreVersion: CellSettlementScoreVersion, Terrains: []RuntimeTerrain{{ID: "TERRAIN_TEST", Cost: 100, Domains: []string{"land"}, StartScore: 10, CityStartScore: 7, RiverStartScore: 3}}}}
}
func TestCellSettlementScoresRequireACompleteClosedTerrainTable(t *testing.T) {
	for _, change := range []func(*RuntimeRules){
		func(r *RuntimeRules) { r.Movement.Terrains = append(r.Movement.Terrains, r.Movement.Terrains[0]) },
		func(r *RuntimeRules) { r.Movement.Terrains[0].ID = "" },
	} {
		r := settlementRuntimeFixture()
		change(&r)
		body, hash, err := CanonicalRuntimeDefinitions(r)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := CompileRuntime(body, hash); err == nil {
			t.Fatal("non-closed score terrain table admitted")
		}
	}
	movement := settlementRuntimeFixture().Movement
	movement.Configured = false
	if _, known := movement.CellSettlementScore("TERRAIN_TEST", false, false, false); known {
		t.Fatal("unconfigured movement advertised complete score data")
	}
	empty := ProjectRetailRuntime(RetailRules{})
	if empty.Movement.SettlementScoreVersion != "" {
		t.Fatal("empty catalog advertised complete settlement coefficients")
	}
}

func TestCellSettlementScorePinRoundTripLegacyOmissionAndAdmission(t *testing.T) {
	runtime := settlementRuntimeFixture()
	definitions, hash, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	restarted, err := CompileRuntime(definitions, hash)
	if err != nil {
		t.Fatal(err)
	}
	value, known := restarted.Movement.CellSettlementScore("TERRAIN_TEST", true, true, true)
	if !known || value != 30 {
		t.Fatal("score pin restart changed")
	}
	legacy := runtime
	legacy.Movement.SettlementScoreVersion = ""
	legacy.Movement.Terrains = append([]RuntimeTerrain(nil), legacy.Movement.Terrains...)
	legacy.Movement.Terrains[0].CityStartScore = 0
	old, oldHash, err := CanonicalRuntimeDefinitions(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(old, []byte("settlement_score_version")) || bytes.Contains(old, []byte("city_start_score")) {
		t.Fatal("legacy pin gained score-policy bytes")
	}
	if _, err := CompileRuntime(old, oldHash); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*RuntimeRules){func(r *RuntimeRules) { r.Movement.SettlementScoreVersion = "future" }, func(r *RuntimeRules) { r.Movement.Terrains[0].CityStartScore = math.MaxInt32 + 1 }, func(r *RuntimeRules) { r.Movement.SettlementScoreVersion = "" }} {
		r := settlementRuntimeFixture()
		mutate(&r)
		body, hash, err := CanonicalRuntimeDefinitions(r)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := CompileRuntime(body, hash); err == nil {
			t.Fatal("malformed/unversioned score policy admitted")
		}
	}
	// Unknown terrain and valid-source sum overflow are unavailable, never unsafe
	// int32 conversion or a fabricated score. No mutable state/RNG is involved.
	if _, known := restarted.Movement.CellSettlementScore("missing", false, false, false); known {
		t.Fatal("unknown terrain scored")
	}
	overflow := settlementRuntimeFixture().Movement
	overflow.Terrains[0].StartScore = math.MaxInt32
	if _, known := overflow.CellSettlementScore("TERRAIN_TEST", false, false, true); known {
		t.Fatal("source sum overflow accepted")
	}
	raw, err := json.Marshal(runtime.Movement)
	if err != nil || !json.Valid(raw) {
		t.Fatal("score data is not ordinary versioned static JSON")
	}
}
