package ai

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func ownFuelFixture() visibility.Projection {
	p := ownArmyFixture()
	p.Rules.Units[0].MaxFuel = 1000
	p.Rules.Units[1].MaxFuel = 600
	for index := range p.Rules.Units {
		p.Rules.Units[index].Effects = []rules.RuntimeStarterEffect{{Kind: engine.EffectNoFuelThenCrash}}
	}
	p.Units[0].Fuel = &visibility.UnitFuelProjection{Remaining: 800, Maximum: 1000}
	p.Units[1].Fuel = &visibility.UnitFuelProjection{Remaining: 200, Maximum: 600}
	return p
}

// ArmyData::GetMinFuel/CalcRemainingFuel and UnitData::GetUsedFuel: only
// NoFuelThenCrash TOP-LEVEL members, base-record max/2, min remaining/half,
// million-point source initializers. Cargo is not a separate flying agent.
func TestObserveOwnedArmyFuelUsesActualOwnRemainingAndPinnedHalfThreshold(t *testing.T) {
	p := ownFuelFixture()
	snapshot, err := ObserveOwnedArmyFuel(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.PlayerID != "own" || snapshot.Revision != 7 || snapshot.Turn != 12 || len(snapshot.Armies) != 1 {
		t.Fatal("fuel resource actor/roster scope lost")
	}
	army := snapshot.Armies[0]
	if army.AgentID != "army:stack" || !army.Limited.Known || !army.Limited.Value || army.Remaining == nil || *army.Remaining != 200 || army.ToHalf == nil || *army.ToHalf != 0 {
		t.Fatalf("actual source remaining/half=%+v", army)
	}
	p.Units[0].Fuel = &visibility.UnitFuelProjection{Remaining: 700, Maximum: 10000}
	p.Units[1].Fuel.Remaining = 500
	snapshot, err = ObserveOwnedArmyFuel(context.Background(), p)
	if err != nil || *snapshot.Armies[0].Remaining != 500 || *snapshot.Armies[0].ToHalf != 200 {
		t.Fatal("per-instance capacity counter replaced native pinned max-fuel getter")
	}
	*snapshot.Armies[0].Remaining = 1
	if p.Units[1].Fuel.Remaining != 500 {
		t.Fatal("derived own fuel budget aliased viewer data")
	}
}
func TestObserveOwnedResourcesSharesAdmittedRosterAndFuelBoundary(t *testing.T) {
	p := ownFuelFixture()
	frame, err := ObserveOwnedResources(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	if frame.Armies.PlayerID != frame.Fuel.PlayerID || frame.Armies.Revision != frame.Fuel.Revision || frame.Armies.Turn != frame.Fuel.Turn || len(frame.Armies.Agents) != len(frame.Fuel.Armies) || frame.Armies.Agents[0].Agent.ID != frame.Fuel.Armies[0].AgentID {
		t.Fatal("fresh own resource/fuel frames acquired different actors/revisions/army identities")
	}
}

func TestObserveOwnedArmyFuelExcludesCargoAndNeverGuessesMissingOrForeignFuel(t *testing.T) {
	p := ownFuelFixture()
	p.Rules.Units[0].TransportCapacity = 2
	p.Units[0].CargoCapacity = 2
	p.Units[0].Fuel.Remaining = 700
	p.Units[1].ArmyID = ""
	p.Units[1].TransportID = "a"
	p.Units[1].TileID = ""
	p.Units[1].Fuel.Remaining = 0
	snapshot, err := ObserveOwnedArmyFuel(context.Background(), p)
	if err != nil || len(snapshot.Armies) != 1 || *snapshot.Armies[0].Remaining != 700 || *snapshot.Armies[0].ToHalf != 200 {
		t.Fatal("loaded cargo fuel became carrier army flight budget")
	}
	p.Units[0].Fuel = nil
	snapshot, err = ObserveOwnedArmyFuel(context.Background(), p)
	if err != nil || snapshot.Armies[0].Remaining != nil || snapshot.Armies[0].ToHalf != nil || snapshot.Armies[0].Limited.Known {
		t.Fatal("missing legacy own fuel became full/exhausted/unlimited")
	}
	p.Units = append(p.Units, visibility.UnitProjection{ID: "foreign", OwnerID: "foreign", Fuel: &visibility.UnitFuelProjection{Remaining: -100, Maximum: -1}})
	other, err := ObserveOwnedArmyFuel(context.Background(), p)
	if err != nil || len(other.Armies) != 1 || other.Armies[0].Remaining != nil {
		t.Fatal("foreign private fuel affected own source budget")
	}
	p = ownFuelFixture()
	for index := range p.Rules.Units {
		p.Rules.Units[index].Effects = nil
	}
	snapshot, err = ObserveOwnedArmyFuel(context.Background(), p)
	if err != nil || !snapshot.Armies[0].Limited.Known || snapshot.Armies[0].Limited.Value || *snapshot.Armies[0].Remaining != 1_000_000 || *snapshot.Armies[0].ToHalf != 1_000_000 {
		t.Fatal("non-crashing unit fuel field changed native no-fuel-unit sentinels")
	}
}
