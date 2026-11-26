package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
	"github.com/lib/pq"
)

// Count bytes on the actual client socket, including protocol overhead. These
// are not logical patch estimates, WAL bytes, or cached/uncached disk pages.
type movementWire struct{ received, sent atomic.Int64 }
type movementConn struct {
	net.Conn
	wire *movementWire
}

func (c movementConn) Read(b []byte) (int, error) {
	n, e := c.Conn.Read(b)
	c.wire.received.Add(int64(n))
	return n, e
}
func (c movementConn) Write(b []byte) (int, error) {
	n, e := c.Conn.Write(b)
	c.wire.sent.Add(int64(n))
	return n, e
}
func (w *movementWire) Dial(network, address string) (net.Conn, error) {
	return w.DialTimeout(network, address, 0)
}
func (w *movementWire) DialTimeout(network, address string, d time.Duration) (net.Conn, error) {
	c, e := net.DialTimeout(network, address, d)
	if e != nil {
		return nil, e
	}
	return movementConn{c, w}, nil
}
func openMovementDB(t *testing.T, dsn string) (*sqlx.DB, *movementWire) {
	t.Helper()
	c, e := pq.NewConnector(dsn)
	if e != nil {
		t.Fatal(e)
	}
	w := new(movementWire)
	c.Dialer(w)
	db := sqlx.NewDb(sql.OpenDB(c), "postgres")
	db.SetMaxOpenConns(1)
	var name string
	if e = db.Get(&name, `SELECT current_database()`); e != nil || name != "ctp_sparse_movement_test" {
		db.Close()
		t.Fatalf("disposable movement DB required: %q %v", name, e)
	}
	return db, w
}

func seedMovementWorld(t *testing.T, db *sqlx.DB) int64 {
	t.Helper()
	pin, e := rules.ServerOwnedSyntheticRuleset()
	if e != nil {
		t.Fatal(e)
	}
	s := testState()
	s.Rules = engine.RulesPin{Version: pin.CompatibilityVersion, ContentHash: pin.ContentHash, Definitions: pin.CanonicalJSON}
	s.Players[0].Controller = engine.ControllerAI
	s.Nations = []engine.Nation{{ID: "nation-a"}}
	s.Topology = &topology.Grid{Shape: topology.Flat, Width: 70, Height: 140}
	for y := 0; y < 140; y++ {
		for x := 0; x < 70; x++ {
			tile := engine.Tile{ID: fmt.Sprintf("%d,%d", x, y), X: x, Y: y, Terrain: engine.TerrainPlains, Open: true}
			if x == 2 && y == 10 {
				tile.Ruin = &engine.Ruin{Profile: engine.VillageRuinProfile, ValueRoll: 5000}
			}
			s.Tiles = append(s.Tiles, tile)
		}
	}
	for _, y := range []int{10, 50} {
		s.Units = append(s.Units, engine.Unit{ID: fmt.Sprint("walker", y), OwnerID: "7", TileID: fmt.Sprintf("0,%d", y), Domain: engine.DomainLand, Movement: 5, MaxMovement: 5, VisibilityRange: 2})
	}
	body, e := engine.CanonicalStateJSON(s)
	if e != nil {
		t.Fatal(e)
	}
	db.MustExec(`INSERT INTO account(id,name,info,location,email) VALUES(9,'movement','','','movement@example.test');
 INSERT INTO games(id,name,status,style,rules_json,exclusions_json,starting_settlers,starting_gold,map_size) VALUES(44,'movement','started','standard_ctp2','[]','{}',1,100,'huge');
 INSERT INTO game_players(id,game_id,account_id,country,ping_ms,controller_kind) VALUES(7,44,9,'Movement',0,'ai')`)
	db.MustExec(`INSERT INTO world_snapshots(game_id,game_status,generator_version,style,rules_json,exclusions_json,starting_settlers,starting_gold,map_size,climate,player_order_json,spawns_json,tiles_json,ruleset_canonical_json,ruleset_content_hash,ruleset_version) VALUES(44,'started','fixture','standard_ctp2','[]','{}',1,100,'huge','temperate','[7]','[]','[]',$1,$2,$3)`, string(pin.CanonicalJSON), pin.ContentHash, pin.CompatibilityVersion)
	db.MustExec(`INSERT INTO world_turn_states(game_id,turn_number,current_player_index,active_player_order_json,recalculation_count,rng_state,ratings_json,pollution_json,last_recalculated_at,state_schema_version,revision,last_event_sequence,canonical_state_json) VALUES(44,1,0,'[7]',0,'1','{}','{}',now(),1,0,0,$1)`, string(body))
	db.MustExec(`ANALYZE gameplay_state_parts`)
	return int64(len(body))
}

type movementStats struct{ Reads, Inserts, Updates, Deletes, Heads int64 }

func partStats(t *testing.T, tx *sqlx.Tx) movementStats {
	t.Helper()
	var s movementStats
	if e := tx.Get(&s, `SELECT p.seq_tup_read+p.idx_tup_fetch AS reads,p.n_tup_ins AS inserts,p.n_tup_upd AS updates,p.n_tup_del AS deletes,h.n_tup_upd AS heads
        FROM pg_stat_xact_user_tables p, pg_stat_xact_user_tables h
        WHERE p.relid='public.gameplay_state_parts'::regclass AND h.relid='public.world_turn_heads'::regclass`); e != nil {
		t.Fatal(e)
	}
	return s
}

func moveRequest(revision int64, x, y int) CommandRequest {
	key := fmt.Sprintf("move-%d-%d", x, y)
	return CommandRequest{GameID: 44, ExpectedRevision: revision, CommandID: key, IdempotencyKey: key, Type: engine.CommandMoveUnit, Payload: []byte(fmt.Sprintf(`{"unit_id":"walker%d","path":["%d,%d"]}`, y, x, y))}
}

// Real service authorization, engine application, per-command evidence and
// store flush. Select two deterministic moves instead of running AI planning.
func TestLockedAIMovementPostgres(t *testing.T) {
	dsn := os.Getenv("CTP_SPARSE_MOVEMENT_DSN")
	if dsn == "" {
		t.Skip("run supabase/tests/task2/run_isolated_postgres.sh --sparse-ai-movement")
	}
	db, w := openMovementDB(t, dsn)
	defer db.Close()
	worldBytes := seedMovementWorld(t, db)
	ctx := context.Background()
	var published store.PublishedWorld
	var retained store.BatchPublication
	var snapshot *engine.PublishedBatchSnapshot
	svc := New(store.New(db), engine.Sources{Clock: fixedClock{time.Unix(100, 0)}, IDs: &fixedIDs{}, RNG: fixedRNG{}})
	batch := func(x int, stale bool) store.Aggregate {
		t.Helper()
		tx, e := svc.store.BeginCommand()
		if e != nil {
			t.Fatal(e)
		}
		defer tx.Rollback()
		before := partStats(t, tx)
		startRead, startSent := w.received.Load(), w.sent.Load()
		if _, e = lockGame(tx, 44); e != nil {
			t.Fatal(e)
		}
		a, hit, e := published.LoadBatchForUpdate(ctx, tx, 44, retained)
		if e != nil {
			t.Fatal(e)
		}
		base := a.Revision
		if hit != (x == 2) {
			t.Fatalf("unexpected typed hit %v at x=%d", hit, x)
		}
		var frontier *engine.BatchStateSnapshot
		if hit {
			frontier = snapshot.Frontier()
		} else {
			frontier, e = engine.DecodeBatchStateSnapshot(a.CanonicalStateJSON)
		}
		if e != nil {
			t.Fatal(e)
		}
		local := *svc
		local.batch = &aiCommandBatch{tx: tx, aggregate: a, frontier: frontier, writes: store.NewCommandBatch(tx, a)}
		for i, y := range []int{10, 50} {
			if _, e = local.ExecuteAICommand(ctx, "account-9", moveRequest(base+int64(i), x, y)); e != nil {
				t.Fatal(e)
			}
		}
		if stale { // Stage a valid advance inside the lock, invalidating Flush's SQL predecessor.
			tx.MustExec(`UPDATE world_turn_heads SET batch_base_revision=$1,revision=$2,last_event_sequence=$3 WHERE game_id=44`, base, local.batch.aggregate.Revision, local.batch.aggregate.LastEventSequence)
			if _, e = local.batch.writes.Flush(ctx); !errors.Is(e, store.ErrStaleRevision) {
				t.Fatalf("stale CAS: %v", e)
			}
			return a
		}
		flushStart := w.sent.Load()
		started := time.Now()
		body, e := local.batch.writes.Flush(ctx)
		t.Logf("x=%d final frontier encoding + diff + PostgreSQL flush: %s", x, time.Since(started))
		if e != nil {
			t.Fatal(e)
		}
		flushSent := w.sent.Load() - flushStart
		token, e := store.LockedWorldToken(ctx, tx, 44)
		if e != nil {
			t.Fatal(e)
		}
		received, sent := w.received.Load()-startRead, w.sent.Load()-startSent
		checkMovementIO(t, tx, before, x, received, sent, flushSent, worldBytes)
		after := local.batch.aggregate
		after.CanonicalStateJSON = body.Bytes()
		if e = tx.Commit(); e != nil {
			t.Fatal(e)
		}
		retained = published.PublishBatch(token, after, body)
		snapshot = local.batch.publication
		// Reconstruct against ordinary canonical encoding of the typed engine
		// result, independent of the batch encoder and the SQL patch codec.
		owned, e := local.batch.readOwned(44)
		if e != nil {
			t.Fatal(e)
		}
		after.CanonicalStateJSON, e = engine.CanonicalStateJSON(owned)
		if e != nil {
			t.Fatal(e)
		}
		return after
	}
	first := batch(1, false)
	batch(2, true)
	checkMovementRestart(t, db, first, 1)
	final := batch(2, false)
	restarted, _ := openMovementDB(t, dsn)
	defer restarted.Close()
	checkMovementRestart(t, restarted, final, 2)
	replay, e := New(store.New(restarted), engine.Sources{}).ExecuteAICommand(ctx, "account-9", moveRequest(3, 2, 50))
	if e != nil || !replay.Replayed || replay.Revision != 4 {
		t.Fatalf("restart replay: %+v %v", replay, e)
	}
	checkMovementRestart(t, restarted, final, 2)
	// A restored same-head world has a new token even if the restored part
	// values are identical. A delayed publisher must not revive its graph.
	db.MustExec(`UPDATE gameplay_world_tokens SET token=token WHERE game_id=44`)
	tx, err := db.Beginx()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := lockGame(tx, 44); err != nil {
		t.Fatal(err)
	}
	restored, hit, err := published.LoadBatchForUpdate(ctx, tx, 44, retained)
	if err != nil || hit || restored.Revision != final.Revision || len(restored.CanonicalStateJSON) == 0 {
		t.Fatalf("stale typed restore: hit=%v err=%v", hit, err)
	}

}

// Sample counters before inspection queries: even a reconstruction returning a
// single scalar visits the normalized heap and must fail the warm read bound.
func checkMovementIO(t *testing.T, tx *sqlx.Tx, before movementStats, x int, received, sent, flushSent, worldBytes int64) {
	t.Helper()
	stats := partStats(t, tx)
	stats.Reads -= before.Reads
	stats.Inserts -= before.Inserts
	stats.Updates -= before.Updates
	stats.Deletes -= before.Deletes
	stats.Heads -= before.Heads
	t.Logf("x=%d part tuples %+v; protocol received=%d sent=%d (flush sent=%d), full document=%d", x, stats, received, sent, flushSent, worldBytes)
	if x == 1 && (stats.Reads < 9800 || received < worldBytes) {
		t.Fatal("cold read positive control invisible")
	}
	if x == 2 && (stats.Reads > 500 || received >= worldBytes/2) {
		t.Fatal("warm path did whole-world work")
	}
	if stats.Updates+stats.Inserts > 300 || stats.Deletes != 0 || stats.Heads != 1 || sent >= worldBytes/2 || flushSent >= worldBytes/2 {
		t.Fatal("nonsparse physical writes")
	}
	var changes []struct {
		Section     string
		Rows, Bytes int
	}
	if e := tx.Select(&changes, `SELECT section,count(*) AS rows,sum(pg_column_size(p)) AS bytes FROM gameplay_state_parts p WHERE xmin=pg_current_xact_id()::text::xid GROUP BY section ORDER BY section`); e != nil {
		t.Fatal(e)
	}
	var tiles, units, fog, total int
	for _, r := range changes {
		total += r.Rows
		switch r.Section {
		case "tiles":
			tiles = r.Rows
		case "units":
			units = r.Rows
		case "fog":
			fog = r.Rows
		}
	}
	t.Logf("new part tuple images: %+v", changes)
	if units != 2 || fog == 0 || tiles != x-1 || int64(total) != stats.Updates+stats.Inserts {
		t.Fatal("wrong physical write set")
	}
}

func checkMovementRestart(t *testing.T, db *sqlx.DB, want store.Aggregate, x int) {
	t.Helper()
	a, e := store.New(db).ReadAggregate(44)
	if e != nil {
		t.Fatal(e)
	}
	var same bool
	if e = db.Get(&same, `SELECT $1::jsonb=$2::jsonb`, string(a.CanonicalStateJSON), string(want.CanonicalStateJSON)); e != nil || !same || a.Revision != want.Revision || a.LastEventSequence != want.LastEventSequence {
		t.Fatalf("reconstructed frontier mismatch: %v", e)
	}
	s, e := engine.DecodeCanonicalStateJSON(a.CanonicalStateJSON)
	if e != nil {
		t.Fatal(e)
	}
	if s.EventSequence != int64(2*x) || len(s.Fog) == 0 || len(s.Notifications) != x-1 || s.Nations[0].Gold != (x-1)*225 {
		t.Fatal("fog/ruin effect missing")
	}
	for i, y := range []int{10, 50} {
		revealed := false
		for _, observation := range s.Fog {
			if observation.PlayerID == "7" && observation.TileID == fmt.Sprintf("%d,%d", x+2, y) {
				revealed = true
				break
			}
		}
		if !revealed || s.Units[i].TileID != fmt.Sprintf("%d,%d", x, y) {
			t.Fatal("move missing")
		}
	}
	if x == 2 && (s.Notifications[0].TileID != "2,10" || s.Notifications[0].Kind != "ruin.explored") {
		t.Fatal("missing ruin entry notification")
	}
	for _, r := range []struct {
		table string
		rows  int64
	}{{"gameplay_command_receipts", a.Revision}, {"gameplay_events", a.LastEventSequence}, {"gameplay_event_outbox", a.LastEventSequence}, {"gameplay_ai_exploration_history", a.Revision}} {
		var n, b int64
		if e = db.QueryRowx(`SELECT count(*),coalesce(sum(pg_column_size(p)),0) FROM `+r.table+` p WHERE game_id=44`).Scan(&n, &b); e != nil || n != r.rows {
			t.Fatalf("%s rows=%d want=%d %v", r.table, n, r.rows, e)
		}
		t.Logf("committed %s rows=%d tuple-image bytes=%d", r.table, n, b)
	}
}
