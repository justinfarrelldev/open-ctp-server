package visibility

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestProjectContextOwnedQueueIsExplicitPrivateAndCancelable(t *testing.T) {
	s := fixtureState()
	legacy, err := Project(s, "a")
	if err != nil {
		t.Fatal(err)
	}
	old, _ := json.Marshal(legacy)
	if bytes.Contains(old, []byte("own_command_queue")) {
		t.Fatal("legacy acquired queue metadata")
	}
	s.AIControl = &engine.AIControlState{Version: engine.AIControllerVersion, GameID: 44, RulesHash: s.Rules.ContentHash, CatalogHash: strings.Repeat("a", 64), OrdinaryBodyHistoryVersion: engine.AIOrdinaryBodyObservationVersion, EvidenceVerificationVersion: engine.AIEvidenceVerificationVersion}
	s.Policy.Queue = []engine.TurnPolicyCommand{{Kind: "action", ActorID: "a", CommandID: "own", IdempotencyKey: "own", Payload: []byte(`{}`)}, {Kind: "action", ActorID: "b", CommandID: "FOREIGN_QUEUE_CANARY", IdempotencyKey: "foreign", Payload: []byte(`{}`)}}
	p, err := ProjectContext(context.Background(), s, "a")
	if err != nil || p.OwnCommandQueue == nil || !p.OwnCommandQueue.Complete || len(p.OwnCommandQueue.CommandIDs) != 1 || p.OwnCommandQueue.CommandIDs[0] != "own" {
		t.Fatal("exact owned queue missing", err)
	}
	raw, _ := json.Marshal(p)
	if bytes.Contains(raw, []byte("FOREIGN_QUEUE_CANARY")) {
		t.Fatal("foreign queue exposed")
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ProjectContext(canceled, s, "a"); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled projection admitted")
	}
	if _, err := ProjectContext(nil, s, "a"); err == nil {
		t.Fatal("nil context admitted")
	}
}
