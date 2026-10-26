package game

import (
	"github.com/DATA-DOG/go-sqlmock"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestSelectCountryPersistsIndependentLeaderName(t *testing.T) {
	db, mock := newGameSQLMock(t)
	sessions := newGameSessionStore(db)
	expectGameSessionLookup(mock, 88, 8)
	mock.ExpectBegin()
	gameRows := func() *sqlmock.Rows {
		return gameRowWithLobby(44, 7, nil, DefaultGameStatus, "Not a leader name", nil, false, false, DefaultGameStyle, defaultRulesJSON, defaultExclusionsJSON, 1, 100)
	}
	mock.ExpectQuery(regexp.QuoteMeta(gameSelectByIDForUpdate)).WithArgs(int64(44)).WillReturnRows(gameRows())
	mock.ExpectQuery(regexp.QuoteMeta(gamePlayerByAccountQuery)).WithArgs(int64(44), int64(8)).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(2))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id FROM game_players WHERE game_id = $1 AND account_id <> $2 AND lower(country) = lower($3)`)).WithArgs(int64(44), int64(8), "Greeks").WillReturnRows(sqlmock.NewRows([]string{"id"}))
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE game_players SET country = $1, updated_at = NOW() WHERE game_id = $2 AND account_id = $3`)).WithArgs("Greeks", int64(44), int64(8)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE game_players SET leader_name = $1, updated_at = NOW() WHERE game_id = $2 AND account_id = $3`)).WithArgs("Queen Zoë", int64(44), int64(8)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(regexp.QuoteMeta(gameSelectByID)).WithArgs(int64(44)).WillReturnRows(gameRows())
	now := time.Now()
	mock.ExpectQuery(regexp.QuoteMeta(gamePlayersSelectByGameID)).WithArgs(int64(44)).WillReturnRows(sqlmock.NewRows([]string{"id", "created_at", "updated_at", "game_id", "account_id", "joined_at", "country", "ping_ms", "controller_kind", "leader_name"}).AddRow(2, now, now, 44, 8, now, "Greeks", 0, "human", "Queen Zoë"))
	mock.ExpectCommit()
	request := httptest.NewRequest(http.MethodPost, "/game/select_country", strings.NewReader(`{"session_id":88,"game_id":44,"country":"Greeks","leader_name":"  Queen Zoë  "}`))
	response := httptest.NewRecorder()
	SelectGameCountryHandler(response, request, db, sessions)
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), `"leader_name":"Queen Zoë"`) {
		t.Fatal("leader name not returned in setup roster")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSelectCountryRejectsInvalidLeaderBeforeWrites(t *testing.T) {
	db, mock := newGameSQLMock(t)
	req := httptest.NewRequest(http.MethodPost, "/game/select_country", strings.NewReader(`{"session_id":88,"game_id":44,"country":"Greeks","leader_name":"bad\nname"}`))
	response := httptest.NewRecorder()
	SelectGameCountryHandler(response, req, db, newGameSessionStore(db))
	if response.Code != 400 {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
