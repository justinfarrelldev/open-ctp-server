package events

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/jmoiron/sqlx"
)

func TestTerminalHintReadErrorsAndMissingRowsNeverProject(t *testing.T) {
	for _, stage := range []string{"metadata", "complete"} {
		for _, failure := range []error{sql.ErrNoRows, context.Canceled} {
			t.Run(stage+"/"+failure.Error(), func(t *testing.T) {
				db, mock, err := sqlmock.New()
				if err != nil {
					t.Fatal(err)
				}
				defer db.Close()
				store := NewStore(sqlx.NewDb(db, "sqlmock"))
				viewer := Viewer{GameID: 9, PlayerID: 42, AccountID: 73}
				if stage == "complete" {
					mock.ExpectQuery(regexp.QuoteMeta(terminalMetadataQuery)).WithArgs(int64(9)).WillReturnRows(sqlmock.NewRows([]string{"terminal_metadata"}).AddRow(`{"terminal":{"ended":true}}`))
				}
				query := terminalMetadataQuery
				if stage == "complete" {
					query = terminalStateQuery
				}
				mock.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(int64(9)).WillReturnError(failure)
				calls := 0
				event, ended, err := store.Terminal(context.Background(), viewer, ProjectorFuncs{Snapshot: func(Viewer, []byte) ([]byte, error) { calls++; return nil, errors.New("must not project") }})
				if ended || calls != 0 || event.Name != "" {
					t.Fatal("read error/missing row authorized a terminal payload", event, ended, calls)
				}
				if failure == sql.ErrNoRows {
					if err != nil {
						t.Fatal(err)
					}
				} else if !errors.Is(err, failure) {
					t.Fatal("error cause lost", err)
				}
				if err := mock.ExpectationsWereMet(); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestRevisionReadFailureAndProjectionFailureDoNotAdvanceDelivery(t *testing.T) {
	for _, stage := range []string{"read", "project"} {
		t.Run(stage, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			store := NewStore(sqlx.NewDb(db, "sqlmock"))
			viewer := Viewer{GameID: 9, PlayerID: 42, AccountID: 73}
			previous := int64(7)
			failure := errors.New("read/projection refused")
			expectation := mock.ExpectQuery(regexp.QuoteMeta(snapshotAfterRevisionQuery)).WithArgs(int64(9), int64(7))
			if stage == "read" {
				expectation.WillReturnError(failure)
			} else {
				expectation.WillReturnRows(sqlmock.NewRows([]string{"revision", "last_event_sequence", "canonical_state_json"}).AddRow(8, 30, "actual world"))
			}
			calls := 0
			items, revision, err := store.resyncRevision(context.Background(), viewer, ProjectorFuncs{Snapshot: func(got Viewer, raw []byte) ([]byte, error) {
				calls++
				if got != viewer || string(raw) != "actual world" {
					t.Fatal("viewer/root binding changed")
				}
				return nil, failure
			}}, &previous)
			if !errors.Is(err, failure) || len(items) != 0 || revision != 0 || previous != 7 {
				t.Fatal("failure advanced connection revision or emitted payload", items, revision, previous, err)
			}
			if stage == "read" && calls != 0 || stage == "project" && calls != 1 {
				t.Fatal("wrong projection work", stage, calls)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
