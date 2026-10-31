package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestNativeLifecycleHistoryRequiresActualFreshBaselineEvenEmpty(t *testing.T) {
	svc, mock := newMockService(t)
	state := cityHistoryState(t)
	state.Revision = 0
	state.EventSequence = 0
	mock.ExpectQuery(privateReadAggregatePattern).WillReturnRows(aggregateRows(t, state))
	if _, err := NewAIGateway(svc).NativeLifecycleObservationHistory(context.Background(), 44, "account-7", 0, ai.NativeLifecycleHistoryCursor{ActorOrdinal: -1}, 128); err == nil {
		t.Fatal("absent journal treated as known initial empty")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
func TestNativeLifecycleHistoryClosedOwnCallbackFacts(t *testing.T) {
	// UnitData::ResetUnitOwner emits OWN loss and OWN arrival, not a foreign owner
	// DTO. Mutation1 at turn1 is a positive recorded removal, never absence proof.
	f := engine.NativeLifecycleObservation{Turn: 1, PlayerID: "account-7", NativeIdentityHash: strings.Repeat("a", 64), Mutation: 1, Kind: "unit-removed", OwnBefore: []engine.AIPhysicalUnitFact{{UnitID: "actual", TileID: "home", Health: 1, Movement: 1}}, OwnAfter: []engine.AIPhysicalUnitFact{}, ArmiesBefore: []engine.AIPhysicalArmyFact{}, ArmiesAfter: []engine.AIPhysicalArmyFact{}}
	raw, _ := json.Marshal(f)
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(raw, &fields)
	delete(fields, "ordinal")
	raw, _ = json.Marshal(fields)
	got, err := admitActorNativeLifecycleFact(raw, "account-7", 3, 1)
	if err != nil || got.Ordinal != 3 || got.Mutation != 1 {
		t.Fatal(got, err)
	}
	for _, bad := range []string{
		strings.Replace(string(raw), `"mutation":1`, `"mutation":null`, 1),
		strings.Replace(string(raw), `"mutation":1`, `"mutation":1,"mutation":1`, 1),
		strings.Replace(string(raw), `"own_after":[]`, `"own_after":null`, 1),
		strings.Replace(string(raw), `"player_id":"account-7"`, `"player_id":"foreign"`, 1),
		strings.Replace(string(raw), `"health":1`, `"health":null`, 1),
		strings.Replace(string(raw), `"health":1`, `"health":1,"Health":0`, 1),
		strings.Replace(string(raw), `"unit_id":"actual"`, `"unit_id":"actual","foreign_owner":"PRIVATE"`, 1),
		strings.Replace(string(raw), `"kind":"unit-removed"`, `"kind":"inferred-absent"`, 1),
	} {
		if _, err := admitActorNativeLifecycleFact([]byte(bad), "account-7", 0, 1); err == nil {
			t.Fatal("malformed/foreign lifecycle admitted", bad)
		}
	}
}
