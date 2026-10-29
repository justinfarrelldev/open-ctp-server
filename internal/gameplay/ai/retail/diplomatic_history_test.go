package retail

import "testing"

func TestOwnDiplomaticClocksRetainSourceSentinelsAndWideElapsedAges(t *testing.T) {
	// AgreementMatrix::TurnsSinceLastWar/TurnsAtWar and Foreigner age getters.
	// AI-025 excludes signed16 round/age narrowing, not the elapsed-age semantics.
	history := DiplomaticHistoryFacts{WarActive: true, WarStart: analysisNumber(40000), WarEnd: analysisNumber(-1), LastHotwarAttackRound: analysisNumber(40001)}
	clocks, err := ObserveDiplomaticClocks(70000, history)
	if err != nil || clocks.TurnsAtPeace == nil || *clocks.TurnsAtPeace != 0 || clocks.TurnsAtWar == nil || *clocks.TurnsAtWar != 30000 || clocks.LastHotwarAttackAge == nil || *clocks.LastHotwarAttackAge != 29999 {
		t.Fatalf("wide active clocks=%+v %v", clocks, err)
	}
	history.WarActive = false
	history.WarEnd = analysisNumber(50000)
	history.LastHotwarAttackRound = analysisNumber(-1)
	clocks, err = ObserveDiplomaticClocks(100000, history)
	if err != nil || *clocks.TurnsAtPeace != 50000 || *clocks.TurnsAtWar != -1 || *clocks.LastHotwarAttackAge != 9999 {
		t.Fatal("ended/never-attack clock source semantics narrowed or changed")
	}
	history = DiplomaticHistoryFacts{WarStart: analysisNumber(-1), WarEnd: analysisNumber(-1)}
	clocks, err = ObserveDiplomaticClocks(100000, history)
	if err != nil || *clocks.TurnsAtPeace != -1 || clocks.LastHotwarAttackAge != nil {
		t.Fatal("never-war or unknown attack memory became known zero")
	}
	history.WarStart = analysisNumber(40000)
	history.WarEnd = analysisNumber(50000)
	clocks, err = ObserveDiplomaticClocks(100000, history)
	if err != nil {
		t.Fatal(err)
	}
	*history.WarEnd = 99999
	if *clocks.TurnsAtPeace != 50000 {
		t.Fatal("derived clocks alias history pointers")
	}
}
func TestOwnColdwarClockUsesTheSameWideSourceElapsedAge(t *testing.T) {
	clocks, err := ObserveDiplomaticClocks(100000, DiplomaticHistoryFacts{LastColdwarAttackRound: analysisNumber(10)})
	if err != nil || clocks.LastColdwarAttackAge == nil || *clocks.LastColdwarAttackAge != 99990 {
		t.Fatal("coldwar elapsed age narrowed or treated as absolute round")
	}
	clocks, err = ObserveDiplomaticClocks(100000, DiplomaticHistoryFacts{LastColdwarAttackRound: analysisNumber(-1)})
	if err != nil || *clocks.LastColdwarAttackAge != 9999 {
		t.Fatal("coldwar never-attacked sentinel lost")
	}
}

func TestOwnDiplomaticClocksUnknownAndContradictoryHistory(t *testing.T) {
	clocks, err := ObserveDiplomaticClocks(100, DiplomaticHistoryFacts{})
	if err != nil || clocks.TurnsAtPeace != nil || *clocks.TurnsAtWar != -1 || clocks.LastHotwarAttackAge != nil {
		t.Fatal("unknown prior war/attack history fabricated")
	}
	for _, history := range []DiplomaticHistoryFacts{{WarActive: true, PeaceActive: true}, {WarActive: true, WarStart: analysisNumber(-1)}, {WarStart: analysisNumber(90), WarEnd: analysisNumber(80)}, {LastHotwarAttackRound: analysisNumber(101)}} {
		if _, err := ObserveDiplomaticClocks(100, history); err == nil {
			t.Fatal("contradictory/future own history admitted")
		}
	}
}
