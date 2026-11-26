package service

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
	"testing"
)

func TestPrivateBatchReadsTypedRevisionWithoutSerializedWorld(t *testing.T) {
	s := testState()
	s.Revision = 9
	b := &aiCommandBatch{aggregate: store.Aggregate{GameID: 44, Revision: 9}, next: s}
	g := NewAIGateway(&Service{store: store.New(nil), batch: b})
	got, e := g.readAIState(context.Background(), 44, "account-7")
	if e != nil {
		t.Fatal(e)
	}
	if got.Revision != 9 {
		t.Fatal("wrong revision")
	}
	got.Players[0].ID = "changed"
	if b.next.Players[0].ID == "changed" {
		t.Fatal("borrowed authoritative state")
	}
	b.aggregate.Revision++
	if _, err := g.readAIState(context.Background(), 44, "account-7"); err == nil {
		t.Fatal("stale typed frontier")
	}
}
