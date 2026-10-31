package rules

import (
	"os"
	"path/filepath"
	"testing"
)

// Literal generated UnitRecord.cpp CauseUnhappinessData ctor defaults0/0/0;
// braces may omit fields, whereas absence of the entire block means unavailable
// native capability. No old effect helper1/100 default is an execution value.
func TestNativeUnitActionsSourceZeroVersusAbsentAndGeneratedDefaults(t *testing.T) {
	profiles, err := CompileOriginalNativeUnitActions([]byte(`UNIT_ZERO { CauseUnhappiness { Chance 0 Timer 0 Amount 0 } }
UNIT_DEFAULT { CauseUnhappiness {} }
UNIT_ABSENT { CanSoothsay }
UNIT_FRACTION { CauseUnhappiness { Chance 0.755 Timer 0 Amount -5 } }`))
	if err != nil || len(profiles) != 4 {
		t.Fatal(err)
	}
	for i, p := range profiles {
		if p.Version != OriginalNativeUnitActionsVersion || p.SourceIndex != i || len(p.SourceSHA256) != 64 {
			t.Fatal("native actual source unit identity missing", p)
		}
	}
	block, known := profiles[0].Block("CauseUnhappiness")
	if !known || block == nil || block.Floats["Chance"].Value != 0 || block.Floats["Chance"].Defaulted || block.Ints["Timer"].Value != 0 || block.Ints["Amount"].Defaulted {
		t.Fatal("explicit source zero collapsed", block)
	}
	block, known = profiles[1].Block("CauseUnhappiness")
	if !known || block == nil || !block.Floats["Chance"].Defaulted || !block.Ints["Timer"].Defaulted || !block.Ints["Amount"].Defaulted {
		t.Fatal("generated DB defaults missing/not labelled", block)
	}
	block, known = profiles[2].Block("CauseUnhappiness")
	if !known || block != nil {
		t.Fatal("absent block fabricated zero-value action", block)
	}
	block, known = profiles[3].Block("CauseUnhappiness")
	if !known || block == nil || block.Floats["Chance"].Value != .755 || block.Ints["Amount"].Value != -5 || block.Ints["Timer"].Value != 0 {
		t.Fatal("fraction/negative amount/defaults changed", block)
	}
}
func TestNativeUnitActionsDoNotBorrowAnotherUnitOrDuplicateBlock(t *testing.T) {
	profiles, err := CompileOriginalNativeUnitActions([]byte(`UNIT_A { CauseUnhappiness { Chance .2 } CauseUnhappiness { Amount 7 } ConvertCities {Chance .8 DeathChance 0} }
UNIT_B { CauseUnhappiness {Chance .9 Timer 5 Amount 6} }
UNIT_C { CauseUnhappiness {UnknownExtension 1} ConvertCities {Chance 1 DeathChance 0} }`))
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range []int{0, 2} {
		if _, known := profiles[i].Block("CauseUnhappiness"); known {
			t.Fatal("ambiguous/unknown block borrowed native coefficients")
		}
		block, known := profiles[i].Block("ConvertCities")
		if !known || block == nil {
			t.Fatal("irrelevant unavailable block disabled independent admitted action")
		}
	}
	block, known := profiles[1].Block("CauseUnhappiness")
	if !known || block == nil || block.Floats["Chance"].Value != .9 || block.Ints["Timer"].Value != 5 {
		t.Fatal("native values borrowed preceding record", block)
	}
}

func TestNativeUnitActionsSelectedOriginalInstallationLiteralClericValues(t *testing.T) {
	root := os.Getenv("CTP_ORIGINAL_AI_INSTALLATION")
	if root == "" {
		t.Skip("set CTP_ORIGINAL_AI_INSTALLATION for actual raw-unit action coefficients")
	}
	directory := filepath.Join(root, "ctp2_data/default/gamedata")
	runtime, err := LoadRetailRuntimeWithNativeUnitActions(directory)
	if err != nil {
		t.Fatal(err)
	}
	var cleric *RuntimeNativeUnitActions
	for _, unit := range runtime.Units {
		if unit.NativeActions == nil {
			t.Fatal("selected source unit profile missing", unit.ID)
		}
		if unit.ID == "UNIT_CLERIC" {
			cleric = unit.NativeActions
		}
	}
	if cleric == nil {
		t.Fatal("selected actual cleric record missing")
	}
	block, known := cleric.Block("CauseUnhappiness")
	if !known || block == nil || block.Floats["Chance"].Value != 1 || block.Ints["Amount"].Value != 5 || block.Ints["Timer"].Value != 1 || block.Floats["Chance"].Defaulted {
		t.Fatal("actual cleric source literal1/5/1 changed", block)
	}
	raw, hash, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	compiled, err := CompileRuntime(raw, hash)
	if err != nil {
		t.Fatal(err)
	}
	unit, known := compiled.Unit("UNIT_CLERIC")
	if !known || unit.NativeActions == nil || unit.NativeActions.SourceIndex != cleric.SourceIndex {
		t.Fatal("actual source native action pin lost on canonical compilation")
	}
}
