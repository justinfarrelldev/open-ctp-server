package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestAISettlementSiteQueryBindsActorRevisionAndOmitsHiddenWorld(t *testing.T) {
	state := replacementQueryState(t)
	svc, mock := newMockService(t)
	mock.ExpectQuery(privateReadAggregatePattern).WithArgs(int64(44)).WillReturnRows(aggregateRows(t, state))
	quotes, err := NewAIGateway(svc).SettlementSites(context.Background(), 44, "account-7", state.Revision, []string{"home", "foreign"})
	if err != nil {
		t.Fatal(err)
	}
	if quotes.Identity.GameID != 44 || quotes.Identity.PlayerID != "account-7" || quotes.Identity.RulesHash != state.Rules.ContentHash || len(quotes.Sites) != 2 || !quotes.Sites[0].Known || quotes.Sites[0].Available || quotes.Sites[1].Known {
		t.Fatal("requested observer quote leaked hidden site or lost positive city exclusion", quotes)
	}
	raw, _ := json.Marshal(quotes)
	if strings.Contains(string(raw), "FOREIGN_") {
		t.Fatal("quote leaked private world data")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
