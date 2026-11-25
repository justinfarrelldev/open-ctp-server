package gameplayhttp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/justinfarrelldev/open-ctp-server/internal/auth"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/service"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
	_ "github.com/lib/pq"
)

const routePreviewGameID = 771

type routeSQLClock struct{}

func (routeSQLClock) Now() time.Time { return time.Unix(100, 0).UTC() }

type routeSQLIDs struct{ calls int }

func (i *routeSQLIDs) Next() string { i.calls++; return fmt.Sprint("route-event-", i.calls) }

type routeSQLRNG struct{ calls int }

func (r *routeSQLRNG) Next(_ string, current uint64) (uint64, uint64) {
	r.calls++
	return current + 1, 0
}

func routeSQLTables(t *testing.T, db *sqlx.DB, state engine.State) {
	t.Helper()
	for _, ddl := range []string{
		`CREATE TEMP TABLE games(id BIGINT PRIMARY KEY,status TEXT,owner_account_id BIGINT,updated_at TIMESTAMPTZ)`,
		`CREATE TEMP TABLE game_players(id BIGINT PRIMARY KEY,game_id BIGINT,account_id BIGINT,controller_kind TEXT)`,
		`CREATE TEMP TABLE world_snapshots(game_id BIGINT PRIMARY KEY,ruleset_canonical_json JSONB,ruleset_content_hash TEXT,ruleset_version TEXT)`,
		`CREATE TEMP TABLE world_turn_states(game_id BIGINT PRIMARY KEY,state_schema_version INT,revision BIGINT,last_event_sequence BIGINT,canonical_state_json JSONB,updated_at TIMESTAMPTZ)`,
		`CREATE TEMP TABLE gameplay_command_receipts(game_id BIGINT,actor_player_id BIGINT,idempotency_key TEXT,payload_sha256 TEXT,result_json JSONB,resulting_revision BIGINT,resulting_event_sequence BIGINT,PRIMARY KEY(game_id,actor_player_id,idempotency_key))`,
		`CREATE TEMP TABLE gameplay_events(game_id BIGINT,sequence BIGINT,revision BIGINT,ordinal INT,event_id TEXT,event_type TEXT,payload_json JSONB,PRIMARY KEY(game_id,sequence))`,
		`CREATE TEMP TABLE gameplay_event_outbox(game_id BIGINT,sequence BIGINT)`,
	} {
		if _, err := db.Exec(ddl); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO games VALUES($1,'started',7,NOW())`, routePreviewGameID); err != nil {
		t.Fatal(err)
	}
	for _, p := range state.Players {
		id, err := strconv.Atoi(strings.TrimPrefix(p.ID, "account-"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO game_players VALUES($1,$2,$1,'human')`, id, routePreviewGameID); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := engine.CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO world_snapshots VALUES($1,$2::jsonb,$3,$4)`, routePreviewGameID, string(state.Rules.Definitions), state.Rules.ContentHash, state.Rules.Version); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO world_turn_states VALUES($1,$2,$3,$4,$5::jsonb,NOW())`, routePreviewGameID, state.SchemaVersion, state.Revision, state.EventSequence, string(raw)); err != nil {
		t.Fatal(err)
	}
}

func routeSQLRead(t *testing.T, db *sqlx.DB) engine.State {
	t.Helper()
	aggregate, err := store.New(db).ReadAggregate(routePreviewGameID)
	if err != nil {
		t.Fatal(err)
	}
	state, err := engine.DecodeCanonicalStateJSON(aggregate.CanonicalStateJSON)
	if err != nil {
		t.Fatal(err)
	}
	if state.Revision != aggregate.Revision || state.EventSequence != aggregate.LastEventSequence {
		t.Fatal("SQL counters diverged from authority")
	}
	return state
}

func routeSQLDigest(t *testing.T, db *sqlx.DB) string {
	t.Helper()
	var rows []string
	for _, table := range []string{"games", "game_players", "world_snapshots", "world_turn_states", "gameplay_command_receipts", "gameplay_events", "gameplay_event_outbox"} {
		var raw string
		if err := db.Get(&raw, `SELECT COALESCE(jsonb_agg(to_jsonb(x))::text,'null') FROM(SELECT * FROM pg_temp.`+table+` ORDER BY 1,2) x`); err != nil {
			t.Fatal(err)
		}
		rows = append(rows, raw)
	}
	return strings.Join(rows, "\n")
}

// Rebuild the handler/service/store on every request. Only SQL state survives.
func routeSQLCall(t *testing.T, db *sqlx.DB, sources engine.Sources, route string, fields map[string]any) (int, []byte) {
	t.Helper()
	body, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	svc := service.New(store.New(db), sources)
	svc.ObserveCommand = nil
	h := &Handler{executor: svc, authenticate: func(_ http.ResponseWriter, _ *http.Request, req request) (*auth.Session, error) {
		if req.SessionID == nil {
			return nil, fmt.Errorf("missing session")
		}
		return &auth.Session{ID: *req.SessionID, AccountID: int(*req.SessionID), ExpiresAt: time.Now().Add(time.Hour)}, nil
	}}
	response := httptest.NewRecorder()
	h.ServeHTTP(response, httptest.NewRequest(http.MethodPost, fmt.Sprintf("/game/%d/%s", routePreviewGameID, route), bytes.NewReader(body)))
	return response.Code, response.Body.Bytes()
}

func routeSQLCommand(t *testing.T, db *sqlx.DB, sources engine.Sources, actor int, route string, revision int64, key string, payload json.RawMessage) (int, []byte) {
	t.Helper()
	fields := map[string]any{}
	if err := json.Unmarshal(payload, &fields); err != nil {
		t.Fatal(err)
	}
	fields["session_id"] = actor
	fields["expected_revision"] = revision
	fields["idempotency_key"] = key
	fields["command_id"] = key
	return routeSQLCall(t, db, sources, route, fields)
}
