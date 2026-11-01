package service

import (
	"bytes"
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"strings"
	"testing"
)

func TestNativeTraderHistoryKeepsActorOrdinalAndClosedIndependentRole(t *testing.T) {
	professional := false
	fact := engine.NativeLifecycleObservation{Turn: 1, PlayerID: "account-7", NativeIdentityHash: strings.Repeat("a", 64), Mutation: 1, Kind: "trader-created", OwnBefore: []engine.AIPhysicalUnitFact{}, OwnAfter: []engine.AIPhysicalUnitFact{}, ArmiesBefore: []engine.AIPhysicalArmyFact{}, ArmiesAfter: []engine.AIPhysicalArmyFact{}, Trader: &engine.NativeTraderObservation{Version: rules.NativeTradeRoutesVersion, After: &engine.NativeTraderFact{UnitID: "actual", TypeID: "CARAVAN", TransportPoints: 1, Health: &engine.NativeUnitHealth{Version: engine.NativeUnitHealthVersion, Current: 10, Professional: &professional}, Movement: &engine.NativeUnitMovement{Version: engine.NativeUnitMovementVersion, Current: 1}}}}
	raw, err := json.Marshal(fact)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	delete(fields, "ordinal")
	raw, _ = json.Marshal(fields)
	admitted, err := admitActorNativeLifecycleFact(raw, "account-7", 3, 1)
	if err != nil || admitted.Ordinal != 3 || admitted.Trader == nil || admitted.Trader.After.PositionTileID != nil || len(admitted.OwnAfter) != 0 {
		t.Fatal("trader became a spatial member or lost unknown position", admitted, err)
	}
	for _, change := range [][2]string{{`"type_id":"CARAVAN"`, `"type_id":"CARAVAN","foreign_owner":"PRIVATE"`}, {`"transport_points":1`, `"transport_points":1,"transport_points":2`}, {`"trader":{`, `"trader":null,"trader":{`}, {`"player_id":"account-7"`, `"player_id":"foreign"`}, {`"kind":"trader-created"`, `"kind":"unit-created"`}} {
		bad := bytes.Replace(raw, []byte(change[0]), []byte(change[1]), 1)
		if bytes.Equal(bad, raw) {
			t.Fatal("bad trader fixture unchanged", change)
		}
		if _, err := admitActorNativeLifecycleFact(bad, "account-7", 3, 1); err == nil {
			t.Fatal("malformed/foreign/cross-role trader history admitted", change)
		}
	}
}
