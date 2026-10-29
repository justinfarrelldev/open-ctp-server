package rules

import (
	"bytes"
	"encoding/json"
	"math"
	"testing"
)

// buildingutil_GetDefendersBonus sums effective buildings in native DB order;
// CityData::GetDefendersBonus multiplies by the ACTUAL government DefenseCoef.
func TestOriginalCityDefensePreservesFractionsKnownZeroAndNativeSumOrder(t *testing.T) {
	db := RetailRules{Buildings: []RetailBuilding{{ID: "Z", FloatValues: map[string]float64{"DefendersPercent": 0.125}}, {ID: "A", FloatValues: map[string]float64{"DefendersPercent": 0.3333333333333333}}, {ID: "NONE"}}, Governments: []RetailGovernment{{ID: "G", FloatValues: map[string]float64{"DefenseCoef": 1.5}}}}
	runtime := ProjectRetailRuntime(db)
	government := runtime.Governments[0]
	var buildings []RuntimeProduction
	for _, id := range []string{"A", "Z", "NONE"} {
		for _, item := range runtime.Production {
			if item.ID == id {
				buildings = append(buildings, item)
			}
		}
	}
	bonus, known, err := OriginalCityDefenderBonus(government, buildings)
	if err != nil || !known || bonus != (0.125+0.3333333333333333)*1.5 {
		t.Fatalf("native fractional city bonus=%g known=%t err=%v", bonus, known, err)
	}
	if buildings[0].OriginalDefense.SourceIndex != 2 || buildings[1].OriginalDefense.SourceIndex != 1 || buildings[2].OriginalDefense.DefendersPercent != 0 {
		t.Fatal("source DB order/known absent optional bonus lost")
	}
	government.DefenseCoef = 0
	bonus, known, err = OriginalCityDefenderBonus(government, buildings)
	if err != nil || !known || bonus != 0 {
		t.Fatal("explicit native zero coefficient confused with unavailable legacy metadata")
	}
	ordered := []RuntimeProduction{{ID: "third", Kind: "building", OriginalDefense: &RuntimeBuildingDefense{Version: OriginalCityDefenseVersion, SourceIndex: 3, DefendersPercent: -1e16}}, {ID: "first", Kind: "building", OriginalDefense: &RuntimeBuildingDefense{Version: OriginalCityDefenseVersion, SourceIndex: 1, DefendersPercent: 1e16}}, {ID: "second", Kind: "building", OriginalDefense: &RuntimeBuildingDefense{Version: OriginalCityDefenseVersion, SourceIndex: 2, DefendersPercent: 1}}}
	government.DefenseCoef = 1
	bonus, known, err = OriginalCityDefenderBonus(government, ordered)
	if err != nil || !known || bonus != 0 {
		t.Fatal("ID/caller ordering replaced native sequential double addition")
	}
}
func TestOriginalCityDefenseNeverInfersNativeBonusFromLossyEffectsOrDefaults(t *testing.T) {
	government := RuntimeGovernmentDefinition{ID: "G", DefenseCoef: 2}
	building := RuntimeProduction{ID: "WALL", Kind: "building", Effects: []RuntimeStarterEffect{{Kind: "combat_defense", Value: 33}}}
	if _, known, err := OriginalCityDefenderBonus(government, []RuntimeProduction{building}); err != nil || known {
		t.Fatal("legacy government/combat percent fabricated exact source bonus")
	}
	government.OriginalDefense = &RuntimeGovernmentDefense{Version: OriginalCityDefenseVersion}
	if _, known, err := OriginalCityDefenderBonus(government, []RuntimeProduction{building}); err != nil || known {
		t.Fatal("legacy building inferred from rounded combat effects")
	}
	bonus, known, err := OriginalCityDefenderBonus(government, nil)
	if err != nil || !known || bonus != 0 {
		t.Fatal("known no effective buildings did not sum zero with a pinned government")
	}
	raw, err := json.Marshal(RuntimeProduction{ID: "old", Kind: "building"})
	if err != nil || bytes.Contains(raw, []byte("original_defense")) {
		t.Fatal("legacy absent profile changed serialized rule bytes")
	}
	building.OriginalDefense = &RuntimeBuildingDefense{Version: "future", SourceIndex: 1}
	if _, _, err := OriginalCityDefenderBonus(government, []RuntimeProduction{building}); err == nil {
		t.Fatal("future native defense profile accepted")
	}
	building.OriginalDefense = &RuntimeBuildingDefense{Version: OriginalCityDefenseVersion, SourceIndex: 1, DefendersPercent: math.MaxFloat64}
	if _, _, err := OriginalCityDefenderBonus(government, []RuntimeProduction{building}); err == nil {
		t.Fatal("nonfinite source bonus product accepted")
	}
}
