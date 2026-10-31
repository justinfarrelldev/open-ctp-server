package game

import (
	"context"
	"os"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	_ "github.com/lib/pq"
)

func TestActualNativeStartupManagedNeutralUsesOriginalTransactionAndRollsBack(t *testing.T) {
	dsn := os.Getenv("CTP_AI_HISTORY_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("select TEMP-only PostgreSQL history connection")
	}
	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	// Connection-local shadow tables only. Never create/drop/truncate live tables.
	db.MustExec(`CREATE TEMP TABLE account (id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,name TEXT NOT NULL,info TEXT,location TEXT,email TEXT,experience_level INT)`)
	db.MustExec(`CREATE TEMP TABLE game_players (game_id BIGINT NOT NULL,account_id BIGINT NOT NULL,country TEXT,controller_kind TEXT,is_barbarian BOOLEAN,PRIMARY KEY(game_id,account_id))`)
	pin := actualNativeStartupPin(t)
	snapshot := startingAdvanceSnapshot()
	snapshot.GameID = 771
	players := []GamePlayer{{AccountID: 7, Country: "missing-source-civilization"}, {AccountID: 8, Country: "Greeks", Controller: engine.ControllerAI}}
	tx, err := db.Beginx()
	if err != nil {
		t.Fatal(err)
	}
	_, err = initialNativeGameplayStateInTx(context.Background(), tx, snapshot, "sequential", pin, players)
	if err == nil {
		tx.Rollback()
		t.Fatal("invalid native source civilization produced a game")
	}
	var accounts, members int
	if err := tx.Get(&accounts, `SELECT count(*) FROM pg_temp.account`); err != nil {
		t.Fatal(err)
	}
	if err := tx.Get(&members, `SELECT count(*) FROM pg_temp.game_players`); err != nil {
		t.Fatal(err)
	}
	if accounts != 1 || members != 1 {
		t.Fatal("native constructor did not provision source0 before actual player construction in original transaction", accounts, members)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&accounts, `SELECT count(*) FROM pg_temp.account`); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&members, `SELECT count(*) FROM pg_temp.game_players`); err != nil {
		t.Fatal(err)
	}
	if accounts != 0 || members != 0 {
		t.Fatal("failed native construction leaked account/membership outside transaction", accounts, members)
	}

	tx, err = db.Beginx()
	if err != nil {
		t.Fatal(err)
	}
	invalid := pin
	invalid.ContentHash = "not-a-valid-pin"
	if _, err := initialNativeGameplayStateInTx(context.Background(), tx, snapshot, "sequential", invalid, players); err == nil {
		tx.Rollback()
		t.Fatal("invalid native pin admitted before managed account")
	}
	if err := tx.Get(&accounts, `SELECT count(*) FROM pg_temp.account`); err != nil {
		t.Fatal(err)
	}
	if accounts != 0 {
		t.Fatal("unvalidated source profile allocated managed accounts")
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
}
