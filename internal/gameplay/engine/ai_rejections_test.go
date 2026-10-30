package engine

import (
	"encoding/json"
	"fmt"
	"testing"
)

// Source: scheduler failure handling needs actual execution results, not accepted
// proposals. Ordinary queued edit bodies can invalidate an earlier retained head.
func TestAIRejectionsJournalActualBodiesBeyondNotificationWindow(t *testing.T) {
	state := aiProductionReplacementFixture(t)
	state.Phase.Mode = "simultaneous"
	state.Cities[0].Queue = []ProductionItem{{ID: "building", Kind: ProductionBuilding, Cost: 9}}
	identified, err := WithQueueIdentities(state)
	if err != nil {
		t.Fatal(err)
	}
	old := identified.Cities[0].Queue[0].EntryID
	command := aiObservedQueueCommand()
	command.ID = "actual-replacement"
	command.Type = CommandEditProduction
	command.Payload = []byte(`{"city_id":"own-city","entries":[{"item_id":"warrior"}]}`)
	state, events, _, err := Apply(state, command, state.Rules, fixtureSources())
	if err != nil || events[0].AIObservations != nil {
		t.Fatal("proposal manufactured body result", err)
	}
	for n := 0; n < NotificationWindow+1; n++ {
		command.ID = fmt.Sprintf("discarded-retention-%03d", n)
		command.Payload, _ = json.Marshal(EditProductionPayload{CityID: "own-city", Entries: []QueueSelection{{EntryID: old}}})
		state, events, _, err = Apply(state, command, state.Rules, fixtureSources())
		if err != nil || events[0].AIObservations != nil {
			t.Fatal("proposal rejected or manufactured body evidence", err)
		}
	}
	command.Type = CommandRoundComplete
	command.ID = "finish-a"
	command.Payload = []byte(`{}`)
	state, _, _, err = Apply(state, command, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	command.ID = "finish-b"
	command.ActorPlayerID = "player-b"
	state, events, _, err = Apply(state, command, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	batch := events[0].AIObservations
	if batch == nil || batch.RejectionSchema != AIRejectionObservationVersion || len(batch.Rejections) != NotificationWindow+1 {
		t.Fatalf("actual failures not durable: %+v", batch)
	}
	for n, fact := range batch.Rejections {
		if fact.Ordinal != n || fact.Notification.PlayerID != "player-a" || fact.Notification.CommandID != fmt.Sprintf("discarded-retention-%03d", n) || fact.Notification.Kind != "order.rejected" || fact.CommandType != CommandEditProduction {
			t.Fatalf("foreign or out-of-order failure: %+v", fact)
		}
	}
	if len(batch.Production) != 1 || batch.Production[0].CommandID != "actual-replacement" {
		t.Fatal("discarded trials credited insertion")
	}
	if len(state.Notifications) != NotificationWindow || state.Notifications[0].CommandID == batch.Rejections[0].Notification.CommandID {
		t.Fatal("fixture failed to evict first result")
	}
	raw, err := json.Marshal(events[0])
	if err != nil {
		t.Fatal(err)
	}
	var event Event
	if err = json.Unmarshal(raw, &event); err != nil {
		t.Fatal(err)
	}
	if len(event.AIObservations.Rejections) != NotificationWindow+1 {
		t.Fatal("event restart lost evicted authority")
	}
}

func TestAIRejectionTraceCloneAndLegacyOmission(t *testing.T) {
	state := aiProductionReplacementFixture(t)
	command := aiObservedQueueCommand()
	if err := recordRejectedOrderNotification(&state, command); err != nil {
		t.Fatal(err)
	}
	clone := State{}
	copyAIObservationTrace(&clone, state)
	clone.AIObservationTrace.rejections[0].Notification.CommandID = "changed"
	if state.AIObservationTrace.rejections[0].Notification.CommandID == "changed" {
		t.Fatal("trial aliases authority trace")
	}
	state.AIObservationTrace = nil
	for n := range state.Players {
		if state.Players[n].ID == command.ActorPlayerID {
			state.Players[n].Controller = ControllerHuman
		}
	}
	if err := recordRejectedOrderNotification(&state, command); err != nil {
		t.Fatal(err)
	}
	if takeAIObservationBatch(&state) != nil {
		t.Fatal("human acquired private rejection history")
	}
	state.AIControl = nil
	state.AIObservationTrace = nil
	if err := recordRejectedOrderNotification(&state, command); err != nil {
		t.Fatal(err)
	}
	if takeAIObservationBatch(&state) != nil {
		t.Fatal("legacy acquired private history")
	}
}
