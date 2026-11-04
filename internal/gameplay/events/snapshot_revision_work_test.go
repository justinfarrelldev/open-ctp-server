package events

import (
	"context"
	"encoding/json"
	"reflect"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/jmoiron/sqlx"
)

func TestSnapshotRevisionWakeDoesNotReadOrProjectUnchangedWorld(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	store := NewStore(sqlx.NewDb(db, "sqlmock"))
	previous := int64(7)
	calls := 0
	projector := ProjectorFuncs{Snapshot: func(v Viewer, raw []byte) ([]byte, error) {
		calls++
		if v.GameID != 9 || v.PlayerID != 42 || string(raw) != "private-world" {
			t.Fatal("wrong preparation boundary", v, string(raw))
		}
		return []byte(`{"revision":8,"tiles":[]}`), nil
	}}
	mock.ExpectQuery(regexp.QuoteMeta(snapshotAfterRevisionQuery)).WithArgs(int64(9), int64(7)).WillReturnRows(sqlmock.NewRows([]string{"revision", "last_event_sequence", "canonical_state_json"}).AddRow(7, 30, nil))
	items, revision, err := store.resyncRevision(context.Background(), Viewer{GameID: 9, PlayerID: 42}, projector, &previous)
	if err != nil || revision != 7 || len(items) != 0 || calls != 0 {
		t.Fatal("unchanged wake rebuilt/emitted", revision, items, calls, err)
	}
	// A revision may change without a changed event cursor: cursor alone MUST NOT
	// suppress a required snapshot. Every changed response remains complete.
	mock.ExpectQuery(regexp.QuoteMeta(snapshotAfterRevisionQuery)).WithArgs(int64(9), int64(7)).WillReturnRows(sqlmock.NewRows([]string{"revision", "last_event_sequence", "canonical_state_json"}).AddRow(8, 30, "private-world"))
	items, revision, err = store.resyncRevision(context.Background(), Viewer{GameID: 9, PlayerID: 42}, projector, &previous)
	if err != nil || revision != 8 || len(items) != 1 || calls != 1 {
		t.Fatal("changed revision not projected", revision, items, calls, err)
	}
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(items[0].Data, &payload); err != nil {
		t.Fatal(err)
	}
	if items[0].ID != 30 || items[0].Name != "resync" || !reflect.DeepEqual(payload["snapshot"], json.RawMessage(`{"revision":8,"tiles":[]}`)) {
		t.Fatal("full snapshot contract changed", items)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
