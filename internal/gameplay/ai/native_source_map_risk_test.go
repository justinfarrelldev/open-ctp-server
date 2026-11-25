package ai

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

func TestNativeSourceMapRiskUsesSameObservedModelAndNeverCertifiesUnknownArsenal(t *testing.T) {
	n := func(v int64) *int64 { return &v }
	observation := retail.AnalysisObservation{ViewerID: "own", Grid: retail.AnalysisGridConfig{Width: 4, Height: 1, Resolution: 1}, Relations: []retail.AnalysisRelation{{PlayerID: "own", Allied: true, Neutral: true}, {PlayerID: "enemy", Contact: true}, {PlayerID: "uncontacted"}}, Forces: []retail.AnalysisForce{{ID: "self", OwnerID: "own", Attack: 100, Value: 200}, {ID: "foe", OwnerID: "enemy", X: 3, Attack: 1000, Value: 100, Estimated: true}}, Cities: []retail.AnalysisCity{{ID: "far", OwnerID: "own", X: 3, Value: n(20)}, {ID: "near", OwnerID: "own", Value: n(100)}}, Weapons: []retail.AnalysisWeapons{{PlayerID: "enemy", NuclearCount: n(0), Complete: false}}}
	model, err := retail.NewObserverAnalysis(context.Background(), observation)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := produceNativeMapDiplomaticRisks(context.Background(), model, observation.Relations, "own")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].PlayerID != "enemy" || rows[0].Percent == nil || *rows[0].Percent != 6 || !rows[0].Estimated || rows[1].Percent != nil {
		t.Fatal("source risk lost observed/unknown distinction", rows)
	}
	observation.Weapons[0].Complete = true
	observation.Forces[1].Estimated = false
	model, err = retail.NewObserverAnalysis(context.Background(), observation)
	if err != nil {
		t.Fatal(err)
	}
	completeKernel, err := produceNativeMapDiplomaticRisks(context.Background(), model, observation.Relations, "own")
	if err != nil || completeKernel[0].Percent == nil || !completeKernel[0].Estimated {
		t.Fatal("foreign risk was certified actual from complete local arithmetic", completeKernel, err)
	}
	observation.Weapons[0].Complete = false
	observation.Weapons[0].NuclearCount = nil
	model, err = retail.NewObserverAnalysis(context.Background(), observation)
	if err != nil {
		t.Fatal(err)
	}
	unknown, err := produceNativeMapDiplomaticRisks(context.Background(), model, observation.Relations, "own")
	if err != nil || unknown[0].Percent != nil {
		t.Fatal("unknown arsenal became zero nuclear risk", unknown, err)
	}
	if *rows[0].Percent != 6 {
		t.Fatal("risk result aliases later source input/model")
	}
}
