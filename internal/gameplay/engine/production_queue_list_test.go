package engine

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestSourceQueueListRemovalClearAndReorderNeverEraseProgress(t *testing.T) {
	for _, operation := range []string{"remove-head", "remove-tail", "clear", "reorder", "retain"} {
		t.Run(operation, func(t *testing.T) {
			s, r := productionQueueProgressFixture(t)
			s.Cities[0].Queue = append(s.Cities[0].Queue, ProductionItem{ID: "UNIT_CATAMARAN", EntryID: "tail", Cost: 225, Kind: ProductionUnit})
			before, _ := CanonicalStateJSON(s)
			var err error
			switch operation {
			case "remove-head":
				err = cancelProduction(&s, "player-a", CancelProductionPayload{CityID: "home", EntryID: "retained-warrior"}, r)
			case "remove-tail":
				err = cancelProduction(&s, "player-a", CancelProductionPayload{CityID: "home", EntryID: "tail"}, r)
			default:
				entries := []QueueSelection{}
				if operation == "reorder" {
					entries = []QueueSelection{{EntryID: "tail"}, {EntryID: "retained-warrior"}}
				}
				if operation == "retain" {
					entries = []QueueSelection{{EntryID: "retained-warrior"}, {EntryID: "tail"}}
				}
				err = editProduction(&s, "player-a", EditProductionPayload{CityID: "home", Entries: entries}, r)
			}
			if err != nil {
				t.Fatal(err)
			}
			if s.Cities[0].StoredProduction != 75 {
				t.Fatal("source list operation destroyed shields", operation, s.Cities[0].StoredProduction)
			}
			if bytes.Equal(before, mustCanonicalQueueState(t, s)) && operation != "retain" {
				t.Fatal("fixture operation did not actually change queue")
			}
		})
	}
}
func mustCanonicalQueueState(t *testing.T, s State) []byte {
	t.Helper()
	raw, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestSourceQueueInvalidOperationsAreAtomicAndCannotSpendPaidHead(t *testing.T) {
	for _, operation := range []string{"unknown-op", "wrong-version", "no-baseline", "wrong-owner", "stale-baseline", "bad-tail", "paid-insert", "paid-replace", "paid-cancel", "paid-clear"} {
		t.Run(operation, func(t *testing.T) {
			s, r := productionQueueProgressFixture(t)
			s.Cities[0].Queue = append(s.Cities[0].Queue, ProductionItem{ID: "UNIT_CATAMARAN", EntryID: "tail", Cost: 225, Kind: ProductionUnit})
			s.Cities[0].ProductionBaseline = &ProductionTurnBaseline{Version: rules.ProductionQueuePolicyVersion, OwnerID: "player-a", RulesHash: s.Rules.ContentHash, Turn: s.Phase.Turn, Category: ProductionUnit, Stock: 75}
			p := EditProductionPayload{CityID: "home", Operation: "change-current", QueueVersion: rules.ProductionQueuePolicyVersion, Entries: []QueueSelection{{ItemID: "BUILDING"}, {EntryID: "tail"}}}
			switch operation {
			case "unknown-op":
				p.Operation = "future"
			case "wrong-version":
				p.QueueVersion = "future"
			case "no-baseline":
				s.Cities[0].ProductionBaseline = nil
			case "wrong-owner":
				s.Cities[0].ProductionBaseline.OwnerID = "player-b"
			case "stale-baseline":
				s.Phase.Turn++
			case "bad-tail":
				p.Entries[1] = QueueSelection{ItemID: "UNIT_WARRIOR"}
			default:
				s.Cities[0].PaidRush = &PaidRushPurchase{Version: rules.OwnerProductionCadenceVersion, OwnerID: "player-a", EntryID: "retained-warrior", ProductionID: "UNIT_WARRIOR", Kind: ProductionUnit, Gold: 450, ProductionCost: 160, PaidTurn: s.Phase.Turn}
			}
			switch operation {
			case "paid-insert":
				p.Operation = "list"
				p.Entries = []QueueSelection{{ItemID: "UNIT_CATAMARAN"}, {EntryID: "retained-warrior"}, {EntryID: "tail"}}
			case "paid-clear":
				p.Operation = "list"
				p.Entries = []QueueSelection{}
			}
			before, _ := json.Marshal(s)
			var err error
			if operation == "paid-cancel" {
				err = cancelProduction(&s, "player-a", CancelProductionPayload{CityID: "home", EntryID: "retained-warrior"}, r)
			} else {
				err = editProduction(&s, "player-a", p, r)
			}
			if err == nil {
				t.Fatal("unsupported replacement/paid binding accepted")
			}
			after, _ := json.Marshal(s)
			if !bytes.Equal(before, after) {
				t.Fatal("rejection mutated supplied state")
			}
		})
	}
}
