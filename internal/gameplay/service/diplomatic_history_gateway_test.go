package service

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"testing"
)

func TestDiplomaticHistoryGatewaySameSnapshotBaselineEvenAtEmptyFrontier(t *testing.T) {
	for _, known := range []bool{false, true} {
		svc, mock := newMockService(t)
		state := controllerInputState(t)
		if known {
			state.AIControl.DiplomaticHistoryVersion = engine.AIDiplomaticObservationVersion
		}
		mock.ExpectQuery(privateReadAggregatePattern).WithArgs(int64(44)).WillReturnRows(aggregateRows(t, state))
		page, err := NewAIGateway(svc).DiplomaticObservationHistory(context.Background(), 44, "account-7", 0, ai.DiplomaticHistoryCursor{ActorOrdinal: -1}, 128)
		if known && (err != nil || !page.Complete) || !known && err == nil {
			t.Fatal("same-snapshot baseline admission", known, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
}
