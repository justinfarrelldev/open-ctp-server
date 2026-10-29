package ai

import (
	"context"
	"math"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestOwnedCapabilitiesCargoUsesIntersectionNotUnionOfMembers(t *testing.T) {
	p := ownCapabilityFixture()
	p.Rules.Units[0].Mobility.Movement = rules.NativeMoveSea
	p.Rules.Units[0].TransportCapacity = 3
	p.Rules.Units[0].Mobility.Carry = rules.NativeCarryMedLand | rules.NativeCarrySmallLand
	p.Rules.Units[1].Mobility.Movement = rules.NativeMoveLand | rules.NativeMoveAir
	p.Units[1].ArmyID = ""
	p.Units[1].TransportID = "a"
	p.Units[1].TileID = ""
	third := p.Rules.Units[1]
	third.ID = "C"
	third.Mobility = &rules.RuntimeUnitMobility{Version: rules.OriginalUnitMobilityVersion, Movement: rules.NativeMoveLand | rules.NativeMoveMountain, Sizes: rules.NativeSizeSmall}
	p.Rules.Units = append(p.Rules.Units, third)
	p.Units = append(p.Units, visibility.UnitProjection{ID: "c", TypeID: "C", OwnerID: "own", TransportID: "a", Health: 2, Firepower: 1})
	frame, err := ObserveOwnedResources(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	caps := frame.Capabilities[0]
	if !caps.MovementKnown || caps.Movement != rules.NativeMoveSea|rules.NativeMoveLand || caps.Air.Value || !caps.Air.Known || caps.EmptyCargoSlots != 1 || caps.MaximumCargoSlots != 3 {
		t.Fatal("cargo member movement union or double-subtracted free slots replaced native source intersection")
	}
}
func TestOwnedCapabilitiesUnknownCargoDoesNotCertifyClosedOriginalMovementMask(t *testing.T) {
	p := ownCapabilityFixture()
	p.Rules.Units[0].Mobility.Movement = rules.NativeMoveLand | rules.NativeMoveSea | rules.NativeMoveAir | rules.NativeMoveMountain | rules.NativeMoveTrade | rules.NativeMoveShallowWater | rules.NativeMoveSpace
	p.Rules.Units[0].TransportCapacity = 1
	p.Rules.Units[1].Mobility = nil
	p.Units[1].ArmyID = ""
	p.Units[1].TransportID = "a"
	p.Units[1].TileID = ""
	frame, err := ObserveOwnedResources(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	caps := frame.Capabilities[0]
	if caps.MovementKnown {
		t.Fatal("unavailable/extension cargo metadata was certified as a closed original seven-bit mask")
	}
	if !caps.Air.Known || !caps.Air.Value || !caps.LandOrMountain.Known || !caps.LandOrMountain.Value {
		t.Fatal("known base native bits lost behind unknown cargo extension flags")
	}
}

func TestOwnedCapabilitiesRejectsMaximumSlotOverflowAndUnknownNativeVersion(t *testing.T) {
	p := ownCapabilityFixture()
	p.Rules.Units[0].TransportCapacity = math.MaxInt32
	p.Rules.Units[1].TransportCapacity = 1
	third := p.Rules.Units[1]
	third.ID = "C"
	third.TransportCapacity = 0
	p.Rules.Units = append(p.Rules.Units, third)
	p.Units = append(p.Units, visibility.UnitProjection{ID: "c", TypeID: "C", OwnerID: "own", TransportID: "a", Health: 1, Firepower: 1})
	if _, err := ObserveOwnedResources(context.Background(), p); err == nil {
		t.Fatal("total source max slots overflowed despite individually valid free-slot sum")
	}
	p = ownCapabilityFixture()
	p.Rules.Units[0].Mobility.Version = "future"
	if _, err := ObserveOwnedResources(context.Background(), p); err == nil {
		t.Fatal("unadmitted own native movement version used in bid resources")
	}
}
