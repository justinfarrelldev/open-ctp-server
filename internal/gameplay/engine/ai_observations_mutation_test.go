package engine

import "testing"

func TestPrivateCityCaptureLossRevoltRemovalAndFloodFacts(t *testing.T) {
	state := aiCityObservationFixture()
	for index := range state.Players {
		state.Players[index].Controller = ControllerAI
	}
	state.Cities = []City{{ID: "owned", OwnerID: "player-a", TileID: "home", Population: 3}}
	if got, err := captureCityAt(&state, "player-b", "home"); err != nil || got != "owned" {
		t.Fatal("capture failed")
	}
	batch := takeAIObservationBatch(&state)
	if batch == nil || len(batch.Cities) != 2 || batch.Cities[0].Kind != AICityLost || batch.Cities[0].PlayerID != "player-a" || batch.Cities[1].Kind != AICityCaptured || batch.Cities[1].PlayerID != "player-b" {
		t.Fatalf("actual ownership-transfer chronology=%+v", batch)
	}
	transferRevoltingCity(&state, &state.Cities[0])
	batch = takeAIObservationBatch(&state)
	if batch == nil || len(batch.Cities) != 2 || batch.Cities[0].PlayerID != "player-b" || batch.Cities[1].PlayerID == "player-b" {
		t.Fatal("revolt own loss/new-owned capture observations omitted")
	}
	removeCityByID(&state, "owned")
	batch = takeAIObservationBatch(&state)
	if batch == nil || len(batch.Cities) != 1 || batch.Cities[0].Kind != AICityLost {
		t.Fatal("city death omitted last own fact")
	}
	state.Cities = []City{{ID: "flooded", OwnerID: "player-a", TileID: "home", Population: 4}}
	removeFloodedOccupants(&state, "home")
	batch = takeAIObservationBatch(&state)
	if batch == nil || len(batch.Cities) != 1 || batch.Cities[0].Population != 4 {
		t.Fatal("flood erased private own history without loss fact")
	}
}
func TestPrivateCityNuclearAndParkCallbacksKeepOwnedLastFacts(t *testing.T) {
	state := aiCityObservationFixture()
	state.Cities = []City{{ID: "target", OwnerID: "player-a", TileID: "home", Population: 8}}
	detonateNukeAtCity(&state, "target", "missing-source", nil)
	batch := takeAIObservationBatch(&state)
	if batch == nil || len(batch.Cities) != 1 || batch.Cities[0].PreviousPopulation != 8 || batch.Cities[0].Population != 2 {
		t.Fatalf("nuclear reduction callback=%+v", batch)
	}
	state.Cities = []City{{ID: "park-one", OwnerID: "player-a", TileID: "home", Population: 3}, {ID: "park-two", OwnerID: "player-a", TileID: "foreign", Population: 4}}
	state.Tiles[0].Pollution = 10
	state.Tiles[1].Pollution = 20
	convertPollutedCitiesToParks(&state, "player-a", "", 2)
	batch = takeAIObservationBatch(&state)
	if batch == nil || len(batch.Cities) != 2 || batch.Cities[0].CityID != "park-two" || batch.Cities[1].CityID != "park-one" {
		t.Fatalf("source selected park order not retained: %+v", batch)
	}
}
