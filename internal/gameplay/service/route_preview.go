package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/justinfarrelldev/open-ctp-server/internal/auth"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

// PreviewRoute is a bounded read, NOT ExecuteCommand: no receipt/idempotency key,
// event/RNG/ID source, AI scheduling, work-CAS or source factory is consumed.
// Membership and canonical aggregate are read in one read-only MVCC snapshot.
func (s *Service) PreviewRoute(ctx context.Context, session *auth.Session, gameID int64, request visibility.RoutePreviewRequest) (preview *visibility.UnitRoutePreview, resultErr error) {
	if ctx == nil {
		return nil, commandError(http.StatusBadRequest, "route read requires context")
	}
	defer func() {
		// SQL drivers may surface their own cancellation errors. No partial
		// result or driver error should outlive this canceled read.
		if err := ctx.Err(); err != nil {
			preview, resultErr = nil, err
		}
	}()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if session == nil || session.IsExpired() {
		return nil, commandError(http.StatusUnauthorized, "authenticated session required")
	}
	if gameID <= 0 || request.ExpectedRevision < 0 || request.UnitID == "" || len(request.UnitID) > 512 || request.ContentHash == "" {
		return nil, commandError(http.StatusBadRequest, "invalid route observation request")
	}
	if s == nil || s.store == nil {
		return nil, commandError(http.StatusServiceUnavailable, "route observation unavailable")
	}
	tx, err := s.store.BeginSnapshotRead(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var member lockedPlayer
	err = tx.GetContext(ctx, &member, `SELECT id, controller_kind FROM game_players WHERE game_id = $1 AND account_id = $2`, gameID, session.AccountID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, commandError(http.StatusForbidden, "game membership required")
	}
	if err != nil {
		return nil, err
	}
	if member.ControllerKind != engine.ControllerHuman {
		return nil, commandError(http.StatusForbidden, "human route observation unavailable")
	}
	aggregate, err := store.ReadAggregateInSnapshot(ctx, tx, gameID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, commandError(http.StatusNotFound, "gameplay state unavailable")
	}
	if err != nil {
		return nil, err
	}
	// The authorized aggregate bytes are now owned by this request. Release the
	// database snapshot before decoding and searching the map.
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	if aggregate.Revision != request.ExpectedRevision || aggregate.Ruleset.ContentHash != request.ContentHash {
		return nil, codedError(http.StatusConflict, "revision_conflict", "route observation revision/rules changed")
	}
	state, err := engine.DecodeCanonicalStateJSON(aggregate.CanonicalStateJSON)
	if err != nil {
		return nil, commandError(http.StatusUnprocessableEntity, "gameplay state unavailable")
	}
	if state.Revision != aggregate.Revision || state.EventSequence != aggregate.LastEventSequence ||
		state.Rules.ContentHash != aggregate.Ruleset.ContentHash || state.Rules.Version != aggregate.Ruleset.Version {
		return nil, codedError(http.StatusConflict, "revision_conflict", "route observation snapshot changed")
	}
	if state.AIControl != nil && state.AIControl.GameID != gameID {
		return nil, commandError(http.StatusUnprocessableEntity, "gameplay identity unavailable")
	}
	actor := fmt.Sprintf("account-%d", session.AccountID)
	if _, known := statePlayer(state, actor); !known {
		actor = strconv.FormatInt(member.ID, 10)
	}
	player, known := statePlayer(state, actor)
	if !known || player.Controller != engine.ControllerHuman || player.Lifecycle != engine.PlayerActive {
		return nil, commandError(http.StatusForbidden, "route viewer unavailable")
	}
	nav, err := visibility.ProjectRouteNavigation(ctx, state, actor)
	if err != nil {
		return nil, err
	}
	result, err := visibility.PreviewMovementRouteForController(ctx, nav, request, player.Controller)
	if err != nil {
		if canceled := ctx.Err(); canceled != nil {
			return nil, canceled
		}
		if errors.Is(err, visibility.ErrStaleRoutePreview) {
			return nil, codedError(http.StatusConflict, "revision_conflict", "route observation changed")
		}
		return nil, commandError(http.StatusUnprocessableEntity, "route observation unavailable")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return result, nil
}
