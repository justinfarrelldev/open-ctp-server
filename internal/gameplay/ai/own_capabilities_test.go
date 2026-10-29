package ai

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func ownCapabilityFixture() visibility.Projection {
	p := ownArmyFixture()
	p.Rules.Units[0].Mobility = &rules.RuntimeUnitMobility{Version: rules.OriginalUnitMobilityVersion, Movement: rules.NativeMoveLand | rules.NativeMoveAir, Sizes: rules.NativeSizeSmall}
	p.Rules.Units[1].Mobility = &rules.RuntimeUnitMobility{Version: rules.OriginalUnitMobilityVersion, Movement: rules.NativeMoveLand, Sizes: rules.NativeSizeMedium}
	p.Units[0].Domain = "sea"
	p.Units[1].Domain = "air"
	return p
}

// ArmyData::GetMovementType is the top-level type INTERSECTION. HasCargo adds
// the separate cargo type intersection by OR. A union of member domains is not
// the source movement predicate, and loaded nuclear cargo is not CanNukeCity.
func TestOwnedCapabilitiesUsesPinnedNativeIntersectionsAndExplicitGoalCounters(t *testing.T) {
	p := ownCapabilityFixture()
	frame, err := ObserveOwnedResources(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	if len(frame.Capabilities) != 1 {
		t.Fatal("own source capability roster missing")
	}
	caps := frame.Capabilities[0]
	if caps.AgentID != "army:stack" || !caps.MovementKnown || caps.Movement != rules.NativeMoveLand || !caps.LandOrMountain.Known || !caps.LandOrMountain.Value || !caps.Air.Known || caps.Air.Value || caps.HasCargo || caps.Transports != 0 {
		t.Fatalf("native own movement/cargo facts=%+v", caps)
	}
	facts := caps.BidFacts(7, 2)
	if facts.NeededTransport != 7 || facts.CommittedTransport != 2 || facts.Transports == nil || *facts.Transports != 0 || facts.MovementLandOrMountain == nil || !*facts.MovementLandOrMountain || facts.MovementAir == nil || *facts.MovementAir || facts.FuelLimited != nil || facts.UnitOrderTest != nil || facts.CanEnterTarget != nil {
		t.Fatal("source own facts defaulted goal/fuel/target/legality facts")
	}
	*facts.Transports = 999
	if caps.Transports != 0 {
		t.Fatal("bid facts aliased admitted own capabilities")
	}
}
func TestOwnedCapabilitiesCombinesCargoIntersectionAndCountsFreeSlotsOnce(t *testing.T) {
	p := ownCapabilityFixture()
	p.Rules.Units[0].Mobility.Movement = rules.NativeMoveSea | rules.NativeMoveShallowWater
	p.Rules.Units[0].Mobility.Carry = rules.NativeCarryMedLand
	p.Rules.Units[0].TransportCapacity = 3
	p.Units[0].CargoCapacity = 99
	p.Units[1].ArmyID = ""
	p.Units[1].TransportID = "a"
	p.Units[1].TileID = ""
	profile := *p.Rules.Units[1].OriginalClass
	profile.Nuclear = true
	p.Rules.Units[1].OriginalClass = &profile
	p.Rules.Units[1].Mobility.Movement = rules.NativeMoveLand | rules.NativeMoveMountain
	frame, err := ObserveOwnedResources(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	caps := frame.Capabilities[0]
	if !caps.MovementKnown || caps.Movement != rules.NativeMoveSea|rules.NativeMoveShallowWater|rules.NativeMoveLand|rules.NativeMoveMountain || caps.Transports != 1 || caps.MaximumCargoSlots != 3 || caps.EmptyCargoSlots != 2 || !caps.HasCargo || caps.CanNukeCity {
		t.Fatalf("pinned carrier/cargo movement/slots/nuclear=%+v", caps)
	}
	p.Rules.Units[0].OriginalClass = &profile
	frame, err = ObserveOwnedResources(context.Background(), p)
	if err != nil || !frame.Capabilities[0].CanNukeCity {
		t.Fatal("top-level source nuclear capability lost")
	}
}
func TestOwnedCapabilitiesKeepsMissingLegacyMovementUnknownAndIndependentKnownBits(t *testing.T) {
	p := ownCapabilityFixture()
	p.Rules.Units[0].Mobility.Movement = rules.NativeMoveLand
	p.Rules.Units[1].Mobility = nil
	frame, err := ObserveOwnedResources(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	caps := frame.Capabilities[0]
	if caps.MovementKnown || caps.LandOrMountain.Known || !caps.Air.Known || caps.Air.Value {
		t.Fatal("unknown native movement guessed domain or hid independently impossible Air")
	}
	facts := caps.BidFacts(0, 0)
	if facts.MovementLandOrMountain != nil || facts.MovementAir == nil || *facts.MovementAir {
		t.Fatal("unknown/known native movement flags lost in current bid facts")
	}
	p.Rules.Units[0].Mobility.Movement = 0
	frame, err = ObserveOwnedResources(context.Background(), p)
	if err != nil || !frame.Capabilities[0].MovementKnown || frame.Capabilities[0].Movement != 0 {
		t.Fatal("known zero intersection demanded irrelevant legacy movement metadata")
	}
}
