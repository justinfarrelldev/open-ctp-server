package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestOwnCommandQueueStrictCompleteOwnedSortedAndBounded(t *testing.T) {
	s, err := InitializeAIOrdinaryBodyHistory(ordinaryBodyFixture())
	if err != nil {
		t.Fatal(err)
	}
	s, err = InitializeAIEvidenceVerification(s)
	if err != nil {
		t.Fatal(err)
	}
	s.Policy.Queue = []TurnPolicyCommand{{ActorID: "player-a", CommandID: "z-own"}, {ActorID: "player-b", CommandID: "FOREIGN_QUEUE_CANARY", Payload: []byte(`{"secret":"FOREIGN_PAYLOAD_CANARY"}`)}, {ActorID: "player-a", CommandID: "a-own"}}
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		s.Players[0].Controller = controller
		inspector, err := NewInspector(s)
		if err != nil {
			t.Fatal(err)
		}
		observed, err := inspector.OwnCommandQueue(context.Background(), "player-a")
		if err != nil || observed == nil || !observed.Complete || observed.Version != OwnCommandQueueVersion || !reflect.DeepEqual(observed.CommandIDs, []string{"a-own", "z-own"}) {
			t.Fatal("incomplete/foreign queue", observed, err)
		}
		if observed.GameID != s.AIControl.GameID || observed.PlayerID != "player-a" || observed.Revision != s.Revision || observed.Sequence != s.EventSequence || observed.Turn != s.Phase.Turn || observed.RulesHash != s.Rules.ContentHash || observed.CatalogHash != s.AIControl.CatalogHash {
			t.Fatal("queue lost exact frontier/scope")
		}
		raw, _ := json.Marshal(observed)
		if bytes.Contains(raw, []byte("FOREIGN")) {
			t.Fatal("foreign queue data leaked")
		}
		observed.CommandIDs[0] = "mutated"
		again, _ := inspector.OwnCommandQueue(context.Background(), "player-a")
		if again.CommandIDs[0] != "a-own" {
			t.Fatal("mutable queue alias")
		}
		canceled, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := inspector.OwnCommandQueue(canceled, "player-a"); !errors.Is(err, context.Canceled) {
			t.Fatal("queue cancellation ignored")
		}
		if _, err := inspector.OwnCommandQueue(nil, "player-a"); err == nil {
			t.Fatal("nil context admitted")
		}
	}
	s.Policy.Queue = []TurnPolicyCommand{{ActorID: "player-a", CommandID: strings.Repeat("x", MaxOwnCommandQueueBytes)}}
	inspector, _ := NewInspector(s)
	large, err := inspector.OwnCommandQueue(context.Background(), "player-a")
	if err != nil || large == nil || large.Complete || len(large.CommandIDs) != 0 {
		t.Fatal("oversized snapshot claimed complete/partial")
	}
	s.AIControl.EvidenceVerificationVersion = ""
	inspector, _ = NewInspector(s)
	legacy, err := inspector.OwnCommandQueue(context.Background(), "player-a")
	if err != nil || legacy != nil {
		t.Fatal("legacy queue disclosure/migration")
	}
}
