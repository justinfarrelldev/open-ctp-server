package memorysql

import (
	"database/sql"
	"encoding/json"
	"reflect"
	"testing"
)

func TestRevisionConditionalSnapshotSQLKeepsNullWorldAndMissingRows(t *testing.T) {
	db, telemetry, err := Open(t.Name())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	seedGameplayAggregate(t, db, 9)
	const query = `SELECT revision, last_event_sequence, CASE WHEN revision <> $2 THEN canonical_state_json ELSE NULL END AS canonical_state_json FROM world_turn_states WHERE game_id = $1 AND state_schema_version = 1`
	for _, previous := range []int64{1, 0} {
		var revision, cursor int64
		var raw []byte
		if err := db.QueryRow(query, int64(9), previous).Scan(&revision, &cursor, &raw); err != nil {
			t.Fatal(err)
		}
		if revision != 1 || cursor != 1 {
			t.Fatal("metadata changed", revision, cursor)
		}
		if previous == 1 && raw != nil || previous == 0 && string(raw) != `{"revision":1}` {
			t.Fatal("conditional world semantics changed", previous, string(raw))
		}
	}
	var revision, cursor int64
	var raw []byte
	if err := db.QueryRow(query, int64(99), int64(1)).Scan(&revision, &cursor, &raw); err != sql.ErrNoRows {
		t.Fatal("missing world fabricated", err)
	}
	if telemetry.Unknown != nil {
		t.Fatal("new snapshot query not implemented", telemetry.Unknown)
	}
}
func TestTerminalMetadataSQLHelperRetainsLegacyFallbackAndOmitsWorld(t *testing.T) {
	for _, raw := range []string{`{"terminal":{"ended":false},"world":"hidden"}`, `{"world":"hidden"}`, `null`, `[]`, `"invalid-root"`, `{"Terminal":{"ended":true},"world":"hidden"}`, `{"Terminal":false,"terminal":{"ended":false}}`} {
		got, err := terminalMetadata(raw)
		if err != nil {
			t.Fatal(err)
		}
		var wantRoot map[string]json.RawMessage
		decodeErr := json.Unmarshal([]byte(raw), &wantRoot)
		fallback := decodeErr != nil || wantRoot == nil
		if wantRoot != nil {
			_, alias := wantRoot["Terminal"]
			fallback = fallback || alias
		}
		if fallback {
			if !reflect.DeepEqual(got, raw) {
				t.Fatal("legacy fallback changed", raw, got)
			}
		} else {
			var actual map[string]json.RawMessage
			if err := json.Unmarshal(got.([]byte), &actual); err != nil {
				t.Fatal(err)
			}
			if len(actual) != 1 || actual["terminal"] == nil {
				t.Fatal("metadata lost terminal or kept world", raw, string(got.([]byte)))
			}
		}
	}
}
