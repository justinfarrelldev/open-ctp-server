package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestNativeEconomyOrdinaryFoundPopulationRejectCASRestartAndActualYear(t *testing.T) {
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		t.Run(controller, func(t *testing.T) {
			state, _ := nativeEconomyState(t)
			state.Cities = nil
			for n := range state.Tiles {
				state.Tiles[n].InfluenceCityID = ""
			}
			state.Tiles = append(state.Tiles, Tile{ID: "far", X: 20, Y: 20, Terrain: "TERRAIN_PLAINS", Open: true})
			state.Units = []Unit{{ID: "founder", OwnerID: "player-a", TypeID: "UNIT_SETTLER", TileID: "a", Domain: DomainLand, Movement: 100, MaxMovement: 100, Effects: []Effect{{ID: "settler", Kind: EffectSettler}}}, {ID: "foreign-founder", OwnerID: "player-b", TypeID: "UNIT_SETTLER", TileID: "far", Domain: DomainLand, Movement: 100, MaxMovement: 100, Effects: []Effect{{ID: "settler", Kind: EffectSettler}}}}
			for n := range state.Players {
				if state.Players[n].ID == "player-a" {
					state.Players[n].Controller = controller
				}
			}
			if controller == ControllerAI {
				state.AIControl = &AIControlState{Version: AIControllerVersion, GameID: 44, RulesHash: state.Rules.ContentHash, CatalogHash: strings.Repeat("a", 64)}
			}
			sources := fixtureSources()
			found := Command{SchemaVersion: CommandSchemaV1, ID: "native-found", ActorPlayerID: "player-a", Type: CommandFoundCity, Payload: []byte(`{"unit_id":"founder","city_id":"fresh","name":"Fresh"}`)}
			next, _, _, err := Apply(state, found, state.Rules, sources)
			if err != nil {
				t.Fatal(err)
			}
			if len(next.Cities) != 1 || next.Cities[0].NativeEconomy == nil || next.Cities[0].NativeEconomy.Happiness != 75 {
				t.Fatal("ordinary fresh source constructor missing")
			}
			raw, _ := CanonicalStateJSON(next)
			next, err = DecodeCanonicalStateJSON(raw)
			if err != nil {
				t.Fatal(err)
			}
			before, _ := CanonicalStateJSON(next)
			command := Command{SchemaVersion: CommandSchemaV1, ID: "native-population", ActorPlayerID: "player-a", Type: CommandSetSpecialists, Payload: []byte(`{"city_id":"fresh","specialists":{"POP_SCIENTIST":1}}`)}
			if controller == ControllerAI {
				work, err := NewAIPlayerWork("player-a", next.Phase.Turn, 1, []byte(`{"phase":"governor","schema":"`+AIControllerVersion+`"}`))
				if err != nil {
					t.Fatal(err)
				}
				command.AI = &AIWorkTransition{Next: work}
			}
			bad := command
			bad.Payload = []byte(`{"city_id":"fresh","specialists":{"POP_SLAVE":1}}`)
			if _, _, _, err := Apply(next, bad, next.Rules, sources); err == nil {
				t.Fatal("ordinary native command created slave")
			}
			after, _ := CanonicalStateJSON(next)
			if !bytes.Equal(before, after) {
				t.Fatal("rejected native command changed source state/work/RNG")
			}
			accepted, _, _, err := Apply(next, command, next.Rules, sources)
			if err != nil {
				t.Fatal(err)
			}
			if controller == ControllerAI {
				if _, _, _, err := Apply(accepted, command, accepted.Rules, sources); err == nil {
					t.Fatal("stale native population work CAS accepted")
				}
			}
			raw, _ = CanonicalStateJSON(accepted)
			accepted, err = DecodeCanonicalStateJSON(raw)
			if err != nil {
				t.Fatal(err)
			}
			// Return the scientist through a real ordinary body before source growth.
			accepted, _, _, err = Apply(accepted, Command{SchemaVersion: CommandSchemaV1, ID: "native-workers", ActorPlayerID: "player-a", Type: CommandSetSpecialists, Payload: []byte(`{"city_id":"fresh","specialists":{}}`)}, accepted.Rules, sources)
			if err != nil {
				t.Fatal(err)
			}
			rng, _ := json.Marshal(accepted.RNG)
			for _, actor := range []string{"player-a", "player-b"} {
				accepted, _, _, err = Apply(accepted, Command{SchemaVersion: CommandSchemaV1, ID: "native-pass-" + actor, ActorPlayerID: actor, Type: CommandRoundComplete, Payload: []byte(`{}`)}, accepted.Rules, sources)
				if err != nil {
					t.Fatal(err)
				}
				raw, _ = CanonicalStateJSON(accepted)
				accepted, err = DecodeCanonicalStateJSON(raw)
				if err != nil {
					t.Fatal(err)
				}
			}
			city := accepted.Cities[0]
			// Source collection center F30/P6/G20 +ceil(1/6 of F60/P12/G40)
			// =F40/P8/G27; food12 ->growth2100; wages4 ->science12 ->cash11.
			// The existing sequential scheduler advances one whole shared economy
			// callback per round-complete (not one per pair). Second callback uses
			// retained crime.10: food36/growth1800/prod7/science10/cash10.
			// Total fractional population3900 and actual treasury121.
			if city.NativeEconomy.PartialPopulation != 3900 || city.NativeEconomy.GrowthRate != 1800 || city.NativeEconomy.Science != 10 || city.NativeEconomy.NetGold != 10 || city.Population != 1 || city.StoredFood != 0 || city.Yields.Production != 7 {
				t.Fatalf("ordinary source year literal: %+v", city)
			}
			nation := nationForID(&accepted, "nation-a")
			if nation.Gold != 121 {
				t.Fatalf("ordinary source cash science split: %+v", nation)
			}
			now, _ := json.Marshal(accepted.RNG)
			if !bytes.Equal(rng, now) {
				t.Fatal("ordinary native nominal year drew extra RNG")
			}
			inspector, err := NewInspector(accepted)
			if err != nil {
				t.Fatal(err)
			}
			quote, err := inspector.OwnNativeEconomicForecast(context.Background(), OwnEconomicForecastRequest{Version: NativeEconomicForecastVersion, PlayerID: "player-a", Revision: accepted.Revision, Turn: accepted.Phase.Turn, RulesHash: accepted.Rules.ContentHash, CityID: "fresh"})
			if err != nil || quote == nil || quote.Cities[0].NativeMetrics.GrowthRate == nil {
				t.Fatal("fresh post-restart native facts unavailable", err)
			}
		})
	}
}
