package retail

import (
	"context"
	"testing"
)

func analysisNumber(value int64) *int64 { return &value }
func analysisRelations() []AnalysisRelation {
	return []AnalysisRelation{{PlayerID: "own", Allied: true, Neutral: true}, {PlayerID: "ally", Contact: true, Allied: true, Neutral: true}, {PlayerID: "enemy", Contact: true}, {PlayerID: "neutral", Contact: true, Neutral: true}, {PlayerID: "unknown"}}
}
func TestObserverAnalysisThreatValueAndContactGates(t *testing.T) {
	// Source: BeginTurn/GetThreat/GetPower/GetEnemyValue/GetAlliedValue.
	// AI-001 contact/observer admission is applied consistently to extrema/values.
	// AI-016 value maxima use VALUE grids, not the mistaken threat-grid fields.
	input := AnalysisObservation{ViewerID: "own", Grid: AnalysisGridConfig{Width: 4, Height: 1, Resolution: 1}, Relations: analysisRelations(), Forces: []AnalysisForce{
		{ID: "self", OwnerID: "own", X: 0, Y: 0, Attack: 100, Value: 200},
		{ID: "friend", OwnerID: "ally", X: 1, Y: 0, Attack: 50, Value: 100},
		{ID: "foe", OwnerID: "enemy", X: 3, Y: 0, Attack: 80, Value: 500},
		{ID: "peace", OwnerID: "neutral", X: 2, Y: 0, Attack: 1000, Value: 900},
		{ID: "uncontacted", OwnerID: "unknown", X: 2, Y: 0, Attack: 2000, Value: 2000},
	}}
	model, err := NewObserverAnalysis(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	at, ok := model.At(0, 0)
	if !ok || at.Threat != 0 || at.Power != 116 || at.AlliedValue != 232 || at.EnemyValue != 0 {
		t.Fatalf("origin=%+v", at)
	}
	at, ok = model.At(2, 0)
	if !ok || at.Threat != 25 || at.Power != 16 || at.EnemyValue != 164 {
		t.Fatalf("near enemy=%+v", at)
	}
	maxima := model.Maxima()
	if maxima.Threat != 80 || maxima.Power != 150 || maxima.EnemyValue != 500 || maxima.AlliedValue != 300 {
		t.Fatalf("maxima=%+v", maxima)
	}
	if _, ok := model.At(4, 0); ok {
		t.Fatal("invalid analysis query accepted")
	}
	input.Forces[0].Attack = 999
	if at, _ := model.At(0, 0); at.Power != 116 {
		t.Fatal("analysis aliases observation")
	}
}
func riskAnalysisFixture() AnalysisObservation {
	return AnalysisObservation{ViewerID: "own", Grid: AnalysisGridConfig{Width: 4, Height: 1, Resolution: 1}, Relations: analysisRelations(), Forces: []AnalysisForce{{ID: "self", OwnerID: "own", Attack: 100, Value: 200}, {ID: "foe", OwnerID: "enemy", X: 3, Attack: 1000, Value: 100}}, Cities: []AnalysisCity{
		// Highest risk is first; the last city's zero risk must NOT become the
		// MostAtRiskCity return (AI-016 fixes the source's last-ratio bug).
		{ID: "far", OwnerID: "own", X: 3, Value: analysisNumber(20), Metrics: &AnalysisCityMetrics{Production: 30, Growth: 10, Commerce: 5, Happiness: 80.5}},
		{ID: "near", OwnerID: "own", X: 0, Value: analysisNumber(100), Metrics: &AnalysisCityMetrics{Production: 10, Growth: 30, Commerce: 5, Happiness: 70.5}},
	}}
}
func TestObserverAnalysisAlliedAndNeutralRegardAreIndependent(t *testing.T) {
	// Source: TestAlliedRegard ORs alliance/military-pact membership, whereas
	// TestEffectiveRegard(NEUTRAL) is a separate predicate. Do not collapse them.
	input := AnalysisObservation{ViewerID: "own", Grid: AnalysisGridConfig{Width: 1, Height: 1, Resolution: 1}, Relations: []AnalysisRelation{{PlayerID: "own", Allied: true, Neutral: true}, {PlayerID: "other", Contact: true, Allied: true, Neutral: false}}, Forces: []AnalysisForce{{ID: "known", OwnerID: "other", Attack: 100, Value: 50}}}
	model, err := NewObserverAnalysis(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	got := model.Maxima()
	if got.Power != 100 || got.Threat != 100 || got.AlliedValue != 50 || got.EnemyValue != 50 {
		t.Fatalf("independent regard predicates collapsed: %+v", got)
	}
}

func TestObserverAnalysisOwnRanksAndRiskSelection(t *testing.T) {
	// Source: production/growth/commerce/happiness/threat/power rank functions,
	// CityAtRiskRatio/MostAtRiskCity. AI-001 excludes hidden global fallback;
	// AI-016 excludes integer-happiness extrema outside normalized rank bounds.
	input := riskAnalysisFixture()
	model, err := NewObserverAnalysis(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	far, ok := model.CityRanks("far")
	if !ok || far != (CityRanks{Production: 1, Growth: 0, Commerce: 0, Happiness: 1, Threat: 1, Power: 0}) {
		t.Fatalf("far ranks=%+v %v", far, ok)
	}
	near, ok := model.CityRanks("near")
	if !ok || near != (CityRanks{Production: 0, Growth: 1, Commerce: 0, Happiness: 0, Threat: 0, Power: 1}) {
		t.Fatalf("near ranks=%+v %v", near, ok)
	}
	ratio, ok := model.CityRisk("far", "")
	if !ok || ratio != 1 {
		t.Fatalf("undefended risk=%v %v", ratio, ok)
	}
	id, percent, ok := model.MostAtRiskCity("")
	if !ok || id != "far" || percent != 100 {
		t.Fatalf("selected risk=%s %d %v", id, percent, ok)
	}
	// Army+city value denominator=200+20+100=320; threatened city20 =>6%.
	value, ok := model.ConventionalAtRiskValuePercent("")
	if !ok || value != 6 {
		t.Fatalf("at-risk value=%d %v", value, ok)
	}
	if _, ok := model.CityRisk("near", "unknown"); ok {
		t.Fatal("uncontacted opponent intelligence admitted")
	}
	if _, ok := model.CityRisk("foreign", ""); ok {
		t.Fatal("foreign/missing city risk admitted")
	}
	input.Cities[0].Metrics.Production = 999
	*input.Cities[0].Value = 999
	if got, _ := model.CityRanks("far"); got != far {
		t.Fatal("analysis aliases metrics")
	}
}
func TestObserverAnalysisEqualRanksAndUnknownValues(t *testing.T) {
	// Single/equal own metrics must not query foreign global extrema. Missing
	// metrics and city values stay explicit, never evidence of zero actual value.
	input := riskAnalysisFixture()
	input.Cities = input.Cities[1:]
	input.Cities = append(input.Cities, AnalysisCity{ID: "foreign", OwnerID: "enemy", X: 3, Value: analysisNumber(1000000)})
	model, err := NewObserverAnalysis(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	ranks, ok := model.CityRanks("near")
	if !ok || ranks.Production != 0 || ranks.Growth != 0 || ranks.Commerce != 0 || ranks.Happiness != 1 {
		t.Fatalf("equal-own ranks=%+v", ranks)
	}
	input.Cities[0].Metrics = nil
	input.Cities[0].Value = nil
	model, err = NewObserverAnalysis(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := model.CityRanks("near"); ok {
		t.Fatal("missing own economic metrics fabricated")
	}
	if _, ok := model.ConventionalAtRiskValuePercent(""); ok {
		t.Fatal("missing own value masquerades as complete denominator")
	}
	if !model.Maxima().ValueIncomplete {
		t.Fatal("unknown value not explicit")
	}
}
func TestObserverAnalysisRiskRatioUsesOwnNotAlliedThreat(t *testing.T) {
	input := AnalysisObservation{ViewerID: "own", Grid: AnalysisGridConfig{Width: 1, Height: 1, Resolution: 1}, Relations: analysisRelations(), Forces: []AnalysisForce{{ID: "self", OwnerID: "own", Attack: 100}, {ID: "friend", OwnerID: "ally", Attack: 10000}, {ID: "foe", OwnerID: "enemy", Attack: 100}}, Cities: []AnalysisCity{{ID: "city", OwnerID: "own", Value: analysisNumber(10)}}}
	model, err := NewObserverAnalysis(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	ratio, ok := model.CityRisk("city", "enemy")
	if !ok || ratio != .2 {
		t.Fatalf("own-vs-ally risk=%v", ratio)
	}
}
func TestObserverAnalysisAdmissionAndCancellation(t *testing.T) {
	for _, change := range []func(*AnalysisObservation){
		func(o *AnalysisObservation) { o.ViewerID = "missing" }, func(o *AnalysisObservation) { o.Relations = append(o.Relations, o.Relations[0]) },
		func(o *AnalysisObservation) { o.Forces[0].OwnerID = "absent" }, func(o *AnalysisObservation) { o.Forces[0].Attack = -1 }, func(o *AnalysisObservation) { o.Forces[0].X = 9 },
		func(o *AnalysisObservation) { o.Cities[0].Metrics.Happiness = 1e99 }, func(o *AnalysisObservation) { o.Cities[0].Metrics.Production = -1 },
	} {
		input := riskAnalysisFixture()
		change(&input)
		if _, err := NewObserverAnalysis(context.Background(), input); err == nil {
			t.Fatal("invalid observer analysis admitted")
		}
	}
	ctx := &cancelAfterFirstCheck{Context: context.Background()}
	if _, err := NewObserverAnalysis(ctx, riskAnalysisFixture()); err == nil {
		t.Fatal("canceled analysis accepted")
	}
	empty := AnalysisObservation{ViewerID: "own", Grid: AnalysisGridConfig{Width: 1, Height: 1, Resolution: 1}, Relations: []AnalysisRelation{{PlayerID: "own", Allied: true, Neutral: true}}}
	model, err := NewObserverAnalysis(context.Background(), empty)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, ok := model.MostAtRiskCity(""); ok {
		t.Fatal("empty world invented at-risk city")
	}
	if _, ok := model.ConventionalAtRiskValuePercent(""); ok {
		t.Fatal("empty own-value denominator reported as known")
	}
}
