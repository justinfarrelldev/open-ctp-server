package engine

import (
	"context"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeCoastalTenderCommitsSelectedPassengerAndCarrier(t *testing.T) {
	id := retail.ScheduleIdentity{GameID: 1, PlayerID: "owner", Turn: 2, RulesVersion: "test", RulesHash: strings.Repeat("a", 64), AIHash: strings.Repeat("b", 64), Pass: 5}
	input := retail.AllocationInput{Budgets: []rules.OriginalAIGoalElement{{GoalID: "GOAL_SETTLE_LAND", MaxEval: 2}}, Goals: []retail.AllocationGoal{{ID: "site", TypeID: "GOAL_SETTLE_LAND", Priority: 100, Sequence: 1, RequiredClass: retail.ClassSpecial, Needed: retail.Strength{Agents: 1}}}, Squads: []retail.AllocationSquad{{ID: "settler", Agents: []retail.AllocationAgent{{ID: "settler", Class: retail.ClassSpecial, Executable: true}}}, {ID: "ship", Agents: []retail.AllocationAgent{{ID: "ship", Class: retail.ClassTransport, Executable: true}}}}, Bids: []retail.AllocationBid{{GoalID: "site", AgentID: "settler", Value: 100}}, FreshStrengths: []retail.AllocationStrength{{AgentID: "settler", Strength: retail.Strength{Agents: 1}}, {AgentID: "ship", Strength: retail.Strength{Agents: 1, Transport: 2}}}}
	sched, err := nativeSourceCoastalTender(context.Background(), id, input, "site", "settler", "ship")
	if err != nil || sched == nil || len(sched.Checkpoint().Pending.AgentIDs) != 2 {
		t.Fatalf("no tender: %v", err)
	}
	raw, digest, err := retail.EncodeSchedule(sched)
	if err != nil {
		t.Fatal(err)
	}
	m := NativeSourceCoastalMission{Checkpoint: raw, Digest: digest, Passenger: "p", Ship: "v", Destination: "shore"}
	if _, err := replayNativeSourceCoastalTender(context.Background(), &m, id); err != nil {
		t.Fatal(err)
	}
	m.Digest = strings.Repeat("0", 64)
	if _, err := replayNativeSourceCoastalTender(context.Background(), &m, id); err == nil {
		t.Fatal("substituted tender accepted")
	}
	input.Squads[1].Agents[0].Executable = false
	sched, err = nativeSourceCoastalTender(context.Background(), id, input, "site", "settler", "ship")
	if err != nil || sched != nil {
		t.Fatalf("unavailable ship recruited: %v", err)
	}
}

func TestNativeCoastalLegSailsThenUnloadsTowardInlandObjective(t *testing.T) {
	s := boardingFixture()
	p, ship := s.Units[0], s.Units[2]
	p.ArmyID, p.TransportID, p.TileID = "", ship.ID, ""
	ship.ArmyID, ship.Movement, ship.MaxMovement = "deck", 100, 100
	ship.TileID = "sea"
	s.Units = []Unit{p, ship}
	s.Armies = []Army{{ID: "deck", OwnerID: ship.OwnerID, UnitIDs: []string{ship.ID}, NativeOrders: &NativeArmyOrders{Version: nativeArmyOrdersVersion, Empty: true}}}
	s.Topology = nil
	s.Tiles = []Tile{{ID: "sea", Terrain: "sea"}, {ID: "bay", X: 1, Terrain: "sea"}, {ID: "shore", X: 2, Terrain: TerrainPlains}, {ID: "site", X: 3, Terrain: TerrainPlains}}
	s.Overlays = []TileOverlay{{ID: "watch", OwnerID: p.OwnerID, TileID: "sea", Kind: "improvement", Remaining: 0, VisionRange: 6}}
	r := &rules.RuntimeRules{Movement: rules.RuntimeMovement{Configured: true, OpenAccess: true, Terrains: []rules.RuntimeTerrain{{ID: TerrainPlains, Domains: []string{DomainLand}, Cost: 1}, {ID: "sea", Domains: []string{DomainSea}, Cost: 1}}}}
	// Terrain sight doesn't disclose a foreign city whose native detection bit is absent.
	s.Cities = []City{{ID: "hidden", OwnerID: "foreign", TileID: "shore", NativeEconomy: &NativeCityEconomyState{Vision: &NativeUnitVision{Version: nativeUnitVisionVersion}}}}
	ctx := context.Background()
	action, err := nativeSourceCoastalLeg(ctx, s, ship, p, s.Tiles[3], r)
	if err != nil || action == nil || action.Kind != CommandMoveUnit || action.TileID != "bay" {
		t.Fatalf("sailing: %+v %v", action, err)
	}
	ship.TileID = "bay"
	s.Units[1] = ship
	action, err = nativeSourceCoastalLeg(ctx, s, ship, p, s.Tiles[3], r)
	if err != nil || action == nil || action.Kind != CommandDisembark || action.TileID != "shore" {
		t.Fatalf("landing: %+v %v", action, err)
	}
}
