// Package turnlatency measures the playable server boundary, not an individual
// command, worker wakeup, or AI projection. Run via task2's --huge-seven mode.
package turnlatency

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime/pprof"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
	serverruntime "github.com/justinfarrelldev/open-ctp-server/internal/runtime"
	_ "github.com/lib/pq"
)

const turnBudget = 500 * time.Millisecond

type roundSample struct {
	elapsed                       time.Duration
	revision                      int64
	receipts, turn, cells, cities int
	actor, selected, hash         string
	participants                  []int64
}

var expected = []struct {
	revision int64
	hash     string
}{
	{44, "9618e93a033891be3cf15a866414e60c9dc0c6b0dd27b09f5e66e68276e1ac6f"},
	{76, "d4ca0d0f8ddce2f8c26b42230ec262210d6bb1a1d70f69765fc0ccf44865f4a4"},
	{108, "e9ada96ba5eeeef3a1453fa873d24b996d52c9a0433c52f3f3f757d4e0c703ca"},
}

func (s roundSample) check(round int) error {
	want := expected[round-1]
	if s.hash != want.hash || s.revision != want.revision || int64(s.receipts) != s.revision ||
		s.turn != round+1 || s.cells != 9800 || s.cities != 7 || s.actor != "account-7" || s.selected != s.actor ||
		!slices.Equal(s.participants, []int64{8, 9, 10, 11, 12, 13, 14, 900}) {
		return fmt.Errorf("round %d handoff mismatch: %+v", round, s)
	}
	if s.elapsed >= turnBudget {
		return fmt.Errorf("round %d took %s; required <500ms", round, s.elapsed)
	}
	return nil
}

type clock struct{}

func (clock) Now() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }

type ids int

func (i *ids) Next() string { (*i)++; return fmt.Sprintf("manual-%d", *i) }

type rng struct{}

func (rng) Next(_ string, s uint64) (uint64, uint64) {
	s += 0x9e3779b97f4a7c15
	v := s
	v = (v ^ (v >> 30)) * 0xbf58476d1ce4e5b9
	v = (v ^ (v >> 27)) * 0x94d049bb133111eb
	return s, v ^ (v >> 31)
}

func TestHugeSevenPlayableRounds(t *testing.T) {
	port := os.Getenv("CTP_HUGE_SEVEN_TEST_PORT")
	if port == "" {
		t.Skip("requires supabase/tests/task2/run_isolated_postgres.sh --huge-seven")
	}
	n, err := strconv.Atoi(port)
	if err != nil || n <= 1024 || n == 5432 || n == 54322 || n > 65535 {
		t.Fatal("expected disposable container port")
	}
	db, err := sqlx.Connect("postgres", fmt.Sprintf("host=127.0.0.1 port=%d user=postgres dbname=ctp_huge_seven_test sslmode=disable", n))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	seedWorld(t, db)
	rt := serverruntime.New(db, serverruntime.Config{
		StartSeed: func() (int64, error) { return 991337, nil },
		Sources:   engine.Sources{Clock: clock{}, IDs: new(ids), RNG: rng{}},
	})
	srv := httptest.NewServer(rt.Handler)
	defer srv.Close()
	post := func(path, body string) {
		t.Helper()
		resp, err := srv.Client().Post(srv.URL+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			msg, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
			t.Fatalf("%s: %d %s", path, resp.StatusCode, msg)
		}
		if _, err := io.Copy(io.Discard, resp.Body); err != nil {
			t.Fatal(err)
		}
	}
	post("/game/start_game", `{"game_id":771,"session_id":55}`)
	st := store.New(db)
	for i := range expected {
		before, err := st.ReadAggregate(771)
		if err != nil {
			t.Fatal(err)
		}
		payload := fmt.Sprintf(`{"session_id":55,"expected_revision":%d,"idempotency_key":"p%d","command_id":"p%d"}`, before.Revision, before.Revision-1, before.Revision-1)
		stopProfile := profileRound(t, i+1)
		start := time.Now()
		post("/game/771/pass", payload)
		if err := rt.AIWorker.RunOnce(context.Background()); err != nil {
			t.Fatal(err)
		}
		elapsed := time.Since(start)
		stopProfile()
		after, err := st.ReadAggregate(771)
		if err != nil {
			t.Fatal(err)
		}
		s, err := engine.DecodeCanonicalStateJSON(after.CanonicalStateJSON)
		if err != nil {
			t.Fatal(err)
		}
		if s.Terminal.Ended || s.NativeSourceTurn == nil || s.NativeSourceTurn.Events == nil {
			t.Fatal("no playable source frontier")
		}
		sample := roundSample{
			elapsed: elapsed, revision: after.Revision, turn: s.Phase.Turn,
			cells: len(s.Tiles), cities: len(s.Cities), actor: s.Phase.ActivePlayerOrder[s.Phase.ActivePlayerIndex],
			selected: s.NativeSourceTurn.Events.SelectedActor, hash: fmt.Sprintf("%x", sha256.Sum256(after.CanonicalStateJSON)),
		}
		if err := db.Get(&sample.receipts, `select count(*) from gameplay_command_receipts where game_id=771`); err != nil {
			t.Fatal(err)
		}
		if err := db.Select(&sample.participants, `SELECT DISTINCT p.account_id FROM gameplay_command_receipts r
 JOIN game_players p ON p.id=r.actor_player_id AND p.game_id=r.game_id
 WHERE r.game_id=771 AND resulting_revision>$1 AND p.account_id<>7 ORDER BY p.account_id`, before.Revision); err != nil {
			t.Fatal(err)
		}
		t.Logf("round %d: %+v", i+1, sample)
		if err := sample.check(i + 1); err != nil {
			t.Error(err)
		}
	}
}

// Optional profiling is outside the clock boundaries. Setup and verification
// do not appear in the CPU profile. Cleanup also stops profiling on Fatal.
func profileRound(t *testing.T, round int) func() {
	t.Helper()
	dir := os.Getenv("CTP_HUGE_SEVEN_PROFILE_DIR")
	if dir == "" {
		return func() {}
	}
	if !filepath.IsAbs(dir) {
		t.Fatal("CTP_HUGE_SEVEN_PROFILE_DIR must be an absolute directory")
	}
	path := filepath.Join(dir, fmt.Sprintf("round-%d.pprof", round))
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if err := pprof.StartCPUProfile(f); err != nil {
		f.Close()
		t.Fatal(err)
	}
	stop := func() {
		if f == nil {
			return
		}
		pprof.StopCPUProfile()
		if err := f.Close(); err != nil {
			t.Error(err)
		}
		f = nil
	}
	t.Cleanup(stop)
	return stop
}

func seedWorld(t *testing.T, db *sqlx.DB) {
	t.Helper()
	var empty bool
	if err := db.Get(&empty, `select current_database()='ctp_huge_seven_test' and not exists(select from games) and not exists(select from account)`); err != nil || !empty {
		t.Fatal("requires fresh isolated Huge test database", err)
	}
	_, err := db.Exec(`INSERT INTO account(id,name,info,location,email) SELECT n+6,name,'','','player-'||n||'@example.test' FROM unnest(ARRAY['Human','AI','AI2','AI3','AI4','AI5','AI6','AI7']) WITH ORDINALITY AS p(name,n);
ALTER TABLE account ALTER COLUMN id RESTART WITH 900;
INSERT INTO sessions(id,account_id,expires_at) VALUES(55,7,now()+interval '8 hours');
INSERT INTO games(id,owner_account_id,name,style,rules_json,exclusions_json,status,starting_settlers,starting_gold,map_size,climate,wetness,map_shape) VALUES(771,7,'Huge timing','sequential','[]','[]','setup',1,100,'huge','temperate',50,'earth');
INSERT INTO game_players(id,game_id,account_id,country,controller_kind) SELECT ord+6,771,ord+6,country,case when ord=1 then 'human' else 'ai' end FROM unnest(ARRAY['Romans','Greeks','French','English','Germans','Egyptians','Indians','Chinese']) WITH ORDINALITY AS p(country,ord);`)
	if err != nil {
		t.Fatal(err)
	}
}
