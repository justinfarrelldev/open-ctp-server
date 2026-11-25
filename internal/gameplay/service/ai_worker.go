package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	gameplayai "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	gameplaystore "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
)

const defaultAIWorkerDriveBudget = 32

type startedAggregateFinder interface {
	FindStartedGameplayAggregates() ([]gameplaystore.StartedAggregate, error)
}

type aiTurnDriver interface {
	Drive(context.Context, int64, string, int64) (gameplayai.Result, error)
}

type dueAIPlayer struct {
	GameID   int64
	Revision int64
	PlayerID string
}

// AIWorker drives server-controlled AI players in started games through the ordinary AI driver.
type AIWorker struct {
	store       startedAggregateFinder
	driver      aiTurnDriver
	MaxDrives   int
	AfterCommit func(context.Context) error
	queue       aiWakeQueue
	rejections  aiRejectionDiagnostics
}

func NewAIWorker(store startedAggregateFinder, driver aiTurnDriver) *AIWorker {
	return &AIWorker{store: store, driver: driver, MaxDrives: defaultAIWorkerDriveBudget, queue: newAIWakeQueue()}
}

func (w *AIWorker) RunOnce(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if w == nil || w.store == nil || w.driver == nil {
		return fmt.Errorf("gameplay AI worker is not configured")
	}
	budget := w.MaxDrives
	if budget < 1 {
		budget = defaultAIWorkerDriveBudget
	}
	// A fresh scheduling read can retry a changed revision. An unchanged rejected
	// actor is attempted at most once in this bounded run, without submitting a
	// synthetic pass or starving other due games behind it.
	rejected := make(map[dueAIPlayer]bool)
	for drive := 0; drive < budget; drive++ {
		due, err := w.findDuePlayers(ctx)
		if err != nil {
			return err
		}
		if len(due) == 0 {
			return nil
		}
		index := 0
		for index < len(due) && rejected[due[index]] {
			index++
		}
		if index == len(due) {
			return nil
		}
		candidate := due[index]
		result, err := w.driver.Drive(ctx, candidate.GameID, candidate.PlayerID, candidate.Revision)
		if result.Commands > 0 {
			// Re-read this game's durable scheduling state for its next player.
			// FIFO hints let other committed games make progress between drives.
			if _, ok := w.store.(targetedAggregateFinder); ok {
				w.Notify(candidate.GameID)
			}
		}
		if result.Commands > 0 && w.AfterCommit != nil {
			if dispatchErr := w.AfterCommit(ctx); dispatchErr != nil {
				return fmt.Errorf("dispatching AI gameplay events for game %d player %q: %w", candidate.GameID, candidate.PlayerID, dispatchErr)
			}
		}
		if errors.Is(err, gameplayai.ErrTerminal) {
			return nil
		}
		if err != nil {
			if harmlessAIDriveError(err) {
				rejected[candidate] = true
				w.recordRejectedChoice(candidate, StatusCode(err))
				continue
			}
			return fmt.Errorf("driving AI for game %d player %q: %w", candidate.GameID, candidate.PlayerID, err)
		}
	}
	return nil
}

func (w *AIWorker) findDuePlayers(ctx context.Context) ([]dueAIPlayer, error) {
	if targeted, ok := w.store.(targetedAggregateFinder); ok {
		for gameID := w.takePending(); gameID > 0; gameID = w.takePending() {
			aggregate, err := targeted.FindGameplaySchedulingAggregate(gameID)
			if err != nil {
				return nil, err
			}
			if aggregate.GameID == 0 {
				continue
			} // removed/ended between notification and read
			due, err := w.diplomaticSchedulingPlayers(ctx, aggregate)
			if err != nil {
				return nil, err
			}
			if len(due) > 0 {
				return due, nil
			}
			// A completed human turn needs no scan of unrelated worlds.
			if !w.queue.hasPending() {
				return nil, nil
			}
		}
	}
	aggregates, err := w.store.FindStartedGameplayAggregates()
	if err != nil {
		return nil, err
	}
	due := make([]dueAIPlayer, 0)
	for _, aggregate := range aggregates {
		players, err := w.diplomaticSchedulingPlayers(ctx, aggregate)
		if err != nil {
			return nil, err
		}
		due = append(due, players...)
	}
	return due, nil
}

// A missing scalar in an older pending save is recovered from that one
// revision, never by transferring private event graphs in durable discovery.
func (w *AIWorker) diplomaticSchedulingPlayers(ctx context.Context, aggregate gameplaystore.StartedAggregate) ([]dueAIPlayer, error) {
	var state engine.State
	if err := json.Unmarshal(aggregate.CanonicalStateJSON, &state); err != nil {
		return nil, fmt.Errorf("decoding scheduling state for game %d: %w", aggregate.GameID, err)
	}
	applySchedulingHints(&state, aggregate)
	hint := aggregate.DiplomaticReplyActor
	if hint == "" && aggregate.RecoverDiplomaticReply {
		if reader, ok := w.store.(interface {
			ReadAggregateContext(context.Context, int64) (gameplaystore.Aggregate, error)
		}); ok {
			full, err := reader.ReadAggregateContext(ctx, aggregate.GameID)
			if err != nil {
				return nil, err
			}
			if full.Revision != aggregate.Revision {
				return nil, nil
			}
			world, err := engine.DecodeCanonicalStateJSON(full.CanonicalStateJSON)
			if err != nil {
				return nil, err
			}
			hint = engine.NativeDiplomaticReplyActor(world)
		}
	}
	if hint != "" {
		return dueAIPlayersForDiplomaticHint(aggregate.GameID, state, hint), nil
	}
	return dueAIPlayersForState(aggregate.GameID, state), nil
}

// These discovery-only fields never enter canonical restore or command admission.
func applySchedulingHints(state *engine.State, a gameplaystore.StartedAggregate) {
	state.Revision = a.Revision
	if state.NativeSourceTurn == nil && a.NativeSelectedActor != "" {
		state.NativeSourceTurn = &engine.NativeSourceTurnState{Events: &engine.NativeSourceEventFrontier{SelectedActor: a.NativeSelectedActor}}
	}
}

func dueAIPlayersForDiplomaticHint(gameID int64, state engine.State, actor string) []dueAIPlayer {
	if gameID < 1 || state.Terminal.Ended || !activeAIPlayers(state)[actor] {
		return nil
	}
	return []dueAIPlayer{{GameID: gameID, Revision: state.Revision, PlayerID: actor}}
}

func dueAIPlayersForState(gameID int64, state engine.State) []dueAIPlayer {
	if actor := engine.NativeDiplomaticReplyActor(state); actor != "" {
		return dueAIPlayersForDiplomaticHint(gameID, state, actor)
	}
	if gameID < 1 || state.Terminal.Ended {
		return nil
	}
	activeAI := activeAIPlayers(state)
	if len(activeAI) == 0 {
		return nil
	}
	if actor, handled := engine.NativePlanningAIWorkerActor(state); handled {
		if !activeAI[actor] {
			return nil
		}
		return []dueAIPlayer{{GameID: gameID, Revision: state.Revision, PlayerID: actor}}
	}
	if state.Phase.ResolutionLocked {
		return nil
	}
	mode := state.Phase.Mode
	if mode == "sequential" || mode == "long_turn" {
		return dueActiveAI(gameID, state, activeAI)
	}
	if mode == "hybrid" && policyStage(state) == "conflict" {
		return dueActiveAI(gameID, state, activeAI)
	}
	if mode == "simultaneous" || mode == "hybrid" {
		if policyStage(state) != "planning" {
			return nil
		}
		closed := policyClosedPlayers(state)
		return duePlanningAI(gameID, state, activeAI, closed)
	}
	return nil
}

func dueActiveAI(gameID int64, state engine.State, activeAI map[string]bool) []dueAIPlayer {
	if state.Phase.ActivePlayerIndex < 0 || state.Phase.ActivePlayerIndex >= len(state.Phase.ActivePlayerOrder) {
		return nil
	}
	playerID := state.Phase.ActivePlayerOrder[state.Phase.ActivePlayerIndex]
	if !activeAI[playerID] {
		return nil
	}
	return []dueAIPlayer{{GameID: gameID, Revision: state.Revision, PlayerID: playerID}}
}

func duePlanningAI(gameID int64, state engine.State, activeAI map[string]bool, closed map[string]bool) []dueAIPlayer {
	due := make([]dueAIPlayer, 0, len(activeAI))
	for _, playerID := range state.Phase.ActivePlayerOrder {
		if activeAI[playerID] && !closed[playerID] {
			due = append(due, dueAIPlayer{GameID: gameID, Revision: state.Revision, PlayerID: playerID})
		}
	}
	return due
}

func activeAIPlayers(state engine.State) map[string]bool {
	result := make(map[string]bool)
	for _, player := range state.Players {
		if player.Lifecycle == engine.PlayerActive && player.Controller == engine.ControllerAI {
			result[player.ID] = true
		}
	}
	return result
}

func policyStage(state engine.State) string {
	if state.Policy.Stage == "" {
		return "planning"
	}
	return state.Policy.Stage
}

func policyClosedPlayers(state engine.State) map[string]bool {
	closed := make(map[string]bool, len(state.Policy.EarlyEnds))
	for _, playerID := range state.Policy.EarlyEnds {
		closed[playerID] = true
	}
	return closed
}

func harmlessAIDriveError(err error) bool {
	switch StatusCode(err) {
	case 403, 409, 422:
		return true
	default:
		return false
	}
}
