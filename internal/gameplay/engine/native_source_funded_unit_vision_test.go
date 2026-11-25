package engine

import (
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

func TestNativeFundedUnitBirthVisibilityProvesDistantForeignUnitsIrrelevant(t *testing.T) {
	grid, err := topology.New(topology.Flat, 10, 5)
	if err != nil {
		t.Fatal(err)
	}
	s := State{Topology: &grid,
		Tiles: []Tile{{ID: "home", X: 1, Y: 2}, {ID: "far", X: 9, Y: 2}, {ID: "near", X: 2, Y: 2}},
		Units: []Unit{{ID: "foreign-unit", TypeID: "UNIT_WARRIOR", OwnerID: "foreign", TileID: "far"}},
	}
	r := &rules.RuntimeRules{NativeUnitVision: &rules.RuntimeNativeUnitVision{Version: rules.NativeUnitVisionRulesVersion, SourceSHA256: strings.Repeat("a", 64), MaxRadius: 2, Units: []rules.NativeUnitVisionRule{{ID: "UNIT_WARRIOR", Radius: 2}}}}
	if !nativeSourceFundedUnitVisionClosed(s, "own", "home", r) {
		t.Fatal("unaffected distant foreign unit blocked real production")
	}
	s.Units[0].TileID = "near"
	if nativeSourceFundedUnitVisionClosed(s, "own", "home", r) {
		t.Fatal("nearby foreign unit was assumed not to need a DoVision callback")
	}
	s.Units[0].TileID = "far"
	s.Cities = []City{{ID: "foreign-city", OwnerID: "foreign", TileID: "near"}}
	if nativeSourceFundedUnitVisionClosed(s, "own", "home", r) {
		t.Fatal("nearby foreign city was assumed not to need a DoVision callback")
	}
	s.Cities[0].TileID = "far"
	s.Topology = nil
	if nativeSourceFundedUnitVisionClosed(s, "own", "home", r) {
		t.Fatal("missing geometry certified foreign separation")
	}
}
