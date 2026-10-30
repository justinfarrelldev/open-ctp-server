package store

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestAIProductionWindowFiltersItsOwnFamilyBeforeActorNumbering(t *testing.T) {
	if strings.Contains(selectAIProductionWindowQuery, "->'cities'") || !strings.Contains(selectAIProductionWindowQuery, "->'production'") || !strings.Contains(selectAIProductionWindowQuery, "->>'production_schema'") {
		t.Fatal("production query borrowed city facts/version")
	}
	db, mock := newSQLMock(t)
	s := New(db)
	mock.ExpectQuery(regexp.QuoteMeta(selectAIProductionWindowQuery)).WithArgs(int64(44), "own", int64(1), int64(5), 32, int64(0), -1, 2).WillReturnRows(sqlmock.NewRows([]string{"sequence", "revision", "event_sequence", "entries_json"}).AddRow(1, 1, "1", `[]`))
	rows, err := s.AIProductionWindow(context.Background(), 44, "own", 1, 5, 0, -1, 1)
	if err != nil || len(rows) != 1 {
		t.Fatal("bounded production read failed", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
