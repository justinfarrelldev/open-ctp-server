package engine

import (
	"encoding/json"
	"testing"
)

func TestQueuedEditEvidenceWaitsForActualBodyAndExcludesRemovedRetainedEntryTrial(t *testing.T) {
	state := aiProductionReplacementFixture(t)
	state.Phase.Mode = "simultaneous"
	state.Cities[0].Queue = []ProductionItem{{ID: "building", Kind: ProductionBuilding, Cost: 9}}
	identified, err := WithQueueIdentities(state)
	if err != nil {
		t.Fatal(err)
	}
	old := identified.Cities[0].Queue[0].EntryID
	command := aiObservedQueueCommand()
	command.ID = "edit-replace"
	command.Type = CommandEditProduction
	command.Payload = []byte(`{"city_id":"own-city","entries":[{"item_id":"warrior"}]}`)
	state, events, _, err := Apply(state, command, state.Rules, fixtureSources())
	if err != nil || events[0].AIObservations != nil {
		t.Fatal("planning-only edit fabricated accepted insertion", err)
	}
	command.ID = "edit-retain-old"
	command.Payload, _ = json.Marshal(EditProductionPayload{CityID: "own-city", Entries: []QueueSelection{{EntryID: old}}})
	state, events, _, err = Apply(state, command, state.Rules, fixtureSources())
	if err != nil || events[0].AIObservations != nil {
		t.Fatal("valid baseline retention proposal unexpectedly failed/claimed actual body", err)
	}
	command.ID = "close-edit-a"
	command.Type = CommandRoundComplete
	command.Payload = []byte(`{}`)
	state, _, _, err = Apply(state, command, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	command.ID = "close-edit-b"
	command.ActorPlayerID = "player-b"
	state, events, _, err = Apply(state, command, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	batch := events[0].AIObservations
	if batch == nil || len(batch.Production) != 1 || batch.Production[0].CommandID != "edit-replace" || batch.Production[0].Operation != "edit" || batch.Production[0].EntryID == old {
		t.Fatal("failed retained-entry trial contributed new insertion evidence")
	}
	if len(state.Notifications) != 1 || state.Notifications[0].CommandID != "edit-retain-old" || state.Notifications[0].Kind != "order.rejected" {
		t.Fatal("actual queued edit failure not represented by ordinary authority")
	}
}
