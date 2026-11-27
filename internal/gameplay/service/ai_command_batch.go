package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/jmoiron/sqlx"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/service/internal/batchowner"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/stateparts"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

// The normal submission path still authorizes, applies, projects and records
// each command. Only the transaction, locked aggregate and final write are
// shared. Never lend this service copy to asynchronous or human callers.
type aiCommandBatch struct {
	game            lockedGame
	startedRecorded bool
	actorWriter     engine.LockedActorWriter
	snapshots       engine.BatchSnapshotSequence
	tx              *sqlx.Tx
	aggregate       store.Aggregate
	publicationBase *engine.BatchStateSnapshot
	frontier        *engine.BatchStateSnapshot
	initialRead     *batchFrontierRead
	submissionRead  *batchFrontierRead
	due             []dueAIPlayer
	writes          *store.CommandBatch
	publication     *engine.PublishedBatchSnapshot
}

// Drive holds the game's FOR UPDATE lock for this transaction. Only terminal
// closeout can change its status here. Player/controller checks and receipt
// lookup remain per command, including on replay.
func (b *aiCommandBatch) commandGame(tx *sqlx.Tx, id int64) (lockedGame, error) {
	if b == nil {
		return lockGame(tx, id)
	}
	if b.tx != tx || b.aggregate.GameID != id {
		return lockedGame{}, commandError(403, "invalid AI batch scope")
	}
	if b.game.ID == id {
		return b.game, nil
	}
	game, err := lockGame(tx, id)
	if err == nil {
		b.game = game
	}
	return game, err
}

// NOW() is the transaction timestamp in PostgreSQL: all nonterminal commands
// set exactly the same two columns. Perform the first write at its original
// boundary, and never remember a failed write or share it across actors.
func (b *aiCommandBatch) recordStarted(tx *sqlx.Tx, id int64) error {
	if b != nil {
		if b.tx != tx || b.aggregate.GameID != id {
			return commandError(403, "invalid AI batch scope")
		}
		if b.startedRecorded {
			return nil
		}
	}
	_, err := tx.Exec(updateGameStatusQuery, "started", id)
	if err == nil && b != nil {
		b.startedRecorded = true
	}
	return err
}

// The deferred encoder is called only on the last accepted command, by Flush.
func (b *aiCommandBatch) publicationEncoder(s *engine.BatchStateSnapshot) func() (*stateparts.World, error) {
	return func() (*stateparts.World, error) {
		world, snapshot, err := s.PublicationWorldFrom(b.publicationBase)
		b.publication = snapshot
		return world, err
	}
}

// Each slot transfers an owned, pre-dispatch read of this exact private
// frontier. Only the synchronous built-in transaction can carry a decision.
type batchFrontierRead struct {
	admission *engine.CommandAdmissionRead
	quiescent *engine.State // projection only, never transferred to submission
	actor     string        // owner of quiescent
	decision  *engine.LockedNativeDecision
	frontier  *engine.BatchStateSnapshot
	state     engine.State
}

func (b *aiCommandBatch) takeSubmissionRead(gameID int64) (*batchFrontierRead, error) {
	read := b.submissionRead
	b.submissionRead = nil
	if gameID != b.aggregate.GameID {
		return nil, commandError(403, "invalid AI batch scope")
	}
	if read != nil && b.frontier != nil && read.frontier == b.frontier && read.admission != nil {
		if err := validateBatchAdmission(b.aggregate, *read.admission); err != nil {
			return nil, err
		}
		return read, nil
	}
	state, err := b.readFrontier(gameID, read, nil)
	if err != nil {
		return nil, err
	}
	if b.frontier == nil || read == nil || read.frontier != b.frontier {
		return &batchFrontierRead{state: state}, nil
	}
	return read, nil
}

func (b *aiCommandBatch) quiescentFor(ctx context.Context, gameID int64, actor string) *engine.State {
	if b == nil || ctx != context.Background() || b.aggregate.GameID != gameID || b.frontier == nil {
		return nil
	}
	read := b.initialRead
	if read == nil || read.actor != actor || read.frontier != b.frontier {
		return nil
	}
	return read.quiescent
}

func (b *aiCommandBatch) readOwned(gameID int64) (engine.State, error) {
	read := b.initialRead
	b.initialRead = nil
	return b.readFrontier(gameID, read, nil)
}

func (b *aiCommandBatch) readFrontier(gameID int64, original *batchFrontierRead, writer *engine.LockedActorWriter) (engine.State, error) {
	if gameID != b.aggregate.GameID {
		return engine.State{}, commandError(403, "invalid AI batch scope")
	}
	var state engine.State
	if b.frontier != nil && original != nil && original.frontier == b.frontier {
		state = original.state
	} else {
		var err error
		if writer != nil {
			state, err = writer.ReadDecisionOwned(batchowner.Locked(), b.frontier)
		} else {
			state, err = b.frontier.ReadOwned()
		}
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
	return validateBatchAdmission(a, engine.ReadCommandAdmission(state))
}
func validateBatchAdmission(a store.Aggregate, state engine.CommandAdmissionRead) error {
	if state.Revision != a.Revision || state.EventSequence != a.LastEventSequence {
		return codedError(409, "revision_conflict", "AI batch frontier changed")
	}
	if state.HasAIControl && state.GameID != a.GameID {
		return commandError(422, "private AI controller game identity mismatch")
	}
	return nil
}

type BatchedAIDriver struct {
	service *Service
	single  *ai.Driver
	observe func(ai.Submission)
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
	published := d.service.published
	aggregate, frontier, err := published.loadBatchForUpdate(ctx, tx, gameID)
	if err != nil {
		return ai.Result{}, err
	}
	if aggregate.Revision != revision {
		return ai.Result{}, codedError(409, "revision_conflict", "gameplay revision is stale")
	}
	publicationBase := frontier // nil on cold SQL admission
	if frontier == nil {
		frontier, err = engine.DecodeBatchStateSnapshot(aggregate.CanonicalStateJSON)
	}
	if err != nil {
		return ai.Result{}, err
	}
	state, err := frontier.ReadOwned()
	if err != nil {
		return ai.Result{}, err
	}
	if err := validateBatchFrontier(aggregate, state); err != nil {
		return ai.Result{}, err
	}
	if state.NativeSourceTurn == nil || state.Phase.Mode != "sequential" {
		if err := tx.Rollback(); err != nil {
			return ai.Result{}, err
		}
		return d.single.Drive(ctx, gameID, actor, revision)
	}
	batch := &aiCommandBatch{game: game, publicationBase: publicationBase, tx: tx, aggregate: aggregate, frontier: frontier, due: dueAIPlayersForState(gameID, state), writes: store.NewCommandBatch(tx, aggregate)}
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
		var step ai.Result
		var e error
		var submitted bool
		if canDecideNative(ctx, local.sources) {
			step, submitted, e = batch.decideAndSubmit(ctx, gateway, gameID, actor, config.Observe)
		}
		if !submitted && e == nil {
			step, e = driver.Drive(ctx, gameID, actor, result.Revision)
		}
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
	published.publish(token, batch.aggregate, world, batch.publication)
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

func canDecideNative(ctx context.Context, s engine.Sources) bool {
	return ctx == context.Background() && s.VerifyAIEvidence == nil && s.PrepareNativeParticipantProgress == nil && s.PrepareNativePolicyResult == nil
}

// Keep the proposed order inside the locked actor loop. The service policy
// projects each request for the actor; the outer driver need not rebuild the
// final projection and make exactly the same choice again.
func (b *aiCommandBatch) decideAndSubmit(ctx context.Context, g *AIGateway, gameID int64, actor string, observe func(ai.Submission)) (ai.Result, bool, error) {
	initial := b.initialRead
	b.initialRead = nil
	var writer *engine.LockedActorWriter
	if g.service.now == nil && canDecideNative(ctx, g.service.sources) {
		writer = &b.actorWriter
	}
	root, err := b.readFrontier(gameID, initial, writer)
	if err != nil {
		return ai.Result{}, false, err
	}
	read := &batchFrontierRead{frontier: b.frontier, state: root}
	if root.NativeSourceTurn != nil && root.Phase.Mode == "sequential" && root.AIControl != nil && root.NativeSourceTurn.Events != nil && engine.NativeSourceAIProposalRecipient(root) != actor && root.AIObservationTrace == nil && root.NativePhysicalOrderError == nil && !root.NativeSourcePreflight {
		sources := engine.WithLockedMapProjector(g.service.sources, visibility.LockedMapProjector(), ai.ChooseLockedMap)
		plan, err := b.actorWriter.DecideLockedNativeIntentWithBinding(ctx, batchowner.Locked(), b.frontier, root, actor, sources, ai.ChooseLockedNativeIntent, projectedNativePolicyForBinding)
		if err != nil {
			return ai.Result{}, false, err
		}
		read.actor, read.quiescent = actor, plan.Quiescent
		if cmd := plan.Command; cmd != nil {
			var revision int64
			if admission, ok := plan.Decision.GatewayAdmission(batchowner.Locked()); ok && g.service.now == nil {
				read.state = engine.State{}
				read.admission = &admission
				revision = admission.Revision
			} else {
				read.state, err = plan.Decision.PreCommandRoot(batchowner.Locked())
				if err != nil {
					return ai.Result{}, false, err
				}
				revision = read.state.Revision
			}
			read.decision = plan.Decision
			b.submissionRead = read
			defer func() { b.submissionRead = nil }()
			sub := ai.Submission{GameID: gameID, ExpectedRevision: revision, ActorPlayerID: actor, CommandID: cmd.ID, IdempotencyKey: cmd.IdempotencyKey, Type: cmd.Type, Payload: cmd.Payload, AI: cmd.AI}
			got, err := g.Submit(ctx, sub)
			if err != nil {
				return ai.Result{}, true, err
			}
			if observe != nil {
				observe(sub)
			}
			result := ai.Result{Commands: 1, Revision: got.Revision, Replayed: got.Replayed}
			if got.Terminal {
				return result, true, ai.ErrTerminal
			}
			return result, true, nil
		}
		// The exclusive read was transferred to the planner. Quiescence is
		// projection only; restore a separate raw read for the ordinary driver.
		read.state, err = b.frontier.ReadOwned()
		if err != nil {
			return ai.Result{}, false, err
		}
	}
	b.initialRead = read
	return ai.Result{}, false, nil
}
