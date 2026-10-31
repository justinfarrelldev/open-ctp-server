package engine

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestAIPhysicalBodyActualRejectedQueuedBodyRetainsClosedExactRequest(t *testing.T) {
	for _, mode := range []string{"simultaneous", "hybrid"} {
		t.Run(mode, func(t *testing.T) {
			state := physicalBodyFixture(t)
			state.Phase.Mode = mode
			spare := state.Units[0]
			spare.ID = "spare"
			state.Units = append(state.Units, spare)
			command := fixtureCommand()
			for _, kind := range []string{CommandDisband, CommandSleep} {
				command.ID = kind
				command.Type = kind
				command.Payload = []byte(`{"unit_id":"actor","ignored":"PRIVATE_CANARY"}`)
				next, events, _, err := Apply(state, command, state.Rules, fixtureSources())
				if err != nil {
					t.Fatal(err)
				}
				for _, e := range events {
					if e.AIObservations != nil && (len(e.AIObservations.PhysicalBodies) != 0 || len(e.AIObservations.Rejections) != 0) {
						t.Fatal("proposal was actual physical outcome")
					}
				}
				state = next
			}
			command.ID = "close-a"
			command.Type = CommandRoundComplete
			command.Payload = []byte(`{}`)
			next, _, _, err := Apply(state, command, state.Rules, fixtureSources())
			if err != nil {
				t.Fatal(err)
			}
			state = next
			command.ID = "close-b"
			command.ActorPlayerID = "player-b"
			final, events, _, err := Apply(state, command, state.Rules, fixtureSources())
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, e := range events {
				if e.AIObservations == nil {
					continue
				}
				for _, rejection := range e.AIObservations.Rejections {
					if rejection.CommandType != CommandSleep {
						continue
					}
					found = true
					if rejection.PhysicalBodyRequest == nil || rejection.PhysicalBodyRequest.Version != AIPhysicalBodyObservationVersion || string(rejection.PhysicalBodyRequest.Payload) != `{"unit_id":"actor"}` {
						t.Fatal("actual rejected physical request lost", rejection)
					}
					raw, _ := json.Marshal(rejection)
					if bytes.Contains(raw, []byte("CANARY")) {
						t.Fatal("rejection copied raw caller metadata")
					}
					if err := ValidateAIRejectionObservation(rejection, "player-a", final.Phase.Turn); err != nil {
						t.Fatal(err, rejection.Notification, state.Phase.Turn)
					}
				}
			}
			if !found {
				t.Fatal("actual late rejected physical body not journalled")
			}
		})
	}
}
