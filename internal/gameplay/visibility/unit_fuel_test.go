package visibility

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

// ArmyData::GetMinFuel/CalcRemainingFuel require actual OWN remaining fuel;
// public base maximum is not current health/fuel intelligence about a foreign
// unit. Fuel zero must be explicit, whereas old/nonfuel unit DTOs omit it.
func TestUnitFuelProjectsKnownOwnerZeroAndNeverForeignPrivateFuel(t *testing.T) {
	state := fixtureState()
	state.Units[0].MaxFuel = 600
	state.Units[0].Fuel = 0
	state.Units[1].TileID = "1,0"
	state.Units[1].MaxFuel = 900
	state.Units[1].Fuel = 777
	state.Units = append(state.Units, engine.Unit{ID: "own-no-fuel", OwnerID: "a", TileID: "0,0"})
	projection, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	own, foreign, nonfuel := false, false, false
	for _, unit := range projection.Units {
		switch unit.ID {
		case "scout":
			own = true
			if unit.Fuel == nil || unit.Fuel.Remaining != 0 || unit.Fuel.Maximum != 600 {
				t.Fatal("owner's zero remaining fuel became missing/unlimited")
			}
			raw, err := json.Marshal(unit.Fuel)
			if err != nil || string(raw) != `{"remaining":0,"maximum":600}` {
				t.Fatal("known zero fuel wire representation changed")
			}
		case "HIDDEN_UNIT_TOKEN":
			foreign = true
			if unit.Fuel != nil {
				t.Fatal("visible foreign unit leaked private actual fuel")
			}
		case "own-no-fuel":
			nonfuel = true
			if unit.Fuel != nil {
				t.Fatal("legacy/nonfuel unit acquired artificial fuel state")
			}
		}
	}
	if !own || !foreign || !nonfuel {
		t.Fatal("fuel fixture did not observe all required owner/visible foreign/nonfuel cases")
	}
	state.Units[1].Fuel = 1
	state.Units[1].MaxFuel = 1500
	other, err := Project(state, "a")
	if err != nil || !reflect.DeepEqual(other, projection) {
		t.Fatal("foreign private remaining/maximum fuel changed observer projection")
	}
	raw, err := json.Marshal(projection)
	if err != nil || strings.Contains(string(raw), "777") {
		t.Fatal("foreign fuel reached ordinary viewer serialization")
	}
}
func TestUnitFuelProjectionOwnsItsValuesAndLegacyOmission(t *testing.T) {
	state := fixtureState()
	before, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	for _, unit := range before.Units {
		raw, _ := json.Marshal(unit)
		if strings.Contains(string(raw), `"fuel"`) {
			t.Fatal("legacy nonfuel unit payload changed")
		}
	}
	state.Units[0].MaxFuel = 600
	state.Units[0].Fuel = 300
	first, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	for index := range first.Units {
		if first.Units[index].ID == "scout" {
			first.Units[index].Fuel.Remaining = 1
			first.Units[index].Fuel.Maximum = 2
		}
	}
	second, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	for _, unit := range second.Units {
		if unit.ID == "scout" && (unit.Fuel == nil || unit.Fuel.Remaining != 300 || unit.Fuel.Maximum != 600) {
			t.Fatal("caller mutation changed canonical/rebuilt own fuel")
		}
	}
}
