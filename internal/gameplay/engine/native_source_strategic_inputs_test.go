package engine

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

func TestNativeStrategicPeerArsenalIsOnlyAnObservedLowerBound(t *testing.T) {
	count := int64(12)
	frame := &NativeParticipantMapAnalysis{Callback: NativeSourceCallbackReference{PlayerRound: 5}, PeerTotals: []NativeObservedActorTotals{{PlayerID: "peer", ObservedNuclearWeapons: &count}}}
	got := nativeStrategicObservedArsenal(frame, 5, "peer")
	if got == nil || *got != 12 {
		t.Fatal("current observed weapon count omitted", got)
	}
	*got = 80
	clone := cloneNativeParticipantMap(frame)
	*clone.PeerTotals[0].ObservedNuclearWeapons = 57
	if count != 12 || nativeStrategicObservedArsenal(frame, 6, "peer") != nil || nativeStrategicObservedArsenal(frame, 5, "unknown") != nil {
		t.Fatal("arsenal observation was shared, stale or invented")
	}
}

func TestNativeStrategicMapSelectionUsesEstimatesWithoutCertifyingThem(t *testing.T) {
	obs := retail.StrategicObservation{ViewerID: "own", Round: 76}
	size := int64(3)
	nukes := int64(0)
	frame := &NativeParticipantMapAnalysis{ObservedSettledContinentSize: &size, ObservedThreatEstimate: 50001, OwnNuclearWeapons: &nukes}
	applyNativeStrategicMap(&obs, frame, true)
	selected, err := retail.SelectStrategicStates(context.Background(), obs)
	if err != nil || !selected.Incomplete {
		t.Fatal(selected, err)
	}
	states := map[string]bool{}
	for _, s := range selected.States {
		states[s.Strategy] = true
	}
	if !states["STRATEGY_DEFENSE_HIGH"] || !states["STRATEGY_ISLAND_NATION"] {
		t.Fatal(selected)
	}
}

func TestObservedStrategicCandidatesRetainEstimateNotExactFacts(t *testing.T) {
	size := int64(7)
	f := retail.StrategicObservation{ViewerID: "own", Round: 80}
	applyNativeStrategicMap(&f, &NativeParticipantMapAnalysis{ObservedThreatEstimate: 25001, ObservedSettledContinentSize: &size}, true)
	if f.MaximumThreat != nil || f.AverageSettledContinentSize != nil {
		t.Fatal("estimated numbers presented as exact", f)
	}
	s, err := retail.SelectStrategicStates(context.Background(), f)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, c := range s.States {
		if c.Estimated {
			n++
		}
	}
	if n != 2 {
		t.Fatal("estimate provenance missing or attached to unrelated source states", s)
	}
}

func TestStrategicMapBoundToSchedulingBegin(t *testing.T) {
	reset := NativeSourceCallbackReference{Actor: "own", PlayerRound: 7, ParticipantInvocation: 7, FrameTurn: 9, EventSerial: 10, FrameGeneration: 17, EventKind: NativeSourceEventBeginTurn, Callback: NativeSourceCallbackNextStrategic}
	mapped := reset
	mapped.Callback = NativeSourceCallbackMapAnalysis
	mapped.FrameGeneration--
	if !nativeStrategicMapPrecedesReset(mapped, reset) {
		t.Fatal("same Begin not joined")
	}
	mapped.EventSerial--
	if nativeStrategicMapPrecedesReset(mapped, reset) {
		t.Fatal("different Begin paired solely by round")
	}
}
