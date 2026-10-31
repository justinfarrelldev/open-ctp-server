package engine

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"math"
	"reflect"
	"strings"
	"testing"
)

func nativeGoldStatsSourceState(t *testing.T) State {
	t.Helper()
	return nativeReadinessSourceEventState(t, func(rt *rules.RuntimeRules) { rt.NativeEconomy.GoldStatsVersion = rules.NativeGoldStatsVersion })
}

// Gold.cpp346–357 / Gold.h45: DeltaThisTurn is LEVEL-LevelLastTurn, not income.
func TestClearNativeEconomyPlayerGoldStatsActualTypedBeginPreservesWalletAndDelta(t *testing.T) {
	state := nativeGoldStatsSourceState(t)
	nation := nationForID(&state, "nation-human")
	stats := nation.NativeEconomy.GoldStats
	if stats == nil || stats.Version != rules.NativeGoldStatsVersion || stats.LevelLastTurn != 0 || stats.DeltaLastTurn != 0 || stats.IncomeThisTurn != 0 {
		t.Fatal("genuine Gold constructor not literal0", stats)
	}
	if err := beginNativeSourceEvent(&state); err != nil {
		t.Fatal(err)
	}
	ref, err := CurrentNativeSourceCallbackReference(state, "human", NativeSourceCallbackPlayerBegin)
	if err != nil {
		t.Fatal(err)
	}
	nation = nationForID(&state, "nation-human")
	nation.Gold = 123
	stats = nation.NativeEconomy.GoldStats
	stats.LevelLastTurn = 100
	stats.IncomeThisTurn = 20
	stats.GrossIncome = 30
	stats.LostToCleric = 1
	stats.LostToCrime = 2
	stats.LostToRushBuy = 3
	stats.MaintenanceThisTurn = 4
	stats.WagesThisTurn = 5
	stats.ScienceThisTurn = 6
	beforeRNG := *state.RetailRNG
	if err := ClearNativeEconomyPlayerGoldStats(context.Background(), &state, ref); err != nil {
		t.Fatal(err)
	}
	nation = nationForID(&state, "nation-human")
	got := nation.NativeEconomy.GoldStats
	if nation.Gold != 123 || got.LevelLastTurn != 0 || got.DeltaLastTurn != 23 || got.IncomeThisTurn != 0 || got.GrossIncome != 0 || got.LostToCleric != 0 || got.LostToCrime != 0 || got.LostToRushBuy != 0 || got.MaintenanceThisTurn != 0 || got.WagesThisTurn != 0 || got.ScienceThisTurn != 0 || !reflect.DeepEqual(*state.RetailRNG, beforeRNG) {
		t.Fatal("ClearStats changed level/RNG or confused income with delta", nation.Gold, got)
	}
	got.IncomeThisTurn = 9
	if err := ClearNativeEconomyPlayerGoldStats(context.Background(), &state, ref); err != nil {
		t.Fatal(err)
	}
	if nationForID(&state, "nation-human").NativeEconomy.GoldStats.IncomeThisTurn != 9 {
		t.Fatal("same real invocation cleared new stats twice")
	}
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := ClearNativeEconomyPlayerGoldStats(context.Background(), &restored, ref); err != nil {
		t.Fatal(err)
	}
	if nationForID(&restored, "nation-human").NativeEconomy.GoldStats.IncomeThisTurn != 9 {
		t.Fatal("restart lost same-invocation Clear receipt")
	}
}
func TestClearNativeEconomyPlayerGoldStatsMissingOldHistoryProbeStaleAndOverflowAreAtomic(t *testing.T) {
	for _, kind := range []string{"missing", "probe", "stale", "overflow", "cancel"} {
		t.Run(kind, func(t *testing.T) {
			state := nativeGoldStatsSourceState(t)
			if err := beginNativeSourceEvent(&state); err != nil {
				t.Fatal(err)
			}
			ref, err := CurrentNativeSourceCallbackReference(state, "human", NativeSourceCallbackPlayerBegin)
			if err != nil {
				t.Fatal(err)
			}
			ctx := context.Background()
			switch kind {
			case "missing":
				nationForID(&state, "nation-human").NativeEconomy.GoldStats = nil
			case "probe":
				state.NativeSourcePreflight = true
			case "stale":
				ref.FrameGeneration++
			case "overflow":
				nationForID(&state, "nation-human").Gold = math.MaxInt32
				nationForID(&state, "nation-human").NativeEconomy.GoldStats.LevelLastTurn = -1
			case "cancel":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			before := cloneStateForNormalization(state)
			if err := ClearNativeEconomyPlayerGoldStats(ctx, &state, ref); err == nil {
				t.Fatal("invalid actual Gold callback accepted", kind)
			}
			if !reflect.DeepEqual(state, before) {
				t.Fatal("failed clear mutated source state", kind)
			}
		})
	}
}

func TestNativeGoldStatsActualLateRuinConstructorDoesNotBorrowPaidHistory(t *testing.T) {
	state := nativeLatePhysicalBirthFixture(t, func(rt *rules.RuntimeRules) { rt.NativeEconomy.GoldStatsVersion = rules.NativeGoldStatsVersion })
	payload, err := json.Marshal(map[string]any{"unit_id": "traveller", "path": []string{fmtTile(1, 1)}})
	if err != nil {
		t.Fatal(err)
	}
	next, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "gold-actual-late-ruin", ActorPlayerID: "human", Type: CommandMoveUnit, Payload: payload}, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	nation := nationForID(&next, "nation-barbarian")
	if nation == nil || nation.NativeEconomy == nil || nation.NativeEconomy.CreatedTurn != 9 || nation.NativeEconomy.GoldStats == nil {
		t.Fatal("real late Gold ctor missing", nation)
	}
	want := NativeGoldStatsState{Version: rules.NativeGoldStatsVersion}
	if !reflect.DeepEqual(*nation.NativeEconomy.GoldStats, want) {
		t.Fatal("late constructor fabricated prior stats/clock", nation.NativeEconomy.GoldStats)
	}
}
func TestNativeGoldStatsClosedCodecCloneAndMidCallbackCancellation(t *testing.T) {
	state := nativeGoldStatsSourceState(t)
	if err := beginNativeSourceEvent(&state); err != nil {
		t.Fatal(err)
	}
	ref, err := CurrentNativeSourceCallbackReference(state, "human", NativeSourceCallbackPlayerBegin)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := CanonicalStateJSON(state)
	ctx := &nativeGoldCancelContext{Context: context.Background()}
	if err := ClearNativeEconomyPlayerGoldStats(ctx, &state, ref); !errors.Is(err, context.Canceled) {
		t.Fatal("mid-clear cancellation ignored", err)
	}
	after, _ := CanonicalStateJSON(state)
	if string(before) != string(after) {
		t.Fatal("cancelled clear published")
	}
	if err := ClearNativeEconomyPlayerGoldStats(context.Background(), &state, ref); err != nil {
		t.Fatal(err)
	}
	clone := cloneStateForNormalization(state)
	clone.Nations[0].NativeEconomy.GoldStats.LastClear.Actor = "forged"
	if nationForID(&state, "nation-human").NativeEconomy.GoldStats.LastClear.Actor != "human" {
		t.Fatal("Gold callback pointer aliased")
	}
	raw, _ := json.Marshal(nationForID(&state, "nation-human").NativeEconomy.GoldStats)
	for _, bad := range []string{"null", strings.Replace(string(raw), `"income_this_turn":0`, `"income_this_turn":null`, 1), strings.Replace(string(raw), `"gross_income":0,`, ``, 1), strings.Replace(string(raw), `"level_last_turn":0`, `"level_last_turn":0,"level_last_turn":0`, 1), strings.Replace(string(raw), `"wages_this_turn":0`, `"wages_this_turn":2147483648`, 1)} {
		var p NativeGoldStatsState
		if json.Unmarshal([]byte(bad), &p) == nil {
			t.Fatal("invalid Gold raw stats admitted", bad)
		}
	}
}

type nativeGoldCancelContext struct {
	context.Context
	checks int
}

func (c *nativeGoldCancelContext) Err() error {
	c.checks++
	if c.checks >= 2 {
		return context.Canceled
	}
	return nil
}
