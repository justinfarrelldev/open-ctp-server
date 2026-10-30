package engine

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestWarHistoryValidationOwnerCopyAndSharedAcceptedPeace(t *testing.T) {
	for _, kind := range []string{"future", "unknown-version", "unversioned", "empty", "peace-after-active-start"} {
		t.Run(kind, func(t *testing.T) {
			state := warHistoryState(t)
			setWarState(&state, "player-a", "player-b", true)
			history := ownWarHistory(t, state)
			switch kind {
			case "future":
				date := state.Phase.Turn + 1
				history.StartedTurn = &date
			case "unknown-version":
				history.Version = "future"
			case "unversioned":
				state.Rules.Definitions = nil
				state.AIControl = nil
			case "empty":
				history.StartedTurn = nil
			case "peace-after-active-start":
				state.Phase.Turn++
				date := state.Phase.Turn
				history.LastEndedTurn = &date
			}
			if err := ValidateState(state); err == nil {
				t.Fatal("invalid future/unsupported/unpinned war dates admitted")
			}
		})
	}
	state := warHistoryState(t)
	setWarState(&state, "player-a", "player-b", true)
	copy, err := cloneOwnedState(state)
	if err != nil {
		t.Fatal(err)
	}
	*ownWarHistory(t, copy).StartedTurn = 0
	if *ownWarHistory(t, state).StartedTurn == 0 {
		t.Fatal("new date metadata escaped execution clone ownership")
	}
	state.Phase.Turn++
	relation := relationForPlayers(state, "player-a", "player-b")
	applyAcceptedAgreement(&state, relation, "peace")
	history := ownWarHistory(t, state)
	if len(state.Policy.Wars) != 0 || history.LastEndedTurn == nil || *history.LastEndedTurn != state.Phase.Turn {
		t.Fatal("accepted ordinary peace agreement did not end actual clock")
	}
	ended := *history.LastEndedTurn
	state.Phase.Turn++
	setWarState(&state, "player-a", "player-b", false)
	if *ownWarHistory(t, state).LastEndedTurn != ended {
		t.Fatal("repeated non-war state reset prior observed end")
	}
}
func TestWarHistorySharedHumanAndAIOrdinaryDeclarations(t *testing.T) {
	for _, controller := range []string{ControllerAI, ControllerHuman} {
		state := warHistoryState(t)
		for i := range state.Players {
			if state.Players[i].ID == "player-a" {
				state.Players[i].Controller = controller
			}
		}
		if controller == ControllerHuman {
			state.AIControl = nil
		}
		command := fixtureCommand()
		command.Type = CommandSetWar
		command.Payload = []byte(`{"target_player_id":"player-b","at_war":true}`)
		next, _, _, err := Apply(state, command, state.Rules, fixtureSources())
		if err != nil || ownWarHistory(t, next).Version != rules.OriginalWarHistoryVersion {
			t.Fatal("war date authority depends on AI controller", controller, err)
		}
	}
}
