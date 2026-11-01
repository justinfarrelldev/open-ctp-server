package engine

import (
	"context"
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func TestNativeTraderObservationUnknownPositionRoundTripsWithoutHydration(t *testing.T) {
	state, _ := nativeRoutesState(t)
	appendNativeTrader(t, &state, "trader", "player-a")
	state.Units[0].NativeTraderPosition = nil
	facts, err := OwnNativeTraders(state, "player-a")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(facts[0])
	if err != nil {
		t.Fatal(err)
	}
	var decoded NativeTraderFact
	if err := json.Unmarshal(raw, &decoded); err != nil || decoded.PositionTileID != nil {
		t.Fatal("unknown position lost across owned fact codec", err)
	}
}

func TestNativeTraderNotResetAsOrdinaryActorResource(t *testing.T) {
	state, _ := nativeRoutesState(t, func(rt *rules.RuntimeRules) { rt.NativeUnitResetVersion = rules.NativeUnitResetVersion })
	appendNativeTrader(t, &state, "trader", "player-a")
	if err := SetNativeUnitMovement(&state.Units[0], .25); err != nil {
		t.Fatal(err)
	}
	appendNativeHealthUnit(t, &state, "regular", "player-a", state.Tiles[0].ID)
	if err := SetNativeUnitMovement(&state.Units[1], .5); err != nil {
		t.Fatal(err)
	}
	rt, err := runtimeRulesForState(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := resetNativeSourceUnits(context.Background(), &state, "player-a", rt); err != nil {
		t.Fatal(err)
	}
	trader, _ := unitByID(state, "trader")
	regular, _ := unitByID(state, "regular")
	if trader.NativeMovement.Current != .25 || regular.NativeMovement.Current != 100 {
		t.Fatal("m_all_units reset borrowed trader roster", trader, regular)
	}
}

func TestNativeTraderUnknownDeathCauseCannotBroadenOldNativePins(t *testing.T) {
	state := nativeKillState(t)
	appendNativeHealthUnit(t, &state, "unit", "player-a", state.Tiles[0].ID)
	if err := KillNativeUnit(context.Background(), &state, "unit", NativeUnitDeathUnknown, ""); err == nil {
		t.Fatal("new trader cause broadened old pinned death API")
	}
}
