package service

import (
	"bytes"
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

// Frozen complete pre-change authority adapter; no new rule-view reuse here.
func originalControllerInputFromSnapshot(ctx context.Context, state engine.State, gameID int64, playerID string) (ai.ControllerInput, error) {
	if ctx == nil {
		return ai.ControllerInput{}, commandError(400, "private AI input requires context")
	}
	if err := ctx.Err(); err != nil {
		return ai.ControllerInput{}, err
	}
	player, ok := statePlayer(state, playerID)
	if !ok || player.Controller != engine.ControllerAI || player.Lifecycle != engine.PlayerActive {
		return ai.ControllerInput{}, commandError(403, "private AI input requires its server-controlled actor")
	}
	if state.Terminal.Ended {
		return ai.ControllerInput{}, ai.ErrTerminal
	}
	projection, err := visibility.ProjectContext(ctx, state, playerID)
	if err != nil {
		return ai.ControllerInput{}, err
	}
	input := ai.ControllerInput{Projection: projection, GameID: gameID, EventSequence: state.EventSequence, RulesHash: state.Rules.ContentHash}
	if raw := bytes.TrimSpace(state.Rules.Definitions); len(raw) > 0 && !bytes.Equal(raw, []byte("null")) {
		runtime, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
		if err != nil {
			return ai.ControllerInput{}, err
		}
		input.NativeSourceEventsVersion = runtime.NativeSourceEventsVersion
		if runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion && state.NativeSourceTurn != nil && state.NativeSourceTurn.Events != nil {
			frontier := state.NativeSourceTurn.Events
			if frontier.Current != nil && frontier.SelectedActor == playerID && frontier.Pause != engine.NativeSourcePauseAwaitOutcome {
				ref, err := engine.CurrentNativeSourceCallbackReference(state, playerID, frontier.Current.Callback)
				if err != nil {
					return ai.ControllerInput{}, err
				}
				input.SourceCallback = &ref
			}
		}
		if runtime.NativeController != nil {
			input.NativeProfile = runtime.NativeController.Version
			input.NativeProgram, err = runtime.NativeController.Program()
			if err != nil {
				return ai.ControllerInput{}, err
			}
		}
	}
	if state.AIControl != nil {
		input.Version = state.AIControl.Version
		input.CatalogHash = state.AIControl.CatalogHash
		for _, work := range state.AIControl.Players {
			if work.PlayerID == playerID {
				copy := work
				copy.Data = append([]byte(nil), work.Data...)
				input.Work = &copy
				break
			}
		}
	}
	return input, nil
}
