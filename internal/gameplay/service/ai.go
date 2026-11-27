package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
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
		if StatusCode(err) == 409 && g != nil && g.service != nil && g.service.store != nil && g.service.batch == nil {
			if aggregate, readErr := g.service.store.ReadAggregate(submission.GameID); readErr == nil {
				if state, decodeErr := engine.DecodeCanonicalStateJSON(aggregate.CanonicalStateJSON); decodeErr == nil && state.Terminal.Ended {
					return ai.SubmissionResult{}, ai.ErrTerminal
				}
			}
		}
		return ai.SubmissionResult{}, err
	}
	return ai.SubmissionResult{Revision: result.Revision, Terminal: result.Terminal, Replayed: result.Replayed}, nil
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
	// readAIState consumes initialRead and validates its original game frontier.
	// Retain only the optional projection companion, in this synchronous call.
	var quiescent *engine.State
	if g != nil && g.service != nil {
		quiescent = g.service.batch.quiescentFor(ctx, gameID, playerID)
	}
	state, err := g.readAIState(ctx, gameID, playerID)
	if err != nil {
		return ai.ControllerInput{}, err
	}
	player, known := statePlayer(state, playerID)
	if !known || player.Controller != engine.ControllerAI || player.Lifecycle != engine.PlayerActive {
		return ai.ControllerInput{}, commandError(403, "private AI input requires its server-controlled actor")
	}
	if state.Terminal.Ended {
		return ai.ControllerInput{}, ai.ErrTerminal
	}
	// This response belongs to the published sender window, not a new turn
	// for the recipient. Read the recipient's ordinary work from that state.
	answeringSourceOffer := engine.NativeSourceAIProposalRecipient(state) == playerID
	if raw := bytes.TrimSpace(state.Rules.Definitions); len(raw) > 0 && !bytes.Equal(raw, []byte("null")) {
		versions, err := rules.PinnedControllerVersions(state.Rules.Definitions, state.Rules.ContentHash)
		if err != nil {
			return ai.ControllerInput{}, err
		}
		if versions.SourceEvents == rules.NativeSourceEventsVersion && !answeringSourceOffer {
			// Bind the pre-dispatch read, never the planner's advanced trial.
			// Prepare clones state before dispatch; its output alone is projected.
			batch := g.service.batch
			var original *batchFrontierRead
			var planned engine.State
			if batch != nil {
				original = &batchFrontierRead{frontier: batch.frontier, state: state}
			}
			if quiescent != nil {
				planned = *quiescent
			} else {
				sources := nativeParticipantSources(ctx, state, g.service.sources)
				planned, _, err = engine.PrepareNativeParticipantSource(ctx, state, playerID, sources)
				if err != nil {
					return ai.ControllerInput{}, err
				}
			}
			input, err := controllerInputFromSnapshot(ctx, planned, gameID, playerID)
			if err == nil && batch != nil {
				batch.submissionRead = original
			}
			return input, err
		}
	}
	input, err := controllerInputFromSnapshot(ctx, state, gameID, playerID)
	if answeringSourceOffer && errors.Is(err, engine.ErrNativeSourceTurnCallbacksUnavailable) {
		return ai.ControllerInput{}, engineRejection(err)
	}
	return input, err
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
	return participantInputFromSnapshot(ctx, state, gameID, playerID)
}

// Only the locked engine source factory may prepare a human's shared Map
// producer. Public/private AI input retains its AI-controller guard above.
func nativeSourceInputFromSnapshot(ctx context.Context, state engine.State, gameID int64, playerID string, ref *engine.NativeSourceCallbackReference) (ai.ControllerInput, error) {
	player, known := statePlayer(state, playerID)
	if known && player.Controller == engine.ControllerAI {
		return controllerInputFromSnapshot(ctx, state, gameID, playerID)
	}
	if ctx == nil {
		return ai.ControllerInput{}, commandError(400, "native source input requires context")
	}
	if err := ctx.Err(); err != nil {
		return ai.ControllerInput{}, err
	}
	if !known || player.Controller != engine.ControllerHuman || player.Lifecycle != engine.PlayerActive || ref == nil || ref.Actor != playerID || ref.Callback != engine.NativeSourceCallbackMapAnalysis {
		return ai.ControllerInput{}, commandError(403, "human source input requires actual own Map callback")
	}
	if state.Terminal.Ended {
		return ai.ControllerInput{}, ai.ErrTerminal
	}
	if err := engine.ValidateNativeSourceCallbackReference(state, *ref, engine.NativeSourceCallbackMapAnalysis, playerID); err != nil {
		return ai.ControllerInput{}, err
	}
	return participantInputFromSnapshot(ctx, state, gameID, playerID)
}

// This internal projector performs no store read and never returns canonical
// state. Its callers enforce either private-AI or engine-owned callback scope.
func participantInputFromSnapshot(ctx context.Context, state engine.State, gameID int64, playerID string) (ai.ControllerInput, error) {
	projection, controllerRules, read, err := visibility.ProjectControllerFrontier(ctx, state, playerID)
	if err != nil {
		return ai.ControllerInput{}, err
	}
	input := ai.ControllerInput{Projection: projection, GameID: gameID, EventSequence: state.EventSequence, RulesHash: state.Rules.ContentHash}
	if raw := bytes.TrimSpace(state.Rules.Definitions); len(raw) > 0 && !bytes.Equal(raw, []byte("null")) {
		input.NativeSourceEventsVersion = controllerRules.SourceEventsVersion()
		if input.NativeSourceEventsVersion == rules.NativeSourceEventsVersion && state.NativeSourceTurn != nil && state.NativeSourceTurn.Events != nil {
			frontier := state.NativeSourceTurn.Events
			input.NativeProposalWaiting = engine.NativeSourceProposalWaiting(state, playerID)
			if frontier.Current != nil && frontier.SelectedActor == playerID && frontier.Pause != engine.NativeSourcePauseAwaitOutcome {
				if read != nil {
					if read.ReferenceError != nil {
						return ai.ControllerInput{}, read.ReferenceError
					}
					input.SourceCallback = read.Reference
				} else {
					ref, err := engine.CurrentNativeSourceCallbackReference(state, playerID, frontier.Current.Callback)
					if err != nil {
						return ai.ControllerInput{}, err
					}
					input.SourceCallback = &ref
				}
			}
		}
		input.NativeProfile, input.NativeProgram, err = controllerRules.NativeProgram()
		if err != nil {
			return ai.ControllerInput{}, err
		}
	}
	readControllerWork(&input, state, playerID)
	if input.SourceCallback != nil && input.SourceCallback.Callback == engine.NativeSourceCallbackMatchResources {
		var options engine.NativeSourceMatchOptions
		if read != nil {
			options, err = read.Options, read.OptionsError
		} else {
			options, err = engine.OwnNativeSourceMatchOptions(state, playerID)
		}
		if err != nil {
			return ai.ControllerInput{}, err
		}
		input.NativeRefuelOpportunity = options.Refuel
		input.NativeBombardOpportunity = options.Bombard
		input.NativeStrategicOpportunity = options.Strategic
		input.NativeMatchingTask = options.Task
	}
	if input.SourceCallback != nil && input.SourceCallback.Callback == engine.NativeSourceCallbackDiplomaticSelect {
		input.NativeWarDeclaration, err = engine.OwnNativeSourceWarDeclaration(ctx, state, *input.SourceCallback)
		if err != nil {
			return ai.ControllerInput{}, err
		}
	}
	if input.SourceCallback != nil && (input.SourceCallback.Callback == engine.NativeSourceCallbackNewProposal || input.SourceCallback.Callback == engine.NativeSourceCallbackRejectProposal) {
		input.NativeProposalTask, err = engine.OwnNativeSourceProposalTask(ctx, state, playerID)
		if err != nil {
			return ai.ControllerInput{}, err
		}
	}
	if input.NativeSourceEventsVersion == rules.NativeSourceEventsVersion && engine.NativeSourceAIProposalRecipient(state) == playerID {
		input.NativeProposalResponseTask, err = engine.OwnNativeSourceProposalResponseTask(ctx, state, playerID)
		if err != nil {
			return ai.ControllerInput{}, err
		}
	}
	if input.SourceCallback != nil && input.SourceCallback.Callback == engine.NativeSourceCallbackSliderSearch {
		inspector, err := engine.NewInspectorContext(ctx, state)
		if err != nil {
			return ai.ControllerInput{}, err
		}
		input.NativeEconomicSource = &preparedEconomicForecastSource{identity: input.Identity(), revision: state.Revision, turn: state.Phase.Turn, reader: inspector}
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
	if batch := g.service.batch; batch != nil {
		state, err := batch.readOwned(gameID)
		if canceled := ctx.Err(); canceled != nil {
			return engine.State{}, canceled
		}
		return state, err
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

// Only called after the factory's locked frontier/old-work checks. In
// particular, never shorten a borrowed context's observable poll sequence.
func settledNativeFiscalPolicy(ctx context.Context, state engine.State, work *engine.AIPlayerWork, request engine.NativeParticipantProgressRequest) bool {
	ref := request.SourceCallback
	if ctx != context.Background() || ref == nil || ref.Callback != engine.NativeSourceCallbackPublicWorks && ref.Callback != engine.NativeSourceCallbackScience || state.AIControl == nil || state.Terminal.Ended {
		return false
	}
	actor := request.Cursor.PlayerID
	player, known := statePlayer(state, actor)
	if !known || player.Controller != engine.ControllerAI || player.Lifecycle != engine.PlayerActive {
		return false
	}
	view, ok := visibility.ReadOwnFiscalPolicy(state, actor)
	if !ok || engine.NativeSourceAIProposalRecipient(state) == actor {
		return false
	}
	identity := ai.ControllerIdentity{GameID: state.AIControl.GameID, PlayerID: actor, RulesHash: state.Rules.ContentHash, AIHash: state.AIControl.CatalogHash}
	return ai.SettledNativeFiscalPolicy(view, identity, state.AIControl.Version, work, request)
}

func readControllerWork(input *ai.ControllerInput, state engine.State, playerID string) {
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
}
