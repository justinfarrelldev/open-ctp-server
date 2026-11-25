package engine

import (
	"context"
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
	s.Wonders = []Wonder{{ID: "ordinary", OwnerID: "foreign", Effects: []Effect{{Kind: EffectHappiness}}}}
	if !nativeSourceFundedUnitVisionClosed(s, "own", "home", r) {
		t.Fatal("non-vision wonder blocked production")
	}
	s.Wonders[0].Effects[0].Kind = EffectGlobalRadar
	if nativeSourceFundedUnitVisionClosed(s, "own", "home", r) {
		t.Fatal("global radar visibility ignored")
	}
	s.Wonders = nil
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

func TestFundedBirthRunsLocalDiscoveryAndHonorsStealth(t *testing.T) {
	grid, _ := topology.New(topology.Flat, 10, 5)
	me, them := 1, 2
	mine, theirs := uint32(0), uint32(0)
	state := State{Topology: &grid, Tiles: []Tile{{ID: "origin", X: 1, Y: 2}, {ID: "near", X: 2, Y: 2}}, Players: []Player{{ID: "a", NationID: "na", NativeIndex: &me}, {ID: "b", NationID: "nb", NativeIndex: &them}}, Nations: []Nation{{ID: "na", NativeParticipant: &NativeParticipantCursor{ContactedPlayers: &mine}}, {ID: "nb", NativeParticipant: &NativeParticipantCursor{ContactedPlayers: &theirs}}}, Units: []Unit{{ID: "peer", OwnerID: "b", TypeID: "stealth", TileID: "near", NativeVision: &NativeUnitVision{Version: nativeUnitVisionVersion, Direct: 4}}}}
	r := &rules.RuntimeRules{NativeUnitVision: &rules.RuntimeNativeUnitVision{Version: rules.NativeUnitVisionRulesVersion, SourceSHA256: strings.Repeat("a", 64), MaxRadius: 2, Units: []rules.NativeUnitVisionRule{{ID: "scout", Radius: 2, VisionClass: 1, CanSee: 1}, {ID: "stealth", SourceIndex: 1, Radius: 2, VisionClass: 4, CanSee: 1}}}}
	for _, row := range r.NativeUnitVision.Units {
		r.Units = append(r.Units, rules.RuntimeUnitDefinition{ID: row.ID, NativeBegin: &rules.RuntimeNativeUnitBegin{SourceIndex: row.SourceIndex, SourceSHA256: r.NativeUnitVision.SourceSHA256}})
	}
	born := Unit{ID: "born", OwnerID: "a", TypeID: "scout", TileID: "origin"}
	session := nativeSourceResolutionSession{state: &state, runtime: r, ctx: context.Background()}
	if err := session.applyMapBirthDiscovery(&born, true); err != nil {
		t.Fatal(err)
	}
	if born.NativeVision.Direct != 6 || state.Units[0].NativeVision.Direct != 4 || mine != 0 || theirs != 2 {
		t.Fatalf("incorrect directional discovery: %+v %v %v", born.NativeVision, mine, theirs)
	}
}

func TestElectronicSightExpiresWithoutAffectingOtherViewers(t *testing.T) {
	v := NativeUnitVision{Direct: 2, Temporary: 2, Ever: 6}
	v.begin(2, true)
	if v.Direct != 2 || v.Temporary != 6 {
		t.Fatal(v)
	}
	v.begin(2, false)
	if v.Direct != 2 || v.Temporary != 2 || v.Ever != 6 {
		t.Fatal(v)
	}
}

func TestInstallationSightRequiresDetectionAndCompletion(t *testing.T) {
	s := State{Tiles: []Tile{{ID: "sensor"}, {ID: "birth", X: 1}}, Overlays: []TileOverlay{{OwnerID: "b", TileID: "sensor", Kind: "improvement", VisionRange: 2}}}
	if !installationDetectsUnit(s, "b", s.Tiles[1], 1) || installationDetectsUnit(s, "b", s.Tiles[1], 4) || installationDetectsUnit(s, "a", s.Tiles[1], 1) {
		t.Fatal("wrong class or owner")
	}
	s.Overlays[0].CanSee = []string{"Stealth"}
	if !installationDetectsUnit(s, "b", s.Tiles[1], 4) {
		t.Fatal("no stealth detection")
	}
	s.Overlays[0].Remaining = 1
	if installationDetectsUnit(s, "b", s.Tiles[1], 4) {
		t.Fatal("unfinished installation disclosed unit")
	}
}
