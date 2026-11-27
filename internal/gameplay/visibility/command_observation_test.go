package visibility

import (
	"bytes"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestCommandObservation(t *testing.T) {
	world := fixtureState()
	world.Cities[0].Queue = []engine.ProductionItem{{ID: "warehouse", Kind: "building", Cost: 20}}
	before, err := Update(world)
	if err != nil {
		t.Fatal(err)
	}
	for _, moved := range []bool{false, true} {
		after := before
		after.Revision++
		if moved {
			after.Units = append([]engine.Unit(nil), after.Units...)
			after.Units[0].TileID = "1,0"
		}
		want, err := UpdateAfterCommand(before, after, engine.CommandNoop)
		if err != nil {
			t.Fatal(err)
		}
		for _, viewer := range []string{"a", "b"} {
			wire, err := AIInput(want, viewer)
			if err != nil {
				t.Fatal(err)
			}
			got, p, err := CommandObservation(before, after, engine.CommandNoop, viewer)
			if err != nil || !reflect.DeepEqual(want, got) || !bytes.Equal(wire, p) {
				t.Fatal("separate fog/projection differ", moved, err)
			}
		}
	}
	after := before
	after.Fog = []engine.FogObservation{{MapOverlays: &engine.NativeMapOverlaySnapshot{}}}
	_, _, err = CommandObservation(before, after, engine.CommandNoop, "")
	if err == nil || err.Error() != "updating gameplay visibility: invalid source map overlay snapshot" {
		t.Fatal(err)
	}
	_, _, err = CommandObservation(before, before, engine.CommandNoop, "")
	if err == nil || err.Error() != "projecting gameplay result: viewer player is required" {
		t.Fatal(err)
	}
}

func TestCommandViewerProjectionChecksReplacementFog(t *testing.T) {
	state := fixtureState()
	inspector, err := engine.InspectCommandObservation(state)
	if err != nil {
		t.Fatal(err)
	}
	timer := []engine.Effect{{NativeTimer: &engine.NativeHappinessTimer{}}}
	overlay := &engine.NativeMapOverlaySnapshot{}
	for _, fog := range [][]engine.FogObservation{{{CityEffects: timer}}, {{MapOverlays: overlay}}, {{CityEffects: timer}, {MapOverlays: overlay}}} {
		state.Fog = fog
		_, want := AIInput(state, "a")
		_, got := commandViewerProjection(inspector, fog, "a")
		if want == nil || got == nil || want.Error() != got.Error() {
			t.Fatalf("fog admission got %v want %v", got, want)
		}
	}
}
