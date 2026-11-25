package engine

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

func TestNativeStrategicSelectionUsesPriorGovernorDemandAndOwnIncursion(t *testing.T) {
	reset := NativeSourceCallbackReference{Actor: "own", EventActor: "own", NativeIdentityHash: "own-birth", ProgramHash: "catalog", RulesHash: "rules", PlayerRound: 5, ParticipantInvocation: 5, FrameGeneration: 60, EventSerial: 15}
	previous := reset
	previous.Callback, previous.EventKind = NativeSourceCallbackAIFinishBegin, NativeSourceEventAIFinishBegin
	previous.PlayerRound, previous.ParticipantInvocation, previous.FrameGeneration, previous.EventSerial = 4, 4, 52, 13
	demand := NativeGovernorDemandState{Callback: previous}
	for _, role := range []retail.UnitRole{retail.RoleOffense, retail.RoleDefense, retail.RoleRanged} {
		demand.Demand.Roles[role] = retail.UnitRoleDemand{BestID: "type", Maximum: 3, Desired: 1}
	}
	offense, defense, ranged := priorNativeStrategicDemand(&demand, reset)
	if offense == nil || defense == nil || ranged == nil || offense.Maximum != 3 || offense.Desired != 1 || !defense.BestAvailable {
		t.Fatal("prior governor callback did not supply actual roles", offense, defense, ranged)
	}
	stamp := int64(4)
	recent, err := nativeStrategicIncursion(5, []retail.StrategicWarIncursion{{PlayerID: "enemy", LastRound: &stamp}, {PlayerID: "unknown"}})
	if err != nil || recent == nil || !*recent {
		t.Fatal("positive observation lost amid missing input", recent, err)
	}
	selection, err := retail.SelectStrategicStates(context.Background(), retail.StrategicObservation{ViewerID: "own", Round: 5, AtWarCount: 1, Opponents: []retail.StrategicOpponent{{PlayerID: "enemy"}}, RecentWarIncursion: recent, Offense: offense, Defense: defense, Ranged: ranged})
	if err != nil {
		t.Fatal(err)
	}
	for _, state := range selection.States {
		if state.Strategy == "STRATEGY_ATTACK" {
			return
		}
	}
	t.Fatal("known actual demand and recent event did not admit the strategic candidate", selection)
}

func TestNativeStrategicSelectionKeepsNeverAndForeignDemandDistinct(t *testing.T) {
	never := int64(-1)
	recent, err := nativeStrategicIncursion(2, []retail.StrategicWarIncursion{{PlayerID: "enemy", LastRound: &never}})
	if err != nil || recent == nil || *recent {
		t.Fatal("never-incursion constructor sentinel was treated as a dated event", recent, err)
	}
	reset := NativeSourceCallbackReference{Actor: "own", PlayerRound: 3, ParticipantInvocation: 3, FrameGeneration: 30, EventSerial: 30}
	for _, invalid := range []NativeSourceCallbackReference{
		{Actor: "peer", PlayerRound: 2, ParticipantInvocation: 2, FrameGeneration: 20, EventSerial: 20},
		reset,
	} {
		if o, d, r := priorNativeStrategicDemand(&NativeGovernorDemandState{Callback: invalid}, reset); o != nil || d != nil || r != nil {
			t.Fatal("foreign or same-invocation demand became evidence")
		}
	}
}

func TestStrategicFirstBeginReadsBuildUnitListConstructorNotLostHistory(t *testing.T) {
	round := int32(1)
	c := NativeParticipantCursor{PlayerID: "own", NativeIdentityHash: "birth", Invocation: 1, Turn: 9, Genesis: NativeParticipantGenesis{Turn: 9}, SourceRound: &round}
	reset := NativeSourceCallbackReference{Actor: "own", EventActor: "own", NativeIdentityHash: "birth", ParticipantInvocation: 1, PlayerRound: 1, FrameTurn: 9, EventKind: NativeSourceEventBeginTurn, Callback: NativeSourceCallbackNextStrategic}
	o, d, r := nativeStrategicDemandForCursor(&c, reset)
	if o == nil || d == nil || r == nil || o.BestAvailable || o.Desired != -1 || o.Maximum != -1 || *o != *d || *d != *r {
		t.Fatal("lost constructor's inactive roles", o, d, r)
	}
	c.Invocation++
	if o, _, _ := nativeStrategicDemandForCursor(&c, reset); o != nil {
		t.Fatal("missing historical Finish invented")
	}
}

func TestStrategicWarOverlaysDoNotReuseDemandAcrossMissingFinish(t *testing.T) {
	// BuildupStrength consults Governor::PercentUnbuilt for the previous
	// assessment. The last known assessment is not the missing round 4 Finish.
	reset := NativeSourceCallbackReference{Actor: "own", EventActor: "own", PlayerRound: 5, ParticipantInvocation: 5, EventSerial: 15, FrameGeneration: 60}
	old := reset
	old.EventKind, old.Callback = NativeSourceEventAIFinishBegin, NativeSourceCallbackAIFinishBegin
	old.PlayerRound, old.ParticipantInvocation, old.EventSerial, old.FrameGeneration = 3, 3, 9, 32
	demand := NativeGovernorDemandState{Callback: old}
	for _, role := range []retail.UnitRole{retail.RoleDefense, retail.RoleOffense} {
		demand.Demand.Roles[role] = retail.UnitRoleDemand{BestID: "type", Desired: 2, Maximum: 3}
	}
	o, d, r := priorNativeStrategicDemand(&demand, reset)
	zero, recent := int64(0), false
	selection, err := retail.SelectStrategicStates(context.Background(), retail.StrategicObservation{
		ViewerID: "own", Round: 5, AtWarCount: 1, Opponents: []retail.StrategicOpponent{{PlayerID: "enemy"}},
		Offense: o, Defense: d, Ranged: r, RecentWarIncursion: &recent,
		OwnNuclearCount: &zero, MaximumThreat: &zero, AverageSettledContinentSize: &zero,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, state := range selection.States {
		if state.Strategy == "STRATEGY_DEFEND" {
			t.Fatal("missing previous Finish selected buildup from obsolete demand")
		}
	}
	if !selection.Incomplete {
		t.Fatal("missing previous Finish was certified as known demand")
	}
}
