package service

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

const privateReadAggregatePattern = `SELECT[\s\S]+FROM world_turn_states AS state[\s\S]+WHERE state.game_id = \$1`

func controllerInputState(t *testing.T) engine.State {
	t.Helper()
	s := privateWorkState()
	s.Players[0].ID = "account-7"
	s.Phase.ActivePlayerOrder = []string{"account-7", "account-8"}
	s.Players = append(s.Players, engine.Player{ID: "account-8", NationID: "nation-b", Lifecycle: engine.PlayerActive, Controller: engine.ControllerAI})
	s.AIControl.Players = []engine.AIPlayerWork{privateWork(t, "account-7", 1, "own-state"), privateWork(t, "account-8", 1, "FOREIGN_WORK_CANARY")}
	return s
}
func TestAIWorkControllerInputOwnsOnlyActorWork(t *testing.T) {
	// Purpose: the production adapter's durable read is the player projection
	// plus one actor's private memory, never a whole-controller canonical import.
	svc, mock := newMockService(t)
	state := controllerInputState(t)
	state.Revision = 2
	state.EventSequence = 2
	mock.ExpectQuery(privateReadAggregatePattern).WithArgs(int64(44)).WillReturnRows(aggregateRows(t, state))
	input, err := NewAIGateway(svc).ControllerInput(context.Background(), 44, "account-7")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("FOREIGN_WORK_CANARY")) || input.Work == nil || input.Work.PlayerID != "account-7" || input.Work.ContentHash != state.AIControl.Players[0].ContentHash || input.Version != engine.AIControllerVersion || input.EventSequence != 2 {
		t.Fatalf("bad private input: %s", raw)
	}
	if bytes.Contains(raw, []byte(state.AIControl.Players[1].ContentHash)) {
		t.Fatal("foreign work digest exposed")
	}
	input.Work.Data[0] = 'x'
	if !json.Valid(state.AIControl.Players[0].Data) {
		t.Fatal("own controller input aliases aggregate")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
func TestAIWorkControllerInputRejectsHumanForeignGameAndCancellation(t *testing.T) {
	for _, kind := range []string{"human", "wrong-game", "terminal"} {
		t.Run(kind, func(t *testing.T) {
			svc, mock := newMockService(t)
			state := controllerInputState(t)
			switch kind {
			case "human":
				state.Players[0].Controller = engine.ControllerHuman
				state.AIControl.Players = state.AIControl.Players[1:]
			case "wrong-game":
				state.AIControl.GameID = 45
			case "terminal":
				state.Terminal = engine.TerminalState{Ended: true, Reason: "owner_ended", WinningPlayerID: "account-7"}
				state.Phase.ResolutionLocked = true
				state.AIControl.Players = nil
			}
			mock.ExpectQuery(privateReadAggregatePattern).WithArgs(int64(44)).WillReturnRows(aggregateRows(t, state))
			if _, err := NewAIGateway(svc).ControllerInput(context.Background(), 44, "account-7"); err == nil {
				t.Fatal("unauthorized private work read")
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
	svc, mock := newMockService(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := NewAIGateway(svc).ControllerInput(ctx, 44, "account-7"); err == nil {
		t.Fatal("cancelled input read accepted")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
