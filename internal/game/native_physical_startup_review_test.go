package game

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestActualNativeStartupInitializesSelectedArmyQueueAndTransitBeforeAppends(t *testing.T) {
	pin := actualNativeStartupPin(t)
	rt, err := rules.CompileRuntime(pin.Definitions, pin.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	rt.NativeArmyRosterVersion = rules.NativeArmyRosterVersion
	rt.NativePhysicalQueueVersion = rules.NativePhysicalQueueVersion
	rt.NativeTransitVersion = rules.NativeTransitVersion
	definitions, hash, err := rules.CanonicalRuntimeDefinitions(rt)
	if err != nil {
		t.Fatal(err)
	}
	pin.Definitions, pin.ContentHash = definitions, hash
	snapshot := startingAdvanceSnapshot()
	snapshot.GameID = 771
	rng := ctp2rng.New(123)
	snapshot.Turn.OriginalRNG = &rng
	players := []GamePlayer{{AccountID: 8, Country: "Greeks", Controller: engine.ControllerAI}, {AccountID: 7, Country: "Romans", Controller: engine.ControllerHuman}}
	for _, mode := range []string{turns.ModeSequential, turns.ModeLongTurn, turns.ModeSimultaneous, turns.ModeHybrid} {
		state, err := initialGameplayStateWithNativeSetup(context.Background(), snapshot, mode, pin, players, NativeConstructionOptions{NeutralPlayerID: "account-900"})
		if err != nil {
			t.Fatal(mode, err)
		}
		for _, actor := range []string{"account-7", "account-8"} {
			armyIDs, err := engine.SourceActorArmyRoster(state, actor)
			if err != nil || len(armyIDs) != 1 {
				t.Fatal(mode, armyIDs, err)
			}
			life, err := engine.OwnNativeLifecycleCursor(state, actor)
			if err != nil || life == nil || life.LastMutation != 0 || len(life.Baseline.UnitIDs) != 1 || len(life.Baseline.Armies) != 1 {
				t.Fatal("not genuine post-initial-append lifecycle baseline", mode, life, err)
			}
			inWormhole, err := engine.SourceUnitInWormhole(state, life.Baseline.UnitIDs[0])
			if err != nil || inWormhole {
				t.Fatal(mode, inWormhole, err)
			}
		}
		raw, err := engine.CanonicalStateJSON(state)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := engine.DecodeCanonicalStateJSON(raw); err != nil {
			t.Fatal(err)
		}
	}
}
