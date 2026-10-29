package visibility

import (
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestViewerOwnNuclearDefenseFactNeverExposesForeignDefense(t *testing.T) {
	state := fixtureState()
	state.Cities = []engine.City{{ID: "own", OwnerID: "a", TileID: "0,0", Population: 2, Buildings: []engine.Building{{ID: "shield", Effects: []engine.Effect{{ID: "own-defense", Kind: engine.EffectProtectFromNukes}}}}}, {ID: "foreign", OwnerID: "b", TileID: "1,0", Population: 2, Buildings: []engine.Building{{ID: "secret-shield", Effects: []engine.Effect{{ID: "foreign-defense", Kind: engine.EffectProtectFromNukes}}}}}}
	projection, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	ownFound, foreignFound := false, false
	for _, city := range projection.Cities {
		if city.ID == "own" {
			ownFound = true
			if city.NuclearSafe == nil || !*city.NuclearSafe {
				t.Fatal("own defense missing")
			}
		}
		if city.ID == "foreign" {
			foreignFound = true
			if city.NuclearSafe != nil {
				t.Fatal("foreign defense projected")
			}
		}
	}
	if !ownFound || !foreignFound {
		t.Fatal("test did not cover visible own/foreign cities")
	}
	state.Cities[1].Buildings = nil
	other, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(projection, other) {
		t.Fatal("hidden foreign building defense changed viewer projection")
	}
	for _, city := range other.Cities {
		if city.ID == "foreign" && city.NuclearSafe != nil {
			t.Fatal("foreign private defense absence was exposed")
		}
	}
}
