package ai

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestGoalComponentStoredTurnCannotPostdateItsOrdinaryWorkEnvelope(t *testing.T) {
	input, policies, memory := goalMapMemoryFixture(t)
	saved, err := PrepareGoalMemoryCheckpoint(context.Background(), input, memory, policies)
	if err != nil {
		t.Fatal(err)
	}
	memory.LastTurn = 13
	data, hash, err := EncodeGoalMemory(memory, policies)
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(saved.Next.Data, &root); err != nil {
		t.Fatal(err)
	}
	root[goalMemoryWorkKey], err = json.Marshal(controllerComponentEnvelope{Data: data, SHA256: hash})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	work, err := engine.NewAIPlayerWork("own", 12, saved.Next.Sequence, raw)
	if err != nil {
		t.Fatal(err)
	}
	input.Projection.Turn = 13
	input.Work = &work
	if _, err := GoalMemoryFromWork(context.Background(), input, policies); err == nil {
		t.Fatal("goal source facts from turn13 were accepted inside work saved at turn12")
	}
}
func TestControllerIdentityPreservesExistingSettlementWireLayout(t *testing.T) {
	input, _, _ := goalMapMemoryFixture(t)
	raw, err := json.Marshal(input.Identity())
	if err != nil {
		t.Fatal(err)
	}
	expected := `{"game_id":44,"player_id":"own","rules_hash":"` + input.RulesHash + `","ai_hash":"` + input.CatalogHash + `"}`
	if string(raw) != expected {
		t.Fatalf("shared identity changed established component bytes: %s", raw)
	}
	old := SettlementIdentity(input.Identity())
	other, err := json.Marshal(old)
	if err != nil || string(other) != expected {
		t.Fatal("legacy settlement identity alias changed wire schema")
	}
}
