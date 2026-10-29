package retail

import (
	"context"
	"testing"
)

func analysisBool(value bool) *bool { return &value }
func TestObserverStrategicRiskUsesKnownDefenseAndDoesNotWasteNuclearSlots(t *testing.T) {
	// Source AtRiskCitiesValue: all admitted weapons are assumed used, then add
	// city value*risk over own total army/city value. AI-022 skips protected cities
	// without consuming the next vulnerable city's threat slot.
	input := riskAnalysisFixture()
	input.Cities[0].NuclearSafe = analysisBool(true)
	input.Cities[1].NuclearSafe = analysisBool(false)
	input.Weapons = []AnalysisWeapons{{PlayerID: "enemy", NuclearCount: analysisNumber(1), Complete: true}}
	model, err := NewObserverAnalysis(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	result, available := model.StrategicAtRiskValue("enemy")
	// Far protected city still has conventional risk1 (20), near exposed city
	// receives nuclear risk1 (100):120/320*100 truncates to37, not source6.
	if !available || !result.Complete || result.Percent != 37 {
		t.Fatalf("retargeted nuclear risk=%+v %v", result, available)
	}
	aggregate, available := model.StrategicAtRiskValue("")
	if !available || aggregate != result {
		t.Fatal("all-opponents sentinel was not safely aggregated")
	}
	*input.Cities[1].NuclearSafe = true
	*input.Weapons[0].NuclearCount = 0
	repeated, _ := model.StrategicAtRiskValue("enemy")
	if repeated != result {
		t.Fatal("strategic analysis aliases caller pointers")
	}
}
func TestObserverStrategicRiskUnknownCountsAndProtectionStayExplicit(t *testing.T) {
	input := riskAnalysisFixture()
	input.Weapons = []AnalysisWeapons{{PlayerID: "enemy", NuclearCount: analysisNumber(0), Complete: false}}
	model, err := NewObserverAnalysis(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	result, available := model.StrategicAtRiskValue("")
	if !available || result.Complete || result.Percent != 6 {
		t.Fatalf("observed zero is not a complete foreign arsenal: %+v %v", result, available)
	}
	*input.Weapons[0].NuclearCount = 1
	model, err = NewObserverAnalysis(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	if _, available := model.StrategicAtRiskValue("enemy"); available {
		t.Fatal("missing own defense fabricated")
	}
	input.Weapons[0].NuclearCount = nil
	model, err = NewObserverAnalysis(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	if _, available := model.StrategicAtRiskValue(""); available {
		t.Fatal("unknown stockpile became zero")
	}
	if _, available := model.StrategicAtRiskValue("unknown"); available {
		t.Fatal("uncontacted arsenal consulted")
	}
}
func TestObserverStrategicRiskDoesNotCertifyEstimatedConventionalInputs(t *testing.T) {
	input := riskAnalysisFixture()
	input.Forces[1].Estimated = true
	input.Weapons = []AnalysisWeapons{{PlayerID: "enemy", NuclearCount: analysisNumber(0), Complete: true}}
	model, err := NewObserverAnalysis(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	result, available := model.StrategicAtRiskValue("enemy")
	if !available || result.Complete {
		t.Fatalf("estimated conventional threat certified as complete: %+v %v", result, available)
	}
}

func TestObserverStrategicRiskAggregatesOnlyContactedHostiles(t *testing.T) {
	input := riskAnalysisFixture()
	for index := range input.Cities {
		input.Cities[index].NuclearSafe = analysisBool(false)
	}
	input.Relations = append(input.Relations, AnalysisRelation{PlayerID: "enemy-two", Contact: true})
	input.Weapons = []AnalysisWeapons{{PlayerID: "enemy", NuclearCount: analysisNumber(1), Complete: true}, {PlayerID: "enemy-two", NuclearCount: analysisNumber(1), Complete: true}, {PlayerID: "unknown"}}
	model, err := NewObserverAnalysis(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	aggregate, available := model.StrategicAtRiskValue("")
	if !available || aggregate.Percent != 37 || !aggregate.Complete {
		t.Fatalf("contact-gated aggregate=%+v %v", aggregate, available)
	}
	input.Weapons = input.Weapons[:1]
	model, err = NewObserverAnalysis(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	if _, available := model.StrategicAtRiskValue(""); available {
		t.Fatal("missing contacted hostile inventory silently became zero")
	}
	var empty ObserverAnalysis
	if _, available := empty.StrategicAtRiskValue(""); available {
		t.Fatal("zero-value analysis fabricated strategic risk")
	}
}

func TestObserverStrategicRiskAdmission(t *testing.T) {
	for _, stock := range [][]AnalysisWeapons{{{PlayerID: "missing", NuclearCount: analysisNumber(0)}}, {{PlayerID: "enemy", NuclearCount: analysisNumber(-1)}}, {{PlayerID: "enemy", Complete: true}}, {{PlayerID: "enemy"}, {PlayerID: "enemy"}}} {
		input := riskAnalysisFixture()
		input.Weapons = stock
		if _, err := NewObserverAnalysis(context.Background(), input); err == nil {
			t.Fatal("invalid stockpile intelligence accepted")
		}
	}
}
