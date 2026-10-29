package retail

import "testing"

func TestObservedWarEnemySelectsActualFirstMinimumIncludingVeryStrong(t *testing.T) {
	// IsBestHotwarEnemy source starts at VERY_STRONG, so all-VERY_STRONG enemies
	// bypass selection. AI-024 picks a real first minimum and excludes unsupported
	// human/robot metagame targeting. Input order is explicit native observation order.
	opponents := []DiplomaticWarOpponent{{PlayerID: "first", AtWar: true, Relative: DiplomaticStrengthKnowledge{Known: true, Category: DiplomaticVeryStrong}}, {PlayerID: "second", AtWar: true, Relative: DiplomaticStrengthKnowledge{Known: true, Category: DiplomaticVeryStrong}}}
	selection, err := SelectObservedWarEnemy("own", opponents)
	if err != nil || !selection.Known || selection.PlayerID != "first" || !selection.Allows("first").Value || selection.Allows("second").Value {
		t.Fatalf("strongest-enemy sentinel bug retained: %+v %v", selection, err)
	}
	opponents[1].Relative.Category = DiplomaticWeak
	opponents[1].Relative.Estimated = true
	selection, err = SelectObservedWarEnemy("own", opponents)
	if err != nil || selection.PlayerID != "second" || !selection.Estimated {
		t.Fatal("source weakest-current-war predicate/estimate label lost")
	}
	opponents[0].AtWar = false
	opponents[1].AtWar = false
	selection, err = SelectObservedWarEnemy("own", opponents)
	if err != nil || !selection.Known || selection.PlayerID != "" || !selection.Allows("prospective").Value {
		t.Fatal("no-current-war source unrestricted-candidate result lost")
	}
}
func TestObservedWarEnemyUnknownAndActorAdmission(t *testing.T) {
	opponents := []DiplomaticWarOpponent{{PlayerID: "unknown", AtWar: true}, {PlayerID: "barbarian", AtWar: true, Barbarian: true, Relative: DiplomaticStrengthKnowledge{Known: true, Category: DiplomaticVeryWeak}}}
	selection, err := SelectObservedWarEnemy("own", opponents)
	if err != nil || selection.Known || selection.Allows("unknown").Known {
		t.Fatal("unknown enemy strength became a complete ranking")
	}
	opponents[0].PlayerID = "own"
	if _, err := SelectObservedWarEnemy("own", opponents); err == nil {
		t.Fatal("self war admitted through source wrong-loop-variable exclusion")
	}
	if _, err := SelectObservedWarEnemy("own", []DiplomaticWarOpponent{{PlayerID: "enemy"}, {PlayerID: "enemy"}}); err == nil {
		t.Fatal("duplicate observed enemy admitted")
	}
}
