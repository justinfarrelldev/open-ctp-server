package ai

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func sourceArsenalNumericInput() ControllerInput {
	return ControllerInput{Projection: visibility.Projection{ViewerPlayerID: "own", Rules: &visibility.RulesProjection{Units: []rules.RuntimeUnitDefinition{
		{ID: "NUKE", OriginalClass: &rules.RuntimeUnitClass{Version: rules.OriginalUnitClassVersion, Nuclear: true}},
		{ID: "CARRIER", OriginalClass: &rules.RuntimeUnitClass{Version: rules.OriginalUnitClassVersion}},
	}}, Units: []visibility.UnitProjection{
		{ID: "missile", TypeID: "NUKE", OwnerID: "own", ArmyID: "a"},
		{ID: "carrier", TypeID: "CARRIER", OwnerID: "own", ArmyID: "b"},
		{ID: "cargo", TypeID: "NUKE", OwnerID: "own", TransportID: "carrier"},
		// Unrelated remembered intelligence must not be consulted for own totals.
		{ID: "foreign", OwnerID: "foreign", TypeID: "UNAVAILABLE"},
	}, NativePhysicalOrder: &engine.OwnNativePhysicalOrderObservation{
		Version: rules.NativePhysicalOrderVersion, PlayerID: "own", UnitIDs: []string{"missile", "carrier", "cargo"},
		Armies: []engine.AIPhysicalArmyFact{{ArmyID: "a", MemberOrderVersion: rules.OriginalArmyMemberOrderVersion, UnitIDs: []string{"missile"}}, {ArmyID: "b", MemberOrderVersion: rules.OriginalArmyMemberOrderVersion, UnitIDs: []string{"carrier"}}},
		Cargo:  []engine.NativeCargoUnitRoster{{TransportUnitID: "carrier", UnitIDs: []string{"cargo"}}},
	}}}
}
func TestSourceOwnerNuclearCountIncludesActualArmyAndDirectCargoOnly(t *testing.T) {
	input := sourceArsenalNumericInput()
	before := sourceArsenalNumericInput()
	got, err := sourceOwnerNuclearCount(context.Background(), input)
	if err != nil || got == nil || *got != 2 {
		t.Fatal("source army+direct cargo count", got, err)
	}
	if !reflect.DeepEqual(input, before) {
		t.Fatal("arsenal reader mutated owned data")
	}
	input.Projection.Units[3].TypeID = "NUKE"
	again, err := sourceOwnerNuclearCount(context.Background(), input)
	if err != nil || again == nil || *again != 2 {
		t.Fatal("foreign arsenal affected own count", again, err)
	}
}
func TestSourceOwnerNuclearCountPreservesUnknownAndRefusesContradictoryRosters(t *testing.T) {
	for _, mutate := range []func(*ControllerInput){
		func(in *ControllerInput) { in.Projection.NativePhysicalOrder = nil },
		func(in *ControllerInput) { in.Projection.NativePhysicalOrder.UnitIDs = nil },
		func(in *ControllerInput) { in.Projection.NativePhysicalOrder.Cargo = nil },
		func(in *ControllerInput) { in.Projection.Rules.Units[0].OriginalClass = nil },
	} {
		in := sourceArsenalNumericInput()
		mutate(&in)
		got, err := sourceOwnerNuclearCount(context.Background(), in)
		if err != nil || got != nil {
			t.Fatal("missing owner source became known arsenal", got, err)
		}
	}
	for _, mutate := range []func(*ControllerInput){
		func(in *ControllerInput) { in.Projection.NativePhysicalOrder.Cargo[0].UnitIDs = []string{"foreign"} },
		func(in *ControllerInput) { in.Projection.NativePhysicalOrder.Armies[1].UnitIDs = []string{"missile"} },
		func(in *ControllerInput) {
			in.Projection.NativePhysicalOrder.UnitIDs = append(in.Projection.NativePhysicalOrder.UnitIDs, "missile")
		},
	} {
		in := sourceArsenalNumericInput()
		mutate(&in)
		if got, err := sourceOwnerNuclearCount(context.Background(), in); err == nil || got != nil {
			t.Fatal("contradictory owned roster admitted", got, err)
		}
	}
}
func TestSourceOwnerNuclearCountDoesNotWrapOriginalSigned16Total(t *testing.T) {
	in := sourceArsenalNumericInput()
	p := in.Projection.NativePhysicalOrder
	p.UnitIDs = []string{}
	p.Armies = []engine.AIPhysicalArmyFact{}
	p.Cargo = []engine.NativeCargoUnitRoster{}
	in.Projection.Units = []visibility.UnitProjection{}
	for i := 0; i < 32768; i++ {
		id := fmt.Sprintf("nuke-%d", i)
		army := fmt.Sprintf("army-%d", i)
		p.UnitIDs = append(p.UnitIDs, id)
		p.Armies = append(p.Armies, engine.AIPhysicalArmyFact{ArmyID: army, MemberOrderVersion: rules.OriginalArmyMemberOrderVersion, UnitIDs: []string{id}})
		in.Projection.Units = append(in.Projection.Units, visibility.UnitProjection{ID: id, OwnerID: "own", TypeID: "NUKE", ArmyID: army})
	}
	count, err := sourceOwnerNuclearCount(context.Background(), in)
	if err != nil || count == nil || *count != 32768 {
		t.Fatal("original signed16 nuclear count wrap copied", count, err)
	}
}

func TestSourceOwnerNuclearCountActualEmptyAndCancellation(t *testing.T) {
	in := sourceArsenalNumericInput()
	in.Projection.NativePhysicalOrder.UnitIDs = []string{}
	in.Projection.NativePhysicalOrder.Armies = []engine.AIPhysicalArmyFact{}
	in.Projection.NativePhysicalOrder.Cargo = []engine.NativeCargoUnitRoster{}
	in.Projection.Units = in.Projection.Units[3:]
	got, err := sourceOwnerNuclearCount(context.Background(), in)
	if err != nil || got == nil || *got != 0 {
		t.Fatal("known source empty roster lost", got, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := sourceOwnerNuclearCount(ctx, in); err != context.Canceled {
		t.Fatal("cancelled source reader succeeded", err)
	}
}
