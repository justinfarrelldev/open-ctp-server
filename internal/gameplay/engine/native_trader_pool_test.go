package engine

import (
	"context"
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func nativeRoutesState(t *testing.T, configure ...func(*rules.RuntimeRules)) (State, *rules.RuntimeRules) {
	t.Helper()
	return nativeMaterialState(t, func(rt *rules.RuntimeRules) {
		raw, err := os.ReadFile(filepath.Join(os.Getenv("CTP_ORIGINAL_AI_INSTALLATION"), "ctp2_data/default/gamedata/Units.txt"))
		if err != nil {
			t.Fatal(err)
		}
		rows, err := rules.CompileNativeUnitMovement(raw)
		if err != nil {
			t.Fatal(err)
		}
		byID := map[string]rules.RuntimeNativeUnitMovement{}
		for _, row := range rows {
			byID[row.UnitID] = row
		}
		for n := range rt.Units {
			row := byID[rt.Units[n].ID]
			rt.Units[n].NativeMovement = &row
		}
		rt.NativeUnitMovementVersion = rules.NativeUnitMovementVersion
		rt.NativeTradeRoutes = &rules.RuntimeNativeTradeRoutes{Version: rules.NativeTradeRoutesVersion, Geometry: rules.NativeTradeRoutesGeometry, ConstSourceHash: strings.Repeat("a", 64), CaravanCoefficient: .04}
		pollution := &rules.RuntimeNativeUnitLifecyclePollution{Version: rules.NativeUnitLifecyclePollutionVersion, UnitsSourceHash: strings.Repeat("a", 64), Units: []rules.NativeUnitLifecyclePollution{}}
		for n, u := range rt.Units {
			pollution.Units = append(pollution.Units, rules.NativeUnitLifecyclePollution{ID: u.ID, SourceIndex: n, DeathDeclared: true, DeathPollution: 7})
		}
		rt.NativeUnitLifecyclePollution = pollution
		for _, apply := range configure {
			apply(rt)
		}
	})
}
func appendNativeTrader(t *testing.T, state *State, id, owner string) {
	t.Helper()
	state.Units = append(state.Units, Unit{ID: id, TypeID: "UNIT_CARAVAN", OwnerID: owner})
	if err := NativeTraderUnitAppended(state, id, state.Tiles[0].ID); err != nil {
		t.Fatal(err)
	}
}

// Player::CreateUnit1053 returns BEFORE InsertUnitReference/SupportUnit1175.
func TestNativeTraderActualPoolBirthUsesOneHPMPButNoPhysicalArmyOrSupport(t *testing.T) {
	state, _ := nativeRoutesState(t)
	appendNativeTrader(t, &state, "z-trader", "player-a")
	appendNativeTrader(t, &state, "a-trader", "player-a")
	ids, err := SourceActorTraderRoster(state, "player-a")
	if err != nil || !reflect.DeepEqual(ids, []string{"z-trader", "a-trader"}) {
		t.Fatal("real source trader append order missing", ids, err)
	}
	ordinary, err := SourceActorUnitRoster(state, "player-a")
	if err != nil || len(ordinary) != 0 || len(state.Armies) != 0 || state.Nations[0].NativeEconomy.Readiness.Material.Cost != 0 || state.Nations[0].TradeTransportPoints != 2 {
		t.Fatal("trader fabricated ordinary/cell/army/Support or raw points", ordinary, state.Armies, state.Nations[0])
	}
	unit, _ := unitByID(state, "z-trader")
	hp, err := CurrentUnitHealth(*unit)
	if err != nil || hp != 10 {
		t.Fatal("trader duplicated/guessed HP", hp, err)
	}
	mp, err := CurrentUnitMovement(*unit)
	if err != nil || mp != 1 {
		t.Fatal("raw trader MaxMovePoints1 became ordinary movement100", mp, err)
	}
	if err := ValidateState(state); err != nil {
		t.Fatal(err)
	}
	before, _ := CanonicalStateJSON(state)
	if _, err := DecodeCanonicalStateJSON(before); err != nil {
		t.Fatal(err)
	}
	if err := NativeTraderUnitAppended(&state, "z-trader", state.Tiles[0].ID); err == nil {
		t.Fatal("same pool object re-born as trader")
	}
}
func TestNativeTraderActualDeathUsesSameKillRawPollutionPointsAndNoUnsupport(t *testing.T) {
	state, _ := nativeRoutesState(t)
	appendNativeHealthUnit(t, &state, "troop", "player-a", state.Tiles[0].ID)
	appendNativeTrader(t, &state, "trader", "player-a")
	if err := InitializeNativeLifecycleJournal(&state, "player-a"); err != nil {
		t.Fatal(err)
	}
	if err := KillNativeUnit(context.Background(), &state, "trader", NativeUnitDeathUnknown, ""); err != nil {
		t.Fatal(err)
	}
	if state.Nations[0].TradeTransportPoints != 0 || state.Nations[0].NativeEconomy.Readiness.Material.Cost != 4.5 || state.Nations[0].NativeEconomy.Ecology.EventHistory[0] != 7 || len(state.Units) != 1 || state.Units[0].ID != "troop" {
		t.Fatal("trader source death fabricated ordinary Unsupport or skipped actual effects", state.Nations[0])
	}
	if err := ValidateState(state); err != nil {
		t.Fatal(err)
	}
}

func TestNativeTraderDeathDoesNotDemandIrrelevantUnknownMaterialHistory(t *testing.T) {
	state, _ := nativeRoutesState(t, func(rt *rules.RuntimeRules) { rt.NativeReadiness.Material = nil })
	appendNativeTrader(t, &state, "trader", "player-a")
	state.Nations[0].NativeEconomy.Readiness = nil
	if err := KillNativeUnit(context.Background(), &state, "trader", NativeUnitDeathUnknown, ""); err != nil {
		t.Fatal("trader death demanded unused ordinary Unsupport history", err)
	}
	if state.Nations[0].NativeEconomy.Readiness != nil {
		t.Fatal("trader death backfilled raw readiness")
	}
}

func TestNativeTraderActualProductionCreatesPoolObjectRatherThanScalarHistory(t *testing.T) {
	state, runtime := nativeRoutesState(t)
	state.Cities = append(state.Cities, City{ID: "source", OwnerID: "player-a", TileID: state.Tiles[0].ID, Population: 1})
	if err := initializeNativeCityEconomy(&state, "source", runtime); err != nil {
		t.Fatal(err)
	}
	if err := InitializeNativeLifecycleJournal(&state, "player-a"); err != nil {
		t.Fatal(err)
	}
	if err := completeUnitProduction(&state, &state.Cities[0], ProductionItem{EntryID: "real-production", ID: "UNIT_CARAVAN"}, runtime); err != nil {
		t.Fatal(err)
	}
	if len(state.Units) != 1 || !nativeTraderPresent(state, state.Units[0].ID) || state.Units[0].TileID != "" {
		t.Fatal("production still minted scalar freight without actual trader", state.Units)
	}
	if err := ValidateState(state); err != nil {
		t.Fatal(err)
	}
	batch := takeAIObservationBatch(&state)
	if batch == nil || len(batch.Lifecycle) != 1 || batch.Lifecycle[0].Kind != "trader-created" || batch.Lifecycle[0].Trader == nil || len(batch.Lifecycle[0].OwnAfter) != 0 {
		t.Fatal("trader birth invented ordinary Army history", batch)
	}
}

func TestNativeTraderPoolClosedEnvelopeAndClone(t *testing.T) {
	state, _ := nativeRoutesState(t)
	appendNativeTrader(t, &state, "trader", "player-a")
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatal(err)
	}
	var units []map[string]json.RawMessage
	if err := json.Unmarshal(root["units"], &units); err != nil {
		t.Fatal(err)
	}
	marker := string(units[0]["native_trader_position"])
	header := string(root["native_trade_routes"])
	for name, bad := range map[string]string{"root-alias": strings.Replace(string(raw), `"native_trade_routes":`, `"NATIVE_TRADE_ROUTES":`, 1), "root-duplicate": strings.Replace(string(raw), `"native_trade_routes":`, `"native_trade_routes":`+header+`,"native_trade_routes":`, 1), "class-alias": strings.Replace(string(raw), `"native_trader_position":`, `"NATIVE_TRADER_POSITION":`, 1), "class-duplicate": strings.Replace(string(raw), `"native_trader_position":`, `"native_trader_position":`+marker+`,"native_trader_position":`, 1), "class-unknown": strings.Replace(string(raw), `"native_trader_position":{`, `"native_trader_position":{"typo":0,`, 1)} {
		t.Run(name, func(t *testing.T) {
			if _, err := DecodeCanonicalStateJSON([]byte(bad)); err == nil {
				t.Fatal("ambiguous source pool provenance accepted")
			}
		})
	}
	copy := cloneStateForNormalization(state)
	copy.Units[0].NativeTraderPosition.TileID = "changed"
	copy.NativeTradeRoutes.Actors[0].UnitIDs[0] = "changed"
	if state.Units[0].NativeTraderPosition.TileID == "changed" || state.NativeTradeRoutes.Actors[0].UnitIDs[0] == "changed" {
		t.Fatal("new private canonical children aliased original")
	}
}
func TestNativeTraderDirectOwnerChangeCannotInventOrdinaryGiftMembership(t *testing.T) {
	state, _ := nativeRoutesState(t)
	appendNativeTrader(t, &state, "trader", "player-a")
	before, _ := CanonicalStateJSON(state)
	trial := cloneStateForNormalization(state)
	unit, _ := unitByID(trial, "trader")
	old := *unit
	unit.OwnerID = "player-b"
	if err := NativePhysicalUnitMutated(&trial, old); err == nil {
		t.Fatal("unreachable raw trader owner change fabricated ordinary GiveUnit source facts")
	}
	after, _ := CanonicalStateJSON(state)
	if string(before) != string(after) {
		t.Fatal("rejected owned trial altered caller")
	}
}
