package engine

import (
	"encoding/json"
	"testing"
)

func TestSourceQueueTailEditsDoNotTransferPaidHeadAndFundedBeginRecordsRemainder(t *testing.T) {
	s, r := productionQueueProgressFixture(t)
	s.Nations[0].Gold = 1000
	s.Cities[0].Queue = append(s.Cities[0].Queue, ProductionItem{ID: "UNIT_CATAMARAN", EntryID: "tail-boat", Kind: ProductionUnit, Cost: 225})
	s = ownerProductionApply(t, s, "player-a", "real-payment", CommandRushBuy, json.RawMessage(`{"city_id":"home"}`))
	paid := s.Cities[0].PaidRush
	if paid == nil || paid.ProductionCost != 160 || s.Cities[0].StoredProduction != 75 {
		t.Fatal("ordinary payment did not preserve unmaterialized exact front", paid)
	}
	gold := s.Nations[0].Gold
	if err := editProduction(&s, "player-a", EditProductionPayload{CityID: "home", Entries: []QueueSelection{{EntryID: "retained-warrior"}, {EntryID: "tail-boat"}, {ItemID: "BUILDING"}}}, r); err != nil {
		t.Fatal("paid front blocked legal tail append", err)
	}
	if s.Cities[0].PaidRush != paid || s.Cities[0].StoredProduction != 75 || s.Nations[0].Gold != gold {
		t.Fatal("tail edit changed payment/progress/wallet")
	}
	tail := s.Cities[0].Queue[2].EntryID
	if err := cancelProduction(&s, "player-a", CancelProductionPayload{CityID: "home", EntryID: tail}, r); err != nil {
		t.Fatal("paid front blocked legal tail removal", err)
	}
	beforeUnits := len(s.Units)
	if err := endOwnerProduction(&s, "player-a", r); err != nil {
		t.Fatal(err)
	}
	if s.Cities[0].PaidRush == nil || s.Cities[0].PaidRush.FundedProduction != 85 || s.Cities[0].StoredProduction != 160 || s.Cities[0].ProductionBaseline != nil || len(s.Units) != beforeUnits {
		t.Fatal("funding manufactured birth/history or wrong stock")
	}
	if err := beginOwnerProduction(&s, "player-a", r); err != nil {
		t.Fatal(err)
	}
	p := s.Cities[0].ProductionBaseline
	if len(s.Units) != beforeUnits+1 || s.Cities[0].StoredProduction != 25 || len(s.Cities[0].Queue) != 1 || s.Cities[0].Queue[0].EntryID != "tail-boat" || p == nil || p.Stock != 25 || p.Category != ProductionUnit || s.Nations[0].Gold != gold {
		t.Fatal("funded front/remainder/beginning category wrong", s.Cities[0], p)
	}
}
