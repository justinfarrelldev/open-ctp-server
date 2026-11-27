package service

import (
	"context"
	"sync"
	"sync/atomic"

	"github.com/jmoiron/sqlx"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/stateparts"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
)

// Shared by the HTTP service and its worker-local copies. LoadBatchForUpdate
// must confirm the same publication under the database locks; an intervening
// write, a concurrent publication or a different game can only cause a miss.
type actorPublication struct {
	publishMu sync.Mutex
	world     store.PublishedWorld
	last      atomic.Pointer[committedActorSnapshot]
}

type committedActorSnapshot struct {
	gameID      int64
	publication store.BatchPublication
	snapshot    *engine.PublishedBatchSnapshot
}

func (p *actorPublication) publish(token string, a store.Aggregate, world *stateparts.World, snapshot *engine.PublishedBatchSnapshot) {
	// Publish the bounded world and its matching graph as one writer operation.
	p.publishMu.Lock()
	defer p.publishMu.Unlock()
	handle := p.world.PublishBatch(token, a, world)
	if !handle.Retained() || snapshot == nil {
		p.last.Store(nil)
		return
	}
	p.last.Store(&committedActorSnapshot{a.GameID, handle, snapshot})
}

func (p *actorPublication) loadPassForUpdate(ctx context.Context, tx *sqlx.Tx, gameID int64) (store.Aggregate, *engine.BatchStateSnapshot, error) {
	return p.loadForUpdate(ctx, tx, gameID, p.world.LoadPassForUpdate)
}

func (p *actorPublication) loadBatchForUpdate(ctx context.Context, tx *sqlx.Tx, gameID int64) (store.Aggregate, *engine.BatchStateSnapshot, error) {
	return p.loadForUpdate(ctx, tx, gameID, p.world.LoadForUpdate)
}

func (p *actorPublication) loadForUpdate(ctx context.Context, tx *sqlx.Tx, gameID int64, cold func(context.Context, *sqlx.Tx, int64) (store.Aggregate, error)) (store.Aggregate, *engine.BatchStateSnapshot, error) {
	retained := p.last.Load()
	if retained == nil || retained.gameID != gameID {
		a, err := cold(ctx, tx, gameID)
		return a, nil, err
	}
	a, hit, err := p.world.LoadBatchForUpdate(ctx, tx, gameID, retained.publication)
	if err != nil {
		return a, nil, err
	}
	if !hit {
		p.last.CompareAndSwap(retained, nil)
		return a, nil, nil
	}
	return a, retained.snapshot.Frontier(), nil
}
