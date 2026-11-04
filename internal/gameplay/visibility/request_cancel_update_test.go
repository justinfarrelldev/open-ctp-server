package visibility

import (
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestHeadCancellationDoesNotRebuildFogForLostProduction(t *testing.T) {
	seed := requestWorkCanonicalWorld(t)
	seed.Cities[0].StoredProduction = 10
	seed.Cities[0].Queue = []engine.ProductionItem{{ID: "warehouse", Kind: engine.ProductionBuilding, Cost: 20}}
	before, err := Update(seed)
	if err != nil {
		t.Fatal(err)
	}
	after, _, _, err := engine.Apply(before, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "cancel", ActorPlayerID: "a", Type: engine.CommandCancelProduction, Payload: []byte(`{"city_id":"city-0","item_id":"warehouse"}`)}, before.Rules, engine.Sources{Clock: topologyClock{}, IDs: &topologyIDs{}, RNG: topologyRNG{}})
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Cities[0].Queue) != 0 || after.Cities[0].StoredProduction != 0 {
		t.Fatal("real cancellation did not remove head/discard invested production")
	}
	want, err := Update(after)
	if err != nil {
		t.Fatal(err)
	}
	got, err := UpdateAfterCommand(before, after, engine.CommandCancelProduction)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal("cancellation observation boundary changed", err)
	}
	full := testing.AllocsPerRun(3, func() {
		if _, err := Update(after); err != nil {
			panic(err)
		}
	})
	narrow := testing.AllocsPerRun(3, func() {
		if _, err := UpdateAfterCommand(before, after, engine.CommandCancelProduction); err != nil {
			panic(err)
		}
	})
	if narrow >= full/2 {
		t.Fatalf("head cancellation still rebuilt map fog: narrow %.0f/full %.0f allocations", narrow, full)
	}
}
