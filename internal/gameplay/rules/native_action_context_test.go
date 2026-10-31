package rules

import "testing"

func TestNativeActionContextLiteralRawModifiersAndMissingIsUnknown(t *testing.T) {
	profile, err := CompileOriginalNativeActionContext([]byte("WATCHFUL_CITY_SUCCESS_MODIFIER 0.5\nWATCHFUL_CITY_DEATH_MODIFIER 1.0\nWATCHFUL_CITY_TURNS 7\nELITE_SPY_BONUS 0.0\nNON_SPACE_FUEL_COST 100\n"), []byte(`CITY_WALLS { PreventConversion 0.5 PreventSlavery 0.5 }
CITY_EMPTY { ShieldCost 1 }`))
	if err != nil {
		t.Fatal(err)
	}
	if value, known := profile.Float("WATCHFUL_CITY_SUCCESS_MODIFIER"); !known || value != .5 {
		t.Fatal("raw watchful multiplier changed")
	}
	if value, known := profile.Float("ELITE_SPY_BONUS"); !known || value != 0 {
		t.Fatal("explicit0 collapsed")
	}
	if _, known := profile.Float("MISSING"); known {
		t.Fatal("missing context coefficient became invented0")
	}
	if value, known := profile.BuildingValue("CITY_WALLS", "PreventConversion"); !known || value != .5 {
		t.Fatal("raw .5 theology was rescaled", value)
	}
	if value, known := profile.BuildingValue("CITY_EMPTY", "PreventConversion"); !known || value != 0 {
		t.Fatal("actual complete absent building flag not knownfalse")
	}
}
