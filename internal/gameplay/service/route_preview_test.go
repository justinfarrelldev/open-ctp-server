package service

import (
	"context"
	"database/sql/driver"
	"errors"
	"net/http"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/justinfarrelldev/open-ctp-server/internal/auth"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

type routeQueryStarted chan struct{}

func (s routeQueryStarted) Match(value driver.Value) bool {
	if value != int64(9) {
		return false
	}
	close(s)
	return true
}

func TestRoutePreviewCancellationInterruptsSnapshotMembershipRead(t *testing.T) {
	svc, mock := newMockService(t)
	started := make(routeQueryStarted)
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, controller_kind FROM game_players WHERE game_id = $1 AND account_id = $2`)).WithArgs(started, int64(9)).WillDelayFor(time.Second).
		WillReturnRows(sqlmock.NewRows([]string{"id", "controller_kind"}).AddRow(7, "human"))
	mock.ExpectRollback()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	go func() {
		select {
		case <-started:
			cancel()
		case <-ctx.Done():
		}
	}()
	query := visibility.RoutePreviewRequest{UnitID: "u", ContentHash: "rules"}
	if result, err := svc.PreviewRoute(ctx, testSession(), 9, query); result != nil || !errors.Is(err, context.Canceled) {
		t.Fatal("canceled membership query did not retire the preview", result, err)
	}
}

func TestRoutePreviewCanceledAndExpiredRequestsNeverOpenSnapshot(t *testing.T) {
	// The nil store would fail with 503 if either request reached the database.
	svc := &Service{}
	session := &auth.Session{AccountID: 7, ExpiresAt: time.Now().Add(-time.Hour)}
	query := visibility.RoutePreviewRequest{UnitID: "u", ContentHash: "rules"}
	if result, err := svc.PreviewRoute(context.Background(), session, 9, query); result != nil || StatusCode(err) != http.StatusUnauthorized {
		t.Fatal("expired route read reached snapshot", result, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	session.ExpiresAt = time.Now().Add(time.Hour)
	if result, err := svc.PreviewRoute(ctx, session, 9, query); result != nil || !errors.Is(err, context.Canceled) {
		t.Fatal("canceled route read reached snapshot", result, err)
	}
}
