package events

import (
	"context"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/jmoiron/sqlx"
)

func TestTerminalProbeOnlyReadsWorldAfterKnownTerminalMetadata(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	store := NewStore(sqlx.NewDb(db, "sqlmock"))
	viewer := Viewer{GameID: 9, PlayerID: 42}
	calls := 0
	projector := ProjectorFuncs{Snapshot: func(got Viewer, raw []byte) ([]byte, error) {
		calls++
		if got != viewer || string(raw) != `{"terminal":{"ended":true},"world":"private"}` {
			t.Fatal("terminal projected incomplete/wrong-viewer world", got, string(raw))
		}
		return []byte(`{"terminal":{"ended":true},"tiles":[]}`), nil
	}}
	for _, raw := range []string{`{"terminal":{"ended":false}}`, `{"terminal":null}`} {
		mock.ExpectQuery(regexp.QuoteMeta(terminalMetadataQuery)).WithArgs(int64(9)).WillReturnRows(sqlmock.NewRows([]string{"terminal_metadata"}).AddRow(raw))
		event, ended, err := store.Terminal(context.Background(), viewer, projector)
		if err != nil || ended || event.Name != "" || calls != 0 {
			t.Fatal("active terminal check fetched/projected world", event, ended, calls, err)
		}
	}
	mock.ExpectQuery(regexp.QuoteMeta(terminalMetadataQuery)).WithArgs(int64(9)).WillReturnRows(sqlmock.NewRows([]string{"terminal_metadata"}).AddRow(`{"terminal":{"ended":true}}`))
	mock.ExpectQuery(regexp.QuoteMeta(terminalStateQuery)).WithArgs(int64(9)).WillReturnRows(sqlmock.NewRows([]string{"last_event_sequence", "canonical_state_json"}).AddRow(40, `{"terminal":{"ended":true},"world":"private"}`))
	event, ended, err := store.Terminal(context.Background(), viewer, projector)
	if err != nil || !ended || event.Name != "terminal" || event.ID != 40 || calls != 1 {
		t.Fatal("terminal did not retain full authorized payload", event, ended, calls, err)
	}
	// Metadata is never authorization or a substitute for the actual root.
	mock.ExpectQuery(regexp.QuoteMeta(terminalMetadataQuery)).WithArgs(int64(9)).WillReturnRows(sqlmock.NewRows([]string{"terminal_metadata"}).AddRow(`{"terminal":{"ended":true}}`))
	mock.ExpectQuery(regexp.QuoteMeta(terminalStateQuery)).WithArgs(int64(9)).WillReturnRows(sqlmock.NewRows([]string{"last_event_sequence", "canonical_state_json"}).AddRow(41, `{"terminal":{"ended":false}}`))
	if _, ended, err := store.Terminal(context.Background(), viewer, projector); err != nil || ended || calls != 1 {
		t.Fatal("metadata hint replaced actual terminal state", ended, calls, err)
	}
	for _, malformed := range []string{`[]`, `{"terminal":{"ended":"bad"}}`} {
		mock.ExpectQuery(regexp.QuoteMeta(terminalMetadataQuery)).WithArgs(int64(9)).WillReturnRows(sqlmock.NewRows([]string{"terminal_metadata"}).AddRow(malformed))
		if _, _, err := store.Terminal(context.Background(), viewer, projector); err == nil {
			t.Fatal("malformed terminal metadata became known-none", malformed)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
