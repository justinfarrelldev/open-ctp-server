package engine

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func managementCityState(t *testing.T, mode, controller string) State {
	t.Helper()
	s := runtimeStartedState(t)
	runtime := rules.RuntimeRules{ManagementTimingVersion: rules.OriginalManagementTimingVersion, CompatibilityVersion: rules.CTP2CompatibilityVersion, Starter: rules.RuntimeStarter{Domain: DomainLand, Movement: 100, Health: 10}, Units: []rules.RuntimeUnitDefinition{{ID: "U", Domain: DomainLand, Movement: 100, Health: 10, ProductionCost: 10}}, Production: []rules.RuntimeProduction{{ID: "U", Kind: ProductionUnit, Cost: 10}, {ID: "B", Kind: ProductionBuilding, Cost: 8}}, TerrainImprovements: []rules.RuntimeTerrainImprovementDefinition{{ID: "ROAD", PublicWorksCost: 4, BuildTurns: 2, MovementCostDelta: -1}, {ID: "FARM", PublicWorksCost: 2, BuildTurns: 1, YieldFood: 1}}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	s.Rules = RulesPin{Version: runtime.CompatibilityVersion, Definitions: raw, ContentHash: hash}
	s.Phase.Mode = mode
	s.Players[0].Controller = controller
	s.Tiles = []Tile{{ID: "a", Terrain: TerrainPlains, Open: true, OwnerID: "player-a"}, {ID: "b", X: 1, Terrain: TerrainPlains, Open: true, OwnerID: "player-a"}, {ID: "c", X: 2, Terrain: TerrainPlains, Open: true, OwnerID: "player-a"}}
	s.Units = []Unit{{ID: "worker", TypeID: "U", OwnerID: "player-a", TileID: "b", Domain: DomainLand, Movement: 100, MaxMovement: 100, Health: 10, MaxHealth: 10, Effects: []Effect{{ID: "terraform", Kind: EffectSpecialTerraform, Value: 1}}}}
	s.Cities = []City{{ID: "city", OwnerID: "player-a", TileID: "a", Population: 3, Happiness: 100}}
	s.Nations[0].Gold = 1000
	s.Nations[0].PublicWorks = 8
	return s
}

// Governor::FillEmptyBuildQueues and PlaceTileImprovements issue current-phase
// city/PW bodies; shared queue-edit/rush rules still determine all actual costs.
// Literal head10 costs20 gold to rush; road costs4 PW and remains a future job.
func TestManagementTimingCityLoopAndUnitlessConstructionUseActualBodies(t *testing.T) {
	for _, mode := range []string{"sequential", "long_turn", "simultaneous", "hybrid"} {
		for _, controller := range []string{ControllerHuman, ControllerAI} {
			t.Run(mode+"/"+controller, func(t *testing.T) {
				s := managementCityState(t, mode, controller)
				n := 0
				apply := func(kind string, body any) []Event {
					t.Helper()
					n++
					raw, _ := json.Marshal(body)
					next, events, _, err := Apply(s, Command{SchemaVersion: CommandSchemaV1, ID: fmt.Sprintf("management-%d", n), ActorPlayerID: "player-a", Type: kind, Payload: raw}, s.Rules, fixtureSources())
					if err != nil {
						t.Fatal(kind, err)
					}
					s = next
					encoded, _ := CanonicalStateJSON(s)
					s, err = DecodeCanonicalStateJSON(encoded)
					if err != nil {
						t.Fatal(err)
					}
					return events
				}
				apply(CommandQueueProduction, QueueProductionPayload{CityID: "city", Item: ProductionItem{ID: "U"}})
				if len(s.Cities[0].Queue) != 1 || s.Cities[0].Queue[0].Cost != 10 {
					t.Fatal("first city body merely queued")
				}
				head := s.Cities[0].Queue[0].EntryID
				apply(CommandQueueProduction, QueueProductionPayload{CityID: "city", Item: ProductionItem{ID: "U"}})
				if len(s.Cities[0].Queue) != 2 || s.Cities[0].Queue[1].EntryID == head {
					t.Fatal("second city body was not actual insertion")
				}
				apply(CommandEditProduction, EditProductionPayload{CityID: "city", Entries: []QueueSelection{{EntryID: head}, {ItemID: "B"}}})
				apply(CommandRushBuy, RushBuyPayload{CityID: "city"})
				if s.Nations[0].Gold != 980 || s.Cities[0].StoredProduction != 10 {
					t.Fatal("rush price/grant differs from shared mechanics", s.Nations[0].Gold, s.Cities[0].StoredProduction)
				}
				tail := s.Cities[0].Queue[1].EntryID
				apply(CommandCancelProduction, map[string]string{"city_id": "city", "entry_id": tail})
				if len(s.Cities[0].Queue) != 1 || s.Cities[0].Queue[0].EntryID != head || s.Cities[0].StoredProduction != 10 {
					t.Fatal("cancellation lost actual unchanged head")
				}
				apply(CommandSetSpecialists, SetSpecialistsPayload{CityID: "city", Specialists: map[string]int{"POP_SCIENTIST": 1}})
				if s.Cities[0].Specialists["POP_SCIENTIST"] != 1 {
					t.Fatal("specialists deferred")
				}
				policy := s.Policy
				events := apply(CommandBuildImprovement, BuildImprovementPayload{TileID: "b", ImprovementID: "ROAD"})
				if events[0].Type != EventImprovementQueued || s.Nations[0].PublicWorks != 4 || len(s.Overlays) != 1 || s.Overlays[0].Remaining != 2 || !reflect.DeepEqual(s.Policy, policy) {
					t.Fatal("unitless body was not actual paid construction job")
				}
				if mode == "simultaneous" || mode == "hybrid" {
					events = apply(CommandBuildImprovement, BuildImprovementPayload{UnitID: "worker", TileID: "c", ImprovementID: "FARM"})
					if events[0].Type != "command.queued" || s.Nations[0].PublicWorks != 4 || len(s.Overlays) != 1 {
						t.Fatal("unit-bound physical construction gained management timing")
					}
				}
			})
		}
	}
}
func TestManagementTimingClosedCommandFamilyDoesNotInferPurpose(t *testing.T) {
	positive := []string{CommandSetGovernment, CommandSetPublicWorksRate, CommandSetScienceRate, CommandSetResearch, CommandSetResearchGoal, CommandSetResearchObjectGoal, CommandSetReadiness, CommandSetSocialPolicy, CommandQueueProduction, CommandCancelProduction, CommandEditProduction, CommandRushBuy, CommandSetSpecialists, CommandEstablishContact, CommandSetWar, CommandProposeAgreement, CommandRespondAgreement, CommandCancelResearchStop}
	for _, kind := range positive {
		if !IsManagementCommand(rules.OriginalManagementTimingVersion, kind, []byte(`{}`)) {
			t.Fatal("missing mapped native management command", kind)
		}
		if IsManagementCommand("", kind, nil) {
			t.Fatal("legacy acquired management timing")
		}
	}
	for _, kind := range []string{CommandCreateTradeRoute, CommandEstablishEmbassy, CommandThrowParty, CommandPlantNuke, CommandGiftUnit, CommandFoundCity, CommandMoveUnit, CommandTerraform, CommandSetGovernor, CommandNoop, "future-management"} {
		if IsManagementCommand(rules.OriginalManagementTimingVersion, kind, []byte(`{}`)) {
			t.Fatal("unmapped physical/deferred family classified", kind)
		}
	}
	for _, body := range []string{`{"unit_id":"worker","tile_id":"b","improvement_id":"ROAD"}`, `null`, `{"tile_id":"b"}`} {
		if IsManagementCommand(rules.OriginalManagementTimingVersion, CommandBuildImprovement, []byte(body)) {
			t.Fatal("unavailable/unit-bound construction classified immediate", body)
		}
	}
}
