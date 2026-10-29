package store

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestAIObservationWindowReadByteBoundAndInFlightCancellation(t *testing.T) {
	db, mock := newSQLMock(t)
	store := New(db)
	mock.ExpectQuery(regexp.QuoteMeta(selectAIObservationWindowQuery)).WillReturnRows(sqlmock.NewRows([]string{"sequence", "entries_json"}).AddRow(1, strings.Repeat("x", MaxAIObservationReadBytes+1)))
	if rows, err := store.AIObservationWindow(context.Background(), 44, "own", 1, 1, 0, -1, 1); err == nil || rows != nil {
		t.Fatal("oversized history read was partially exposed")
	}
	mock.ExpectQuery(regexp.QuoteMeta(selectAIObservationWindowQuery)).WillDelayFor(time.Second).WillReturnRows(sqlmock.NewRows([]string{"sequence", "entries_json"}))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if _, err := store.AIObservationWindow(ctx, 44, "own", 1, 1, 0, -1, 1); err == nil {
		t.Fatal("in-flight canceled database read accepted")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestAIObservationWindowIsBoundedScopedAndContextAware(t *testing.T) {
	db, mock := newSQLMock(t)
	store := New(db)
	mock.ExpectQuery(regexp.QuoteMeta(selectAIObservationWindowQuery)).WithArgs(int64(44), "account-7", int64(5), int64(9), 32, int64(5), 2, 4).WillReturnRows(sqlmock.NewRows([]string{"sequence", "revision", "event_sequence", "batch_kind", "cities_kind", "schema", "game_id", "rules_hash", "catalog_hash", "recipients_valid", "actor_count", "entries_json"}).AddRow(5, 5, "5", "object", "array", "schema", "44", "rules", "catalog", true, 3, `[]`))
	rows, err := store.AIObservationWindow(context.Background(), 44, "account-7", 5, 9, 5, 2, 3)
	if err != nil || len(rows) != 1 || rows[0].Sequence != 5 || rows[0].ActorCount != 3 {
		t.Fatalf("scoped history window=%+v %v", rows, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := store.AIObservationWindow(ctx, 44, "account-7", 5, 9, 5, 2, 3); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled history read reached database")
	}
	for _, limit := range []int{0, 129} {
		if _, err := store.AIObservationWindow(context.Background(), 44, "account-7", 5, 9, 5, 2, limit); err == nil {
			t.Fatal("unbounded/empty history query accepted")
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
