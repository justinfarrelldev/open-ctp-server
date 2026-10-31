package engine

import (
	"context"
	"encoding/json"
	"testing"
)

func TestNativeActualPlayerYearScopedOrdinaryKernelsAndDeferredSourceFinish(t *testing.T) {
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		state, _ := nativeWorldHistoryState(t)
		state.Players[0].Controller = controller
		state.Nations[0].PeaceMovement = &PeaceMovementState{UnitsLostHome: 2}
		otherBefore, _ := json.Marshal(state.Nations[1])
		if err := AdvanceNativeEconomyPlayerYear(context.Background(), &state, "player-a"); err != nil {
			t.Fatal(err)
		}
		otherAfter, _ := json.Marshal(state.Nations[1])
		if string(otherBefore) != string(otherAfter) {
			t.Fatal("own source year touched another player's callbacks/wallet/history")
		}
		cache := state.Cities[0].NativeEconomy
		if cache.GrossProduction != 12 || cache.NetProduction != 10 || cache.Ecology.Total != 35 || state.Nations[0].Gold != 115 || cache.Happiness != 74.65 {
			t.Fatalf("source actual player economy/phase literal: %s %+v gold%d", controller, cache, state.Nations[0].Gold)
		}
		if state.Nations[0].PeaceMovement == nil || state.Nations[0].PeaceMovement.UnitsLostHome != 2 {
			t.Fatal("source counters reset before World/improvements/movement phase")
		}
		if err := BeginNativeEconomyWorldEcology(context.Background(), &state, "player-a"); err != nil {
			t.Fatal(err)
		}
		if err := FinishNativeEconomyPlayerBegin(&state, "player-a"); err != nil {
			t.Fatal(err)
		}
		if state.Nations[0].PeaceMovement != nil {
			t.Fatal("actual source Player2474 finish did not reset casualties")
		}
		state.Nations[0].PeaceMovement = &PeaceMovementState{UnitsLostHome: 1}
		before, _ := CanonicalStateJSON(state)
		if err := FinishNativeEconomyPlayerBegin(&state, "player-a"); err == nil {
			t.Fatal("repeat sourcefinish reset later losses")
		}
		after, _ := CanonicalStateJSON(state)
		if string(before) != string(after) {
			t.Fatal("rejected repeated sourcefinish mutated state")
		}
		if err := AdvanceNativeEconomyPlayerYear(context.Background(), &state, "player-a"); err == nil {
			t.Fatal("actual year body executed twice")
		}
	}
}
func TestNativeActualPlayerYearCancelledTrialPublishesNothing(t *testing.T) {
	state, _ := nativeWorldHistoryState(t)
	before, _ := CanonicalStateJSON(state)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := AdvanceNativeEconomyPlayerYear(ctx, &state, "player-a"); err == nil {
		t.Fatal("cancelledyearaccepted")
	}
	after, _ := CanonicalStateJSON(state)
	if string(before) != string(after) {
		t.Fatal("cancelledsourceyearpublishedhistory/cash/RNG")
	}
}
