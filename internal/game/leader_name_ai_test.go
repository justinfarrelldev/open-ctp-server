package game

import (
	"github.com/DATA-DOG/go-sqlmock"
	"net/http/httptest"
	"regexp"
	"testing"
)

func TestManagedAILeaderNameIsSeparateFromAccountName(t *testing.T) {
	db, mock := newGameSQLMock(t)
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(gamePlayersSelectByGameID)).WithArgs(int64(44)).WillReturnRows(sqlmock.NewRows([]string{"id"}))
	mock.ExpectQuery(regexp.QuoteMeta(insertManagedAIAccountQuery)).WithArgs("AI account", sqlmock.AnyArg()).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(9))
	mock.ExpectExec(regexp.QuoteMeta(insertManagedAIPlayerQuery)).WithArgs(int64(44), int64(9), "Greeks").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE game_players SET leader_name = $1, updated_at = NOW() WHERE game_id = $2 AND account_id = $3`)).WithArgs("Pericles", int64(44), int64(9)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	tx, err := db.Beginx()
	if err != nil {
		t.Fatal(err)
	}
	name := "Pericles"
	if err := createManagedAIPlayer(httptest.NewRecorder(), tx, AddAIArgs{GameID: 44, Name: "AI account", LeaderName: &name}, "Greeks"); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
