package store

import (
	"context"
	"github.com/DATA-DOG/go-sqlmock"
	"regexp"
	"strings"
	"testing"
)

func TestAIRejectionWindowIsClosedIndependentFilteredFamily(t *testing.T) {
	if strings.Contains(selectAIRejectionWindowQuery, "->'cities'") || strings.Contains(selectAIRejectionWindowQuery, "->'production'") || !strings.Contains(selectAIRejectionWindowQuery, "->'rejections'") || !strings.Contains(selectAIRejectionWindowQuery, "->>'rejection_schema'") {
		t.Fatal("rejection query borrows other family facts/version")
	}
	db, mock := newSQLMock(t)
	s := New(db)
	mock.ExpectQuery(regexp.QuoteMeta(selectAIRejectionWindowQuery)).WithArgs(int64(44), "own", int64(1), int64(5), 32, int64(0), -1, 2).WillReturnRows(sqlmock.NewRows([]string{"sequence", "revision", "event_sequence", "entries_json"}).AddRow(1, 1, "1", `[]`))
	rows, err := s.AIRejectionWindow(context.Background(), 44, "own", 1, 5, 0, -1, 1)
	if err != nil || len(rows) != 1 {
		t.Fatal("bounded failure read failed", err)
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
