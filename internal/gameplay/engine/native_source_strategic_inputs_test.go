package engine

import "testing"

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
