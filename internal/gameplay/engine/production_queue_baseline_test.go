package engine

import (
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestSourceCurrentItemChangesUseSingleActualBeginningBaseline(t *testing.T) {
	s, _ := productionQueueProgressFixture(t)
	s.Cities[0].ProductionBaseline = &ProductionTurnBaseline{Version: rules.ProductionQueuePolicyVersion, OwnerID: "player-a", RulesHash: s.Rules.ContentHash, Turn: s.Phase.Turn, Category: ProductionUnit, Stock: 100}
	s.Cities[0].Queue = append(s.Cities[0].Queue, ProductionItem{EntryID: "tail-boat", ID: "UNIT_CATAMARAN", Kind: ProductionUnit, Cost: 225})
	for n, row := range []struct {
		id   string
		want int
	}{{"UNIT_CATAMARAN", 100}, {"BUILDING", 75}, {"WONDER", 75}, {"UNIT_WARRIOR", 100}, {"CAPITALIZATION", 0}, {"UNIT_CATAMARAN", 100}} {
		payload := EditProductionPayload{CityID: "home", Operation: "change-current", QueueVersion: rules.ProductionQueuePolicyVersion, Entries: []QueueSelection{{ItemID: row.id}, {EntryID: "tail-boat"}}}
		raw, _ := json.Marshal(payload)
		next, _, _, err := Apply(s, Command{SchemaVersion: CommandSchemaV1, ID: "change-" + row.id, ActorPlayerID: "player-a", Type: CommandEditProduction, Payload: raw}, s.Rules, fixtureSources())
		if err != nil {
			t.Fatal(n, err)
		}
		if next.Cities[0].StoredProduction != row.want {
			t.Fatal("replacement must use beginning stock100/categoryunit, not current stock", n, next.Cities[0].StoredProduction, row.want)
		}
		if next.Cities[0].ProductionBaseline == nil || next.Cities[0].ProductionBaseline.Stock != 100 || len(next.Cities[0].Queue) != 2 || next.Cities[0].Queue[1].EntryID != "tail-boat" {
			t.Fatal("baseline/tail changed", n, next.Cities[0])
		}
		s = next
	}
}

func TestProductionOwnerBeginRecordsPostBuildNotPrepaidOrInferredBaseline(t *testing.T) {
	s, r := productionQueueProgressFixture(t)
	// Owner end funds paid intents only; actual owner-begin TryToBuild adds25.
	// This controlled legacy callback leaf is NOT native source authority.
	if err := endOwnerProduction(&s, "player-a", r); err != nil {
		t.Fatal(err)
	}
	if s.Cities[0].ProductionBaseline != nil {
		t.Fatal("owner end fabricated begin history")
	}
	if err := beginOwnerProduction(&s, "player-a", r); err != nil {
		t.Fatal(err)
	}
	p := s.Cities[0].ProductionBaseline
	if p == nil || p.Stock != 100 || p.Category != ProductionUnit || p.Turn != s.Phase.Turn || p.OwnerID != "player-a" || p.RulesHash != s.Rules.ContentHash {
		t.Fatal("actual completed begin must record remaining stock/category", p)
	}
}
