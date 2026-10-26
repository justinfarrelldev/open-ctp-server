package game

import (
	"github.com/DATA-DOG/go-sqlmock"
	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"regexp"
	"testing"
)

func TestBarbarianActorProvisioningIsTransactionalAndOutsideEmpireRoster(t *testing.T) {
	db, mock := newGameSQLMock(t)
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(insertManagedAIAccountQuery)).WithArgs("Barbarians", "barbarians-game-44@open-ctp.local").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(99))
	mock.ExpectExec(regexp.QuoteMeta(insertBarbarianActorQuery)).WithArgs(int64(44), int64(99)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	tx, err := db.Beginx()
	if err != nil {
		t.Fatal(err)
	}
	original := ctp2rng.New(1)
	state := engine.State{Phase: engine.PhaseState{Turn: 1}, RetailRNG: &original}
	risk := rules.RuntimeRisk{MaxHutBarbarians: 3}
	if err := provisionBarbarians(tx, 44, &state, &rules.RuntimeRules{Risk: &risk}); err != nil {
		t.Fatal(err)
	}
	if state.Barbarians == nil || state.Barbarians.PlayerID != "account-99" {
		t.Fatal("neutral actor metadata not persisted")
	}
	if len(state.Players) != 0 || len(state.Phase.ActivePlayerOrder) != 0 {
		t.Fatal("empty neutral actor was added to empire turns")
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
