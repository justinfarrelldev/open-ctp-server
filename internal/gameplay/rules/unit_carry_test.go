package rules

import "testing"

// Unit::UnitCanCarry: exact CanCarry size/movement pairs; Small->Medium->Large
// else-if SIZE precedence, no missing-size default, Sea not ShallowWater,
// Mountain not Land. Free slots are a separate army allocation predicate.
func TestOriginalUnitCanCarryUsesExactNativeMasksWithoutDomainOrSizeGuesses(t *testing.T) {
	carrier := projectRetailUnit(RetailUnit{MovementTypes: []string{"Sea"}, CanCarry: []string{"SmallAir", "MedLand", "LargeWater"}, CargoMax: 3})
	if carrier.Mobility == nil || carrier.Mobility.Carry != NativeCarrySmallAir|NativeCarryMedLand|NativeCarryLargeWater {
		t.Fatal("exact public CanCarry bits lost")
	}
	for _, tc := range []struct {
		name     string
		movement []string
		sizes    []string
		want     bool
	}{
		{"small air", []string{"Air"}, []string{"Small"}, true}, {"mixed land air", []string{"Land", "Air"}, []string{"Small"}, true}, {"medium land", []string{"Land"}, []string{"Medium"}, true}, {"large sea", []string{"Sea"}, []string{"Large"}, true}, {"large shallow", []string{"ShallowWater"}, []string{"Large"}, false}, {"medium mountain", []string{"Mountain"}, []string{"Medium"}, false}, {"no size", []string{"Air"}, nil, false}, {"small before medium", []string{"Land"}, []string{"Small", "Medium"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			unit := RetailUnit{MovementTypes: tc.movement}
			for _, size := range tc.sizes {
				unit.RawFields = append(unit.RawFields, RetailRawField{Key: "Size", Values: []string{size}})
			}
			allowed, known, err := OriginalUnitCanCarry(carrier, projectRetailUnit(unit))
			if err != nil || !known || allowed != tc.want {
				t.Fatalf("native carry=%v known%v err%v want%v", allowed, known, err, tc.want)
			}
		})
	}
	passenger := projectRetailUnit(RetailUnit{MovementTypes: []string{"Air"}, Size: "Small"})
	carrier.Mobility = nil
	if allowed, known, err := OriginalUnitCanCarry(carrier, passenger); err != nil || known || allowed {
		t.Fatal("missing native carrier metadata became an invented false/true capability")
	}
	carrier = projectRetailUnit(RetailUnit{})
	passenger.Mobility = nil
	if allowed, known, err := OriginalUnitCanCarry(carrier, passenger); err != nil || !known || allowed {
		t.Fatal("known no CanCarry bits demanded irrelevant passenger metadata")
	}
	if projectRetailUnit(RetailUnit{CanCarry: []string{"extension"}}).Mobility != nil {
		t.Fatal("unknown cargo-class extension silently certified as a complete native carrier")
	}
}
