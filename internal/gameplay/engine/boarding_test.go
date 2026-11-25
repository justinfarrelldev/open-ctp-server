package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func boardingFixture() State {
	s := task10State()
	s.Cities = nil
	s.Units = []Unit{{ID: "p1", OwnerID: "player-a", ArmyID: "troops", TileID: "a", Domain: DomainLand, Movement: 200, MaxMovement: 200, Health: 10, MaxHealth: 10}, {ID: "p2", OwnerID: "player-a", ArmyID: "troops", TileID: "a", Domain: DomainLand, Movement: 200, MaxMovement: 200, Health: 10, MaxHealth: 10}, {ID: "ship", OwnerID: "player-a", TileID: "b", Domain: DomainSea, CargoCapacity: 2, CargoDomains: []string{DomainLand}, Health: 10, MaxHealth: 10}}
	s.Armies = []Army{{ID: "troops", OwnerID: "player-a", UnitIDs: []string{"p1", "p2"}}}
	return s
}

func TestBoardingRejectsAmbiguousLegacyAndVersionedFields(t *testing.T) {
	for _, raw := range []string{
		`{"boarding_version":"ctp2-army-boarding-v1","unit_id":"p1","transport_id":"legacy","passenger_unit_ids":["p1"],"transport_ids":["ship"]}`,
		`{"unit_id":"p1","transport_id":"legacy","passenger_unit_ids":["p1"],"transport_ids":["ship"]}`,
	} {
		if !hasExactBoardingFields(json.RawMessage(raw)) {
			t.Fatal("versioned fields silently fell through to legacy embark")
		}
		if _, err := decodeBoardingRequest(json.RawMessage(raw)); err == nil {
			t.Fatal("accepted mixed boarding contract")
		}
	}
}

func boardingRequest() BoardingRequest {
	return BoardingRequest{Version: ArmyBoardingVersion, ArmyID: "troops", PassengerIDs: []string{"p1", "p2"}, TransportIDs: []string{"ship"}}
}

func TestBoardingInspectionFrameOwnsIntentsAndNeverAdmitsStaleExecution(t *testing.T) {
	s := boardingFixture()
	inspector, err := NewInspector(s)
	if err != nil {
		t.Fatal(err)
	}
	first := inspector.BoardingRequests("player-a", "p1")
	if len(first) != 1 || inspector.boarding == nil {
		t.Fatal("owner snapshot did not prepare exact boarding", first)
	}
	frame := inspector.boarding
	first[0].PassengerIDs[0] = "poison"
	first[0].TransportIDs[0] = "poison"
	second := inspector.BoardingRequests("player-a", "p1")
	if len(second) != 1 || second[0].PassengerIDs[0] != "p1" || second[0].TransportIDs[0] != "ship" || frame != inspector.boarding {
		t.Fatal("snapshot frame/intents aliased caller or rebuilt")
	}
	changed, err := canonicalClone(s)
	if err != nil {
		t.Fatal(err)
	}
	carrier, _ := unitByID(changed, "ship")
	carrier.CargoCapacity = 1
	if _, err := prepareBoarding(context.Background(), changed, "player-a", second[0], nil); err == nil {
		t.Fatal("cached quote replaced current capacity admission")
	}
	if requests := inspector.BoardingRequests("player-b", "p1"); len(requests) != 0 {
		t.Fatal("foreign actor borrowed owner snapshot facts")
	}
}

func BenchmarkBoardingWarmNoCarriersSnapshot(b *testing.B) {
	for _, size := range []int{100, 1000, 10000} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			s := boardingFixture()
			s.Armies = nil
			s.Units = nil
			for n := 0; n < size; n++ {
				id := fmt.Sprint(n)
				s.Tiles = append(s.Tiles, Tile{ID: "tile-" + id, X: n + 100, Y: 100, Terrain: TerrainPlains})
				s.Units = append(s.Units, Unit{ID: id, OwnerID: "player-a", TileID: "tile-" + id, Movement: 200, MaxMovement: 200})
			}
			inspector := &Inspector{state: s}
			_ = inspector.BoardingRequests("player-a", "0")
			b.ResetTimer()
			b.ReportAllocs()
			for n := 0; n < b.N; n++ {
				if len(inspector.BoardingRequests("player-a", "0")) != 0 {
					b.Fatal("fabricated carrier")
				}
			}
		})
	}
}

func TestBoardingFuelUsesKnownSourceCostAndPostLoadRefuel(t *testing.T) {
	s := boardingFixture()
	s.Units[0].Effects = []Effect{{Kind: EffectNoFuelThenCrash}}
	s.Units[0].Fuel = 50
	s.Units[0].MaxFuel = 300
	cost := 100
	r := &rules.RuntimeRules{Constants: rules.RuntimeConstants{NonSpaceFuelCost: &cost}}
	if err := applyBoarding(context.Background(), &s, "player-a", boardingRequest(), r); err != nil {
		t.Fatal(err)
	}
	passenger, _ := unitByID(s, "p1")
	if passenger.Fuel != 300 || passenger.Movement != 100 {
		t.Fatal("source SetIsInTransport/DeductMoveCost/CheckForRefuel chronology changed", passenger)
	}
}
func TestBoardingQuoteDoesNotProbeUndetectedForeignOccupants(t *testing.T) {
	s := boardingFixture()
	s.Units = append(s.Units, Unit{ID: "undetected", OwnerID: "player-b", TileID: "b", Domain: DomainSea, Effects: []Effect{{Kind: EffectStealth}}})
	if _, err := prepareBoarding(context.Background(), s, "player-a", boardingRequest(), nil); err != nil {
		t.Fatal("owned carrier boarding depended on undisclosed foreign roster", err)
	}
}

func TestBoardingAllocationExcludesOriginalForwardReversePartialLoadBug(t *testing.T) {
	for _, matrix := range [][][]bool{{{true, false}, {true, true}}, {{true, true}, {true, false}}} {
		allocation, ok := allocateBoardingSlots(matrix, []int{1, 1})
		if !ok || allocation[0] == allocation[1] || !matrix[0][allocation[0]] || !matrix[1][allocation[1]] {
			t.Fatal("feasible mixed cargo allocation was partial or greedily rejected", allocation, ok)
		}
	}
	if _, ok := allocateBoardingSlots([][]bool{{true}, {true}}, []int{1}); ok {
		t.Fatal("insufficient capacity admitted")
	}
}
func TestBoardingActualMixedCargoNeverRepeatsOriginalReverseGreedyAllocation(t *testing.T) {
	s := boardingFixture()
	s.Units[0].Domain = DomainAir
	s.Units[2].CargoCapacity = 1
	s.Units[2].CargoDomains = []string{DomainAir, DomainLand}
	other := s.Units[2]
	other.ID = "land-only"
	other.CargoDomains = []string{DomainLand}
	s.Units = append(s.Units, other)
	p := boardingRequest()
	p.TransportIDs = append(p.TransportIDs, "land-only")
	if err := applyBoarding(context.Background(), &s, "player-a", p, nil); err != nil {
		t.Fatal(err)
	}
	air, _ := unitByID(s, "p1")
	land, _ := unitByID(s, "p2")
	if air.TransportID != "ship" || land.TransportID != "land-only" || len(s.Armies) != 0 {
		t.Fatal("original partial loading defect retained", air, land)
	}
}

func TestBoardingRejectedIntentNeverPartiallyChangesMembershipOrBudgets(t *testing.T) {
	for _, kind := range []string{"capacity", "stale-members", "foreign", "far", "spent", "duplicate-carrier", "city-destination", "cancelled"} {
		t.Run(kind, func(t *testing.T) {
			s := boardingFixture()
			p := boardingRequest()
			ctx := context.Background()
			switch kind {
			case "capacity":
				s.Units[2].CargoCapacity = 1
			case "stale-members":
				p.PassengerIDs = []string{"p1"}
			case "foreign":
				s.Units[2].OwnerID = "player-b"
			case "far":
				s.Tiles[1].X = 99
			case "spent":
				s.Units[1].Movement = 0
			case "duplicate-carrier":
				p.TransportIDs = []string{"ship", "ship"}
			case "city-destination":
				s.Cities = []City{{ID: "harbor", OwnerID: "player-a", TileID: "b", Population: 1}}
			case "cancelled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			before, _ := json.Marshal(s)
			if err := applyBoarding(ctx, &s, "player-a", p, nil); err == nil {
				t.Fatal("invalid/stale group boarded", kind)
			}
			after, _ := json.Marshal(s)
			if !bytes.Equal(before, after) {
				t.Fatal("failed boarding changed authority", kind)
			}
		})
	}
}
func TestBoardingActualApplyReceiptPayloadAndCanonicalRestart(t *testing.T) {
	s := boardingFixture()
	command := fixtureCommand()
	command.Type = CommandEmbark
	raw, err := json.Marshal(boardingRequest())
	if err != nil {
		t.Fatal(err)
	}
	command.Payload = raw
	next, events, result, err := Apply(s, command, s.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Type != "unit.embarked" || result.Revision != s.Revision+1 {
		t.Fatal("accepted event/receipt missing", events, result)
	}
	normalized, subjects, err := NormalizePhysicalCommandRequest(CommandEmbark, raw)
	if err != nil || !reflect.DeepEqual(subjects.UnitIDs, []string{"p1", "p2", "ship"}) || !reflect.DeepEqual(subjects.ArmyIDs, []string{"troops"}) || len(normalized) == 0 {
		t.Fatal("versioned selection/carriers disappeared from native body/queue binding", subjects, err)
	}
	restoredRaw, err := CanonicalStateJSON(next)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeCanonicalStateJSON(restoredRaw)
	if err != nil {
		t.Fatal(err)
	}
	if len(restored.Armies) != 0 || restored.Units[0].TransportID != "ship" || restored.Units[1].TransportID != "ship" {
		t.Fatal("whole group receipt/restart lost cargo", restored)
	}
	replay, other, _, err := Apply(s, command, s.Rules, fixtureSources())
	if err != nil || !reflect.DeepEqual(events, other) || canonicalStateHashForTest(t, next) != canonicalStateHashForTest(t, replay) {
		t.Fatal("replay differed", err)
	}
}

func TestBoardingActualNativeGroupAndCargoCallbacksPreserveSourceRosters(t *testing.T) {
	s := nativeArmyRosterFixture(t)
	appendPhysicalUnit(t, &s, "p1", "player-a", "t0", 0)
	appendPhysicalUnit(t, &s, "p2", "player-a", "t0", 0)
	appendPhysicalUnit(t, &s, "ship", "player-a", "t1", 2)
	for n := range s.Units {
		s.Units[n].Movement = 200
		s.Units[n].MaxMovement = 200
		if s.Units[n].ID == "ship" {
			s.Units[n].CargoDomains = []string{DomainLand}
		}
	}
	runtime := mustNativeRuntime(t, s)
	if err := createArmy(&s, "player-a", armyCreatePayload{ArmyID: "troops", UnitIDs: []string{"p1", "p2"}}, runtime); err != nil {
		t.Fatal(err)
	}
	if err := applyBoarding(context.Background(), &s, "player-a", boardingRequest(), runtime); err != nil {
		t.Fatal(err)
	}
	cargo, err := SourceCargoUnitRoster(s, "ship")
	if err != nil || !reflect.DeepEqual(cargo, []string{"p2", "p1"}) {
		t.Fatal("source reverse loading/cargo callbacks lost", cargo, err)
	}
	cell, err := SourceCellUnitRoster(s, "t0")
	if err != nil || len(cell) != 0 {
		t.Fatal("passengers stayed in on-map source roster", cell, err)
	}
	armies, err := SourceActorArmyRoster(s, "player-a")
	ship, _ := unitByID(s, "ship")
	if err != nil || !reflect.DeepEqual(armies, []string{ship.ArmyID}) {
		t.Fatal("departing group/singletons did not stable-delete", armies, err)
	}
	raw, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeCanonicalStateJSON(raw); err != nil {
		t.Fatal("native cargo/source memberships failed restart", err)
	}
}

func TestVersionedAdjacentWholeArmyBoardsInsteadOfIllegalLandMove(t *testing.T) {
	s := boardingFixture()
	r := &rules.RuntimeRules{}
	_, err := applyUnitCommandContext(context.Background(), &s, Command{ActorPlayerID: "player-a", Type: CommandEmbark, Payload: []byte(`{"boarding_version":"ctp2-army-boarding-v1","army_id":"troops","passenger_unit_ids":["p1","p2"],"transport_ids":["ship"]}`)}, r)
	if err != nil {
		t.Fatal("exact whole-army adjacent boarding rejected", err)
	}
	for _, id := range []string{"p1", "p2"} {
		u, _ := unitByID(s, id)
		if u.TransportID != "ship" || u.TileID != "" || u.ArmyID != "" || u.Movement != 100 {
			t.Fatal("partial group/membership/entry debit", id, u)
		}
	}
	if len(s.Armies) != 0 {
		t.Fatal("embarked army not dissolved by source UnitData::SetIsInTransport")
	}
}
