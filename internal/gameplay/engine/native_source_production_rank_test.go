package engine

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

func TestProductionReadsOwnedRankFromSameMapInvocation(t *testing.T) {
	round := int32(7)
	mapRef := NativeSourceCallbackReference{Actor: "owner", PlayerRound: round, ParticipantInvocation: 3}
	c := &NativeParticipantCursor{PlayerID: "owner", SourceRound: &round, Invocation: 3, MapAnalysis: &NativeParticipantMapAnalysis{Callback: mapRef, OwnCityRanks: []NativeObservedCityRank{{CityID: "first"}, {CityID: "second", Ranks: retail.CityRanks{Production: 0.8}}}}}
	if ranks, ok := nativeSourceProductionRanks(c, "second"); !ok || ranks.Production != 0.8 {
		t.Fatal(ranks, ok)
	}
	if _, ok := nativeSourceProductionRanks(c, "absent"); ok {
		t.Fatal("absent city received zero rank")
	}
	c.Invocation++
	if _, ok := nativeSourceProductionRanks(c, "second"); ok {
		t.Fatal("stale city ranks admitted")
	}
}
