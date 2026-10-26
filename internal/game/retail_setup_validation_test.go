package game

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

func TestInvalidRetailMapSetupReturnsClientErrorWithoutPersistingWorld(t *testing.T) {
	t.Setenv(retailRulesModeEnv, "retail")
	db, mock := newGameSQLMock(t)
	sessions := newGameSessionStore(db)
	expectGameSessionLookup(mock, 88, 7)
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(gameSelectByIDForUpdate)).WithArgs(int64(44)).WillReturnRows(gameRowWithLobby(44, 7, nil, DefaultGameStatus, "bad slider", nil, false, false, DefaultGameStyle, `["map-warm-cold:11"]`, defaultExclusionsJSON, 1, 100))
	mock.ExpectQuery(regexp.QuoteMeta(gamePlayersSelectByGameID)).WithArgs(int64(44)).WillReturnRows(gamePlayerRows(44, struct {
		id        int64
		accountID int64
		country   string
		ping      int
	}{1, 7, "Greeks", 0}))
	mock.ExpectRollback()
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/game/start_game", strings.NewReader(`{"session_id":88,"game_id":44}`))
	StartGameHandler(response, request, db, sessions)
	if response.Code != 400 {
		t.Fatalf("bad map setup status=%d body=%s", response.Code, response.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSetupRejectsUnboundedStartingUnitAllocation(t *testing.T) {
	db, mock := newGameSQLMock(t)
	sessions := newGameSessionStore(db)
	expectGameSessionLookup(mock, 88, 7)
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/game/update_starting_settlers", strings.NewReader(`{"session_id":88,"game_id":44,"starting_settlers":1000000000}`))
	UpdateGameStartingSettlersHandler(response, request, db, sessions)
	if response.Code != 400 {
		t.Fatalf("unbounded settlers status=%d body=%s", response.Code, response.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
