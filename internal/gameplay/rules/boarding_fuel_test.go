package rules

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestRetailBoardingPinsSourceFuelCostWithoutEnablingNuclearBody(t *testing.T) {
	p := filepath.Join(t.TempDir(), "Const.txt")
	if err := os.WriteFile(p, []byte("NON_SPACE_FUEL_COST 100\n"), 0600); err != nil {
		t.Fatal(err)
	}
	constants, err := loadRetailConstants(p)
	if err != nil {
		t.Fatal(err)
	}
	runtime := ProjectRetailRuntime(RetailRules{Constants: constants})
	raw, err := json.Marshal(runtime.Constants)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(raw, &fields)
	if string(fields["non_space_fuel_cost"]) != "100" {
		t.Fatal("boarding cannot obtain exact source fuel debit independently of nuclear profile", string(raw))
	}
	if runtime.NativeNuclearAttack != nil {
		t.Fatal("reading a cost enabled unrelated nuclear body")
	}
}
