package service

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"

	"github.com/jmoiron/sqlx"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
)

// The normal submission path still authorizes, applies, projects and records
// each command. Only the transaction, locked aggregate and final write are
// shared. Never lend this service copy to asynchronous or human callers.
type aiCommandBatch struct {
	tx             *sqlx.Tx
	aggregate      store.Aggregate
	frontier       *engine.BatchStateSnapshot
	initialRead    *batchFrontierRead
	submissionRead *batchFrontierRead
	due            []dueAIPlayer
	writes         *store.CommandBatch
}

// Each slot transfers an owned, pre-dispatch read of this exact private
// frontier. The submission slot may also carry an opaque prefix hint; only
// Apply, after old-work CAS and complete input comparison, may use that hint.
type batchFrontierRead struct {
	prefix   *engine.NativeCommandPrefix
	frontier *engine.BatchStateSnapshot
	state    engine.State
}

func (b *aiCommandBatch) takeSubmissionRead(gameID int64) (engine.State, *engine.NativeCommandPrefix, error) {
	read := b.submissionRead
	b.submissionRead = nil
	state, err := b.readFrontier(gameID, read)
	if err != nil || b.frontier == nil || read == nil || read.frontier != b.frontier {
		return state, nil, err
	}
	return state, read.prefix, nil
}

func (b *aiCommandBatch) readOwned(gameID int64) (engine.State, error) {
	read := b.initialRead
	b.initialRead = nil
	return b.readFrontier(gameID, read)
}

func (b *aiCommandBatch) readFrontier(gameID int64, original *batchFrontierRead) (engine.State, error) {
	if gameID != b.aggregate.GameID {
		return engine.State{}, commandError(403, "invalid AI batch scope")
	}
	var state engine.State
	if b.frontier != nil && original != nil && original.frontier == b.frontier {
		state = original.state
	} else {
		var err error
		state, err = b.frontier.ReadOwned()
		if err != nil {
			return engine.State{}, err
		}
	}
	if err := validateBatchFrontier(b.aggregate, state); err != nil {
		return engine.State{}, err
	}
	return state, nil
}

func validateBatchFrontier(a store.Aggregate, state engine.State) error {
	if state.Revision != a.Revision || state.EventSequence != a.LastEventSequence {
		return codedError(409, "revision_conflict", "AI batch frontier changed")
	}
	if state.AIControl != nil && state.AIControl.GameID != a.GameID {
		return commandError(422, "private AI controller game identity mismatch")
	}
	return nil
}

type BatchedAIDriver struct {
	lastDecode atomic.Pointer[committedBatchHint]
	service    *Service
	single     *ai.Driver
	observe    func(ai.Submission)
}

type committedBatchHint struct {
	gameID, revision int64
	hint             *engine.BatchDecodeHint
}

// Cheap scope filters, not a trust decision: Decode always compares the
// complete wire representation with the locked aggregate before reusing it.
func (d *BatchedAIDriver) decodeHintFor(a store.Aggregate) *engine.BatchDecodeHint {
	p := d.lastDecode.Load()
	if p != nil && p.gameID == a.GameID && p.revision == a.Revision {
		return p.hint
	}
	return nil
}

// Keep at most one game's typed graph across calls, and only after commit.
// As in PublishedWorld, cap retention by represented wire size; this is not
// an estimate of the exact heap size of the parsed world.
func (d *BatchedAIDriver) retainDecodeHint(a store.Aggregate, s *engine.BatchStateSnapshot, size int) {
	if size <= 0 || size > 64<<20 {
		d.lastDecode.Store(nil)
		return
	}
	d.lastDecode.Store(&committedBatchHint{a.GameID, a.Revision, s.DecodeHint()})
}

func NewBatchedAIDriver(service *Service, single *ai.Driver, observe func(ai.Submission)) *BatchedAIDriver {
	return &BatchedAIDriver{service: service, single: single, observe: observe}
}
func (d *BatchedAIDriver) Drive(ctx context.Context, gameID int64, actor string, revision int64) (ai.Result, error) {
	if err := ctx.Err(); err != nil {
		return ai.Result{}, err
	}
	tx, err := d.service.store.BeginCommand()
	if err != nil {
		return ai.Result{}, err
	}
	defer tx.Rollback()
	// Acquire locks in the same order as ordinary submissions. Game lock
	// serializes controller changes as well as simultaneous worker attempts.
	game, err := lockGame(tx, gameID)
	if err != nil {
		return ai.Result{}, err
	}
	if game.Status != "started" {
		return ai.Result{}, ai.ErrTerminal
	}
	aggregate, err := d.service.published.LoadForUpdate(ctx, tx, gameID)
	if err != nil {
		return ai.Result{}, err
	}
	if aggregate.Revision != revision {
		return ai.Result{}, codedError(409, "revision_conflict", "gameplay revision is stale")
	}
	frontier, err := d.decodeHintFor(aggregate).Decode(aggregate.CanonicalStateJSON)
	if err != nil {
		return ai.Result{}, err
	}
	state, err := frontier.ReadOwned()
	if err != nil {
		return ai.Result{}, err
	}
	if state.NativeSourceTurn == nil || state.Phase.Mode != "sequential" {
		if err := tx.Rollback(); err != nil {
			return ai.Result{}, err
		}
		return d.single.Drive(ctx, gameID, actor, revision)
	}
	batch := &aiCommandBatch{tx: tx, aggregate: aggregate, frontier: frontier, due: dueAIPlayersForState(gameID, state), writes: store.NewCommandBatch(tx, aggregate)}
	// Mode selection and dueAIPlayersForState only inspect the owned read.
	// Give it to the first controller read rather than copying the world again.
	batch.initialRead = &batchFrontierRead{frontier: frontier, state: state}
	local := *d.service
	local.batch = batch
	local.AfterCommit = nil
	var timings []CommandTiming
	if local.ObserveCommand != nil {
		local.ObserveCommand = func(m CommandTiming) { timings = append(timings, m) }
	}
	gateway := NewAIGateway(&local)
	var observations []ai.Submission
	config := ai.Config{ActionBudget: 1, CloseoutAfterAction: true}
	if d.observe != nil {
		config.Observe = func(s ai.Submission) { observations = append(observations, s) }
	}
	driver := ai.NewDriver(gateway, gateway, config)
	result := ai.Result{Revision: revision}
	var terminal bool
	// Yield on player handoff (including human diplomatic initiative), game
	// end, replay, or the bound so one country cannot monopolize the worker.
	for result.Commands < 8 {
		due := batch.due
		if len(due) != 1 || due[0].PlayerID != actor {
			break
		}
		step, e := driver.Drive(ctx, gameID, actor, result.Revision)
		terminal = errors.Is(e, ai.ErrTerminal)
		if e != nil && !terminal {
			// A late rejected command must not permanently withhold an earlier
			// valid one. Discard the speculative prefix, then let the ordinary
			// driver re-admit exactly one command from current durable state.
			if result.Commands > 0 && ctx.Err() == nil {
				if err := tx.Rollback(); err != nil {
					return ai.Result{}, err
				}
				return d.single.Drive(ctx, gameID, actor, revision)
			}
			return ai.Result{}, e
		}
		if step.Replayed || step.Commands == 0 {
			break
		}
		if step.Revision != result.Revision+1 || batch.aggregate.Revision != step.Revision {
			return ai.Result{}, fmt.Errorf("batched AI lost command frontier")
		}
		result.Commands += step.Commands
		result.Revision = step.Revision
		if terminal {
			break
		}
	}
	if result.Commands == 0 {
		if terminal {
			return result, ai.ErrTerminal
		}
		return result, nil
	}
	world, err := batch.writes.Flush(ctx)
	if err != nil {
		return ai.Result{}, err
	}
	token, err := store.LockedWorldToken(ctx, tx, gameID)
	if err != nil {
		return ai.Result{}, err
	}
	if err := tx.Commit(); err != nil {
		return ai.Result{}, err
	}
	d.service.published.Publish(token, gameID, world)
	if world != nil {
		d.retainDecodeHint(batch.aggregate, batch.frontier, world.Size())
	} else {
		d.lastDecode.Store(nil)
	}
	if d.service.AfterCommit != nil {
		d.service.AfterCommit(gameID)
	}
	for _, m := range timings {
		d.service.ObserveCommand(m)
	}
	for _, s := range observations {
		d.observe(s)
	}
	if terminal {
		return result, ai.ErrTerminal
	}
	return result, nil
}
