package service

import (
	"bytes"
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

// AIGateway adapts the non-authoritative AI driver to the ordinary command gateway.
type AIGateway struct{ service *Service }

func NewAIGateway(service *Service) *AIGateway { return &AIGateway{service: service} }

func (g *AIGateway) Submit(ctx context.Context, submission ai.Submission) (ai.SubmissionResult, error) {
	result, err := g.service.ExecuteAICommand(ctx, submission.ActorPlayerID, CommandRequest{
		GameID:           submission.GameID,
		ExpectedRevision: submission.ExpectedRevision,
		IdempotencyKey:   submission.IdempotencyKey,
		CommandID:        submission.CommandID,
		Type:             submission.Type,
		Payload:          submission.Payload,
		AI:               submission.AI,
	})
	if err != nil {
		if StatusCode(err) == 409 && g != nil && g.service != nil && g.service.store != nil {
			if aggregate, readErr := g.service.store.ReadAggregate(submission.GameID); readErr == nil {
				if state, decodeErr := engine.DecodeCanonicalStateJSON(aggregate.CanonicalStateJSON); decodeErr == nil && state.Terminal.Ended {
					return ai.SubmissionResult{}, ai.ErrTerminal
				}
			}
		}
		return ai.SubmissionResult{}, err
	}
	return ai.SubmissionResult{Revision: result.Revision, Terminal: result.Terminal}, nil
}

// Projection returns exactly the visibility projection used by player-facing reads; canonical state
// remains inside this adapter and is never passed to the AI driver.
func (g *AIGateway) Projection(ctx context.Context, gameID int64, playerID string) ([]byte, error) {
	projection, err := g.ProjectionModel(ctx, gameID, playerID)
	if err != nil {
		return nil, err
	}
	return json.Marshal(projection)
}

// ProjectionModel avoids a JSON round trip inside this process. It uses exactly
// the same viewer projector; no canonical state or broader knowledge enters AI.
func (g *AIGateway) ProjectionModel(ctx context.Context, gameID int64, playerID string) (visibility.Projection, error) {
	state, err := g.readAIState(ctx, gameID, playerID)
	if err != nil {
		return visibility.Projection{}, err
	}
	return visibility.ProjectContext(ctx, state, playerID)
}

// ControllerInput reads projection and actor-scoped work from one revision.
// Canonical state remains exclusively inside this authority adapter.
func (g *AIGateway) ControllerInput(ctx context.Context, gameID int64, playerID string) (ai.ControllerInput, error) {
	state, err := g.readAIState(ctx, gameID, playerID)
	if err != nil {
		return ai.ControllerInput{}, err
	}
	return controllerInputFromSnapshot(ctx, state, gameID, playerID)
}

// The caller supplies the already-read or locked canonical snapshot. This helper
// performs no store access and never exposes that State to the AI chooser.
func controllerInputFromSnapshot(ctx context.Context, state engine.State, gameID int64, playerID string) (ai.ControllerInput, error) {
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

func (g *AIGateway) readAIState(ctx context.Context, gameID int64, playerID string) (engine.State, error) {
	if ctx == nil {
		return engine.State{}, commandError(400, "private AI read requires context")
	}
	if err := ctx.Err(); err != nil {
		return engine.State{}, err
	}
	if g == nil || g.service == nil || g.service.store == nil {
		return engine.State{}, ai.ErrTerminal
	}
	accountID := strings.TrimPrefix(playerID, "account-")
	if gameID < 1 || accountID == playerID {
		return engine.State{}, commandError(400, "AI actor player is invalid")
	}
	if parsed, err := strconv.ParseInt(accountID, 10, 64); err != nil || parsed < 1 {
		return engine.State{}, commandError(400, "AI actor player is invalid")
	}
	aggregate, err := g.service.store.ReadAggregateContext(ctx, gameID)
	if err != nil {
		return engine.State{}, err
	}
	state, err := engine.DecodeCanonicalStateJSON(aggregate.CanonicalStateJSON)
	if canceled := ctx.Err(); canceled != nil {
		return engine.State{}, canceled
	}
	if err != nil {
		return engine.State{}, commandError(422, "gameplay state is invalid: "+err.Error())
	}
	if state.AIControl != nil && state.AIControl.GameID != gameID {
		return engine.State{}, commandError(422, "private AI controller game identity mismatch")
	}
	return state, nil
}

// ExplorationHistory reconstructs only this AI actor's accepted movement steps.
func (g *AIGateway) ExplorationHistory(ctx context.Context, gameID int64, playerID string) ([]ai.ExplorationStep, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if g == nil || g.service == nil || g.service.store == nil {
		return nil, ai.ErrTerminal
	}
	accountID := strings.TrimPrefix(playerID, "account-")
	if accountID == playerID {
		return nil, commandError(400, "AI actor player is invalid")
	}
	account, err := strconv.ParseInt(accountID, 10, 64)
	if err != nil || account < 1 {
		return nil, commandError(400, "AI actor player is invalid")
	}
	actorPlayerID, err := g.service.store.GamePlayerID(gameID, account)
	if err != nil {
		return nil, err
	}
	stored, err := g.service.store.AIExplorationHistory(gameID, actorPlayerID)
	if err != nil {
		return nil, err
	}
	history := make([]ai.ExplorationStep, len(stored))
	for index, step := range stored {
		history[index] = ai.ExplorationStep{CommandType: step.CommandType, DestinationTileID: step.DestinationTileID, Sequence: step.Sequence}
	}
	return history, nil
}
