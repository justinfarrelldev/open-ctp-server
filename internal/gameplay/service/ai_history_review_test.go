package service

import (
	"context"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
)

func TestActorCityHistoryParentWindowBoundAndCompletedOldFrontier(t *testing.T) {
	svc, mock := newMockService(t)
	state := cityHistoryState(t)
	state.EventSequence = 100
	state.Revision = 100
	mock.ExpectQuery(privateReadAggregatePattern).WillReturnRows(aggregateRows(t, state))
	rows := cityHistoryRows()
	for sequence := int64(1); sequence <= 32; sequence++ {
		rows.AddRow(cityHistoryRow(state, sequence, 0, `[]`)...)
	}
	mock.ExpectQuery(cityHistoryQueryPattern).WillReturnRows(rows)
	page, err := NewAIGateway(svc).CityObservationHistory(context.Background(), 44, "account-7", 100, ai.CityHistoryCursor{ActorOrdinal: -1}, 2)
	if err != nil || page.Complete || page.Next.Sequence != 32 || page.Next.ActorOrdinal != -1 || len(page.Cities) != 0 {
		t.Fatalf("bounded empty-parent advance=%+v %v", page, err)
	}
	mock.ExpectQuery(privateReadAggregatePattern).WillReturnRows(aggregateRows(t, state))
	complete, err := NewAIGateway(svc).CityObservationHistory(context.Background(), 44, "account-7", 32, page.Next, 2)
	if err != nil || !complete.Complete || complete.ThroughSequence != 32 {
		t.Fatal("fixed completed older frontier incorrectly joined future history")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
func TestActorCityHistoryStrictEntryAdmissionAndOwnOrdinals(t *testing.T) {
	valid := cityHistoryEntry(0, "own", "account-7")
	for _, test := range []struct{ name, entry string }{{"global ordinal", strings.Replace(valid, `"turn":1`, `"ordinal":7,"turn":1`, 1)}, {"missing position", strings.Replace(valid, `"position_known":true,`, "", 1)}, {"null coordinate", strings.Replace(valid, `"x":0`, `"x":null`, 1)}, {"false coordinate", strings.Replace(strings.Replace(valid, `"position_known":true`, `"position_known":false`, 1), `"x":0`, `"x":1`, 1)}, {"unknown kind", strings.Replace(valid, `"city-created"`, `"unsupported-event"`, 1)}, {"wrong own ordinal", strings.Replace(valid, `"actor_ordinal":0`, `"actor_ordinal":1`, 1)}, {"duplicate ordinal", valid + `,` + valid}} {
		t.Run(test.name, func(t *testing.T) {
			svc, mock := newMockService(t)
			state := cityHistoryState(t)
			state.EventSequence = 1
			state.Revision = 1
			mock.ExpectQuery(privateReadAggregatePattern).WillReturnRows(aggregateRows(t, state))
			mock.ExpectQuery(cityHistoryQueryPattern).WillReturnRows(cityHistoryRows().AddRow(cityHistoryRow(state, 1, 1, `[`+test.entry+`]`)...))
			result, err := NewAIGateway(svc).CityObservationHistory(context.Background(), 44, "account-7", 1, ai.CityHistoryCursor{ActorOrdinal: -1}, 2)
			if err == nil || len(result.Cities) != 0 {
				t.Fatal("malformed/history-global metadata crossed private gateway")
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
func TestActorCityHistoryInvalidRequestsNeverReadDatabase(t *testing.T) {
	for _, test := range []struct {
		through int64
		cursor  ai.CityHistoryCursor
		limit   int
	}{{0, ai.CityHistoryCursor{}, 1}, {1, ai.CityHistoryCursor{Sequence: 2, ActorOrdinal: -1}, 1}, {1, ai.CityHistoryCursor{ActorOrdinal: -2}, 1}, {1, ai.CityHistoryCursor{ActorOrdinal: -1}, 0}, {1, ai.CityHistoryCursor{ActorOrdinal: -1}, 129}} {
		svc, mock := newMockService(t)
		if _, err := NewAIGateway(svc).CityObservationHistory(context.Background(), 44, "account-7", test.through, test.cursor, test.limit); err == nil {
			t.Fatal("invalid cursor/limit accepted")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
}
