package service

import (
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

type ownCityEventArgument struct{}

func (ownCityEventArgument) Match(value driver.Value) bool {
	raw, ok := value.([]byte)
	if !ok {
		if text, yes := value.(string); yes {
			raw = []byte(text)
		} else {
			return false
		}
	}
	var event engine.Event
	if json.Unmarshal(raw, &event) != nil || event.AIObservations == nil {
		return false
	}
	batch := event.AIObservations
	return event.Sequence == 1 && batch.Schema == engine.AIObservationVersion && batch.GameID == 44 && len(batch.Cities) == 1 && batch.Cities[0].PlayerID == "7" && batch.Cities[0].CityID == "own-city" && batch.Cities[0].Kind == engine.AICityCreated
}
func TestOwnedCityHistoryPersistsInTheSameOrdinaryEventTransaction(t *testing.T) {
	// Inspect actual SQL event bytes, then inject failure at that exact write.
	// This is sqlmock transaction evidence, not independent PostgreSQL validation.
	for _, fail := range []bool{false, true} {
		t.Run(map[bool]string{false: "commit", true: "rollback"}[fail], func(t *testing.T) {
			svc, mock := newMockService(t)
			state := privateWorkState()
			state.Tiles = []engine.Tile{{ID: "home", Terrain: engine.TerrainPlains, Open: true}}
			state.Units = []engine.Unit{{ID: "settler", OwnerID: "7", TileID: "home", Domain: engine.DomainLand, Movement: 1, Health: 10, MaxHealth: 10, Effects: []engine.Effect{{ID: "settler", Kind: engine.EffectSettler}}}}
			req := request()
			req.Type = engine.CommandFoundCity
			req.Payload = json.RawMessage(`{"unit_id":"settler","city_id":"own-city","name":"Own City"}`)
			expectAIAdmission(mock)
			mock.ExpectQuery(regexp.QuoteMeta(receiptQuery)).WillReturnError(sql.ErrNoRows)
			mock.ExpectQuery(regexp.QuoteMeta(aggregateForUpdateQuery)).WillReturnRows(aggregateRows(t, state))
			mock.ExpectExec(regexp.QuoteMeta(updateAggregateQuery)).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectExec(regexp.QuoteMeta(insertReceiptQuery)).WillReturnResult(sqlmock.NewResult(0, 1))
			event := mock.ExpectExec(regexp.QuoteMeta(insertEventQuery)).WithArgs(int64(44), int64(1), int64(1), 0, sqlmock.AnyArg(), "city.founded", ownCityEventArgument{})
			if fail {
				event.WillReturnError(errors.New("injected own-city event persistence failure"))
				mock.ExpectRollback()
			} else {
				event.WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectExec(regexp.QuoteMeta(insertOutboxQuery)).WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectExec(regexp.QuoteMeta(updateGameStatusQuery)).WithArgs("started", int64(44)).WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			}
			result, err := svc.ExecuteAICommand(context.Background(), "account-7", req)
			if fail {
				if err == nil {
					t.Fatal("failed actor-history write committed")
				}
			} else if err != nil {
				t.Fatal(err)
			} else if bytes.Contains(result.ViewerProjection, []byte(engine.AIObservationVersion)) {
				t.Fatal("private history batch escaped into viewer command result")
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
