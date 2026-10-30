package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
)

func TestEconomicForecastSharedMetricsNeverCertifyNativeStrategicFacts(t *testing.T) {
	state := economicForecastState(t)
	inspector, _ := NewInspector(state)
	req := OwnEconomicForecastRequest{Version: SharedEconomicForecastVersion, PlayerID: "player-a", Revision: state.Revision, Turn: state.Phase.Turn, RulesHash: state.Rules.ContentHash}
	quote, err := inspector.OwnEconomicForecast(context.Background(), req)
	if err != nil || quote == nil {
		t.Fatal(err)
	}
	native := quote.Cities[0].NativeMetrics
	if native.Value != nil || native.GrossProduction != nil || native.GrowthRate != nil || native.GrossGold != nil || native.Happiness != nil {
		t.Fatal("shared Yield/int happiness falsely certified native source metrics")
	}
}

func TestEconomicForecastForeignPrivateBytesDoNotChangeOwnQuote(t *testing.T) {
	state := economicForecastState(t)
	req := OwnEconomicForecastRequest{Version: SharedEconomicForecastVersion, PlayerID: "player-a", Revision: state.Revision, Turn: state.Phase.Turn, RulesHash: state.Rules.ContentHash}
	inspector, _ := NewInspector(state)
	first, err := inspector.OwnEconomicForecast(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	state.Cities = append(state.Cities, City{ID: "hidden", OwnerID: "player-b", TileID: "c", Population: 999, StoredFood: 87654, Yields: Yield{Production: 999999}, Happiness: 1, Buildings: []Building{{ID: "hidden", Upkeep: 888}}})
	state.Nations[1].Gold = 99999
	state.Nations[1].FranchiseProduction = 12345
	state.Units = append(state.Units, Unit{ID: "hidden", OwnerID: "player-b", TileID: "c", Attack: 9999, Defense: 9999, Health: 1})
	inspector, _ = NewInspector(state)
	second, err := inspector.OwnEconomicForecast(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(first)
	b, _ := json.Marshal(second)
	if !bytes.Equal(a, b) {
		t.Fatal("foreign private census changed owner economic quote")
	}
	if foreign, err := inspector.OwnEconomicForecast(context.Background(), OwnEconomicForecastRequest{Version: req.Version, PlayerID: req.PlayerID, RulesHash: req.RulesHash, Revision: req.Revision, Turn: req.Turn, CityID: "hidden"}); err == nil || foreign != nil {
		t.Fatal("foreign city private quote disclosed")
	}
}

func TestSharedPopulationOrdinaryRuleIsControllerIndependent(t *testing.T) {
	for _, controller := range []string{ControllerAI, ControllerHuman} {
		state := economicForecastState(t)
		state.Players[0].Controller = controller
		command := Command{SchemaVersion: CommandSchemaV1, ID: "preserve", ActorPlayerID: "player-a", Type: CommandSetSpecialists, Payload: []byte(`{"city_id":"home","specialists":{"POP_SLAVE":1,"POP_LABORER":2}}`)}
		if _, _, _, err := Apply(state, command, state.Rules, fixtureSources()); err != nil {
			t.Fatalf("%s ordinary valid rejected: %v", controller, err)
		}
		command.Payload = []byte(`{"city_id":"home","specialists":{"POP_LABORER":2}}`)
		if _, _, _, err := Apply(state, command, state.Rules, fixtureSources()); err == nil {
			t.Fatalf("%s acquired slave removal permission", controller)
		}
	}
}
