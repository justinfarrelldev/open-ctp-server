package game

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestActualNativeStartupPersistsGenuineBirthsAndRollsBackEntireOriginalTEMPTransaction(t *testing.T) {
	for _, failure := range []bool{true, false} {
		t.Run(map[bool]string{true: "late-outbox-rollback", false: "canonical-start-restart"}[failure], func(t *testing.T) {
			db := startupTEMPPostgres(t)
			pin := actualNativeStartupPin(t)
			game := &Game{ID: 771, Style: "sequential", RulesJSON: "[]", ExclusionsJSON: "[]", StartingSettlers: 1, StartingGold: 100}
			players := []GamePlayer{{ID: 7, GameID: 771, AccountID: 7, Country: "Romans"}, {ID: 8, GameID: 771, AccountID: 8, Country: "Greeks"}}
			snapshot, _ := startedWorldFixture(t, game, players)
			if failure {
				if _, err := db.Exec(`ALTER TABLE pg_temp.gameplay_event_outbox ADD CONSTRAINT reject_native_start CHECK(sequence<0)`); err != nil {
					t.Fatal(err)
				}
			}
			tx, err := db.Beginx()
			if err != nil {
				t.Fatal(err)
			}
			if err := loadStartControllersContext(context.Background(), tx, players); err != nil {
				tx.Rollback()
				t.Fatal(err)
			}
			err = persistStartedGameplayContext(context.Background(), tx, snapshot, game, players, pin, testStartGameplaySources())
			if failure {
				if err == nil || !strings.Contains(err.Error(), "outbox") {
					tx.Rollback()
					t.Fatal("actual late startup write did not fail", err)
				}
				if err := tx.Rollback(); err != nil {
					t.Fatal(err)
				}
				for _, check := range []struct {
					table string
					want  int
				}{{"account", 2}, {"game_players", 2}, {"world_snapshots", 0}, {"world_turn_states", 0}, {"gameplay_command_receipts", 0}, {"gameplay_events", 0}, {"gameplay_event_outbox", 0}} {
					var count int
					if err := db.Get(&count, `SELECT count(*) FROM pg_temp.`+check.table); err != nil || count != check.want {
						t.Fatal("failed actual native startup leaked original-Tx data", check.table, count, check.want, err)
					}
				}
				return
			}
			if err != nil {
				tx.Rollback()
				t.Fatal(err)
			}
			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
			var canonical []byte
			if err := db.Get(&canonical, `SELECT canonical_state_json::text FROM pg_temp.world_turn_states WHERE game_id=771`); err != nil {
				t.Fatal(err)
			}
			state, err := engine.DecodeCanonicalStateJSON(canonical)
			if err != nil {
				t.Fatal(err)
			}
			if state.Revision != 1 || state.EventSequence != 1 || state.Barbarians.PlayerID != "account-900" || len(state.Units) != 2 || state.AIControl.PhysicalBodyHistoryVersion != engine.AIPhysicalBodyObservationVersion {
				t.Fatal("actual native startup omitted genuine source/physical history", state.Revision, state.EventSequence, state.Barbarians, state.AIControl)
			}
			var account int64
			if err := db.Get(&account, `SELECT account_id FROM pg_temp.game_players WHERE is_barbarian`); err != nil || account != 900 {
				t.Fatal("native identity used placeholder instead of actual SAME-Tx membership", account, err)
			}
			for _, actor := range []string{"account-7", "account-8"} {
				cursor, err := engine.OwnNativeParticipantCursor(state, actor)
				if err != nil || cursor == nil || cursor.Genesis.Revision != 0 || cursor.Genesis.Sequence != 0 || cursor.Genesis.Turn != 1 || cursor.Phase != engine.NativeParticipantPhaseBegin {
					t.Fatal("startup invented source phase or late genesis", cursor, err)
				}
				baseline, err := engine.OwnNativeObserverLifecycleBaseline(state, actor)
				if err != nil || baseline == nil || len(baseline.UnitIDs) != 1 {
					t.Fatal("startup initial cohort not physical", baseline, err)
				}
			}
			hash, err := engine.GameplayArtifactHash(state, nil)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := engine.CanonicalStateJSON(state)
			if err != nil {
				t.Fatal(err)
			}
			again, err := engine.DecodeCanonicalStateJSON(raw)
			if err != nil {
				t.Fatal(err)
			}
			other, err := engine.GameplayArtifactHash(again, nil)
			if err != nil || other != hash {
				t.Fatal("actual native startup changed on canonical restart", hash, other, err)
			}
			for _, table := range []string{"gameplay_command_receipts", "gameplay_events", "gameplay_event_outbox"} {
				var count int
				if err := db.Get(&count, `SELECT count(*) FROM pg_temp.`+table); err != nil || count != 1 {
					t.Fatal("initial event did not share source startup transaction", table, count, err)
				}
			}
		})
	}
}
func TestActualNativeStartupContextCancelsBlockedManagedMembershipAfterAccountInsert(t *testing.T) {
	db := startupTEMPPostgres(t)
	pin := actualNativeStartupPin(t)
	snapshot := startingAdvanceSnapshot()
	snapshot.GameID = 771
	if _, err := db.Exec(`CREATE FUNCTION pg_temp.delay_native_membership() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.is_barbarian THEN PERFORM pg_sleep(10); END IF; RETURN NEW; END $$`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TRIGGER delay_native_membership BEFORE INSERT ON pg_temp.game_players FOR EACH ROW EXECUTE FUNCTION pg_temp.delay_native_membership()`); err != nil {
		t.Fatal(err)
	}
	var pid int
	if err := db.Get(&pid, `SELECT pg_backend_pid()`); err != nil {
		t.Fatal(err)
	}
	tx, err := db.Beginx()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	_, err = initialNativeGameplayStateInTx(ctx, tx, snapshot, "sequential", pin, []GamePlayer{{AccountID: 7, Country: "Romans"}, {AccountID: 8, Country: "Greeks", Controller: engine.ControllerAI}})
	_ = tx.Rollback()
	if err == nil || ctx.Err() != context.DeadlineExceeded || !strings.Contains(err.Error(), "membership") || !strings.Contains(strings.ToLower(err.Error()), "cancel") {
		t.Fatal("actual managed native membership SQL ignored context", err, ctx.Err())
	}
	assertCanceledStartupTEMPConnectionClosed(t, db, pid)
}
