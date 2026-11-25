package engine

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeFieldBattleAdmissionIgnoresDistantCities(t *testing.T) {
	script, err := rules.CompileCombatModifierAbsence("script.slc", func(string) ([]byte, error) { return []byte("// no additional battle callbacks\n"), nil })
	if err != nil {
		t.Fatal(err)
	}
	base, neutral := 1, 0
	state := State{
		NativeSourceTurn: &NativeSourceTurnState{Events: &NativeSourceEventFrontier{LegacyTriggerLinkVersion: NativeLegacySlicLinkVersion}},
		Players:          []Player{{ID: "human", NativeIndex: &base, Controller: ControllerHuman}, {ID: "neutral", NativeIndex: &neutral, Controller: ControllerAI}},
		Cities:           []City{{ID: "capital", TileID: "far", OwnerID: "human"}},
		Tiles:            []Tile{{ID: "field"}, {ID: "far", X: 8}},
	}
	rt := &rules.RuntimeRules{NativeSourceEventsVersion: rules.NativeSourceEventsVersion, CombatModifierAbsence: script}
	target := &preparedArmyCombatTarget{attackers: &Army{OwnerID: "human"}, defenderOwner: "neutral", tileID: "field"}
	if err := nativeCellCombatBodyInputs(state, target, rt); err != nil {
		t.Fatalf("unrelated capital blocked a field battle: %v", err)
	}
	state.Players[0].Controller = ControllerAI
	if err := nativeCellCombatBodyInputs(state, target, rt); err == nil {
		t.Fatal("AI entered the human physical combat body")
	}
	state.Players[0].Controller = ControllerHuman
	state.Cities[0].TileID = "field"
	if err := nativeCellCombatBodyInputs(state, target, rt); err == nil {
		t.Fatal("field-battle entry accepted an unjoined city capture")
	}
}

func TestNativeFieldBattleRequiresEstablishedWar(t *testing.T) {
	war := &NativeSourceWarInterval{Start: NativeSourceWarDate{Round: 7}}
	if nativeFieldWarCanRecordBattle(war, false, 8) || nativeFieldWarCanRecordBattle(war, true, 7) {
		t.Fatal("peace or a same-round declaration bypassed the PRE penalty")
	}
	if !nativeFieldWarCanRecordBattle(war, true, 8) {
		t.Fatal("established war cannot reach field combat")
	}
	war.End = &NativeSourceWarDate{Round: 8}
	if nativeFieldWarCanRecordBattle(war, true, 9) {
		t.Fatal("an ended interval did not prove continuing war")
	}
}

func TestNativeFieldBattleDistinguishesKnownEmptyObligations(t *testing.T) {
	state := State{DiplomaticProtocol: &DiplomaticProtocolState{Pacts: []DiplomaticPact{}, Commitments: &NativeDiplomaticCommitments{Rows: []NativeDiplomaticCommitment{}}}}
	if nativeFieldBattleHasObligations(state, "a", "b") {
		t.Fatal("known empty pacts unnecessarily block a battle")
	}
	state.DiplomaticProtocol.Pacts = []DiplomaticPact{{A: "a", B: "b", Kind: "pollution-pact"}}
	if !nativeFieldBattleHasObligations(state, "a", "b") {
		t.Fatal("live pact violation cannot be treated as hotwar history only")
	}
	state.DiplomaticProtocol.Pacts = nil
	if !nativeFieldBattleHasObligations(state, "a", "b") {
		t.Fatal("missing older pact data treated as complete empty history")
	}
}

func TestEndingCeasefireDoesNotRecordAnAttack(t *testing.T) {
	s := nativeSourceAIRecipientWindowFixture()
	s.DiplomaticProtocol.Pacts = []DiplomaticPact{{A: "recipient", B: "sender", Kind: "ceasefire"}}
	for i := range s.NativeDiplomacy.Actors {
		s.NativeDiplomacy.Actors[i].Hotwar = newNativeDiplomaticHotwarHistory()
	}
	endNativeDiplomaticPactsForWar(&s, "sender", "recipient")
	if NativeDiplomaticPactActive(s, "sender", "recipient", "ceasefire") {
		t.Fatal("still active")
	}
	for _, pair := range [][2]string{{"sender", "recipient"}, {"recipient", "sender"}} {
		row := nativeDiplomaticParticipantFor(&s, pair[0])
		if age := nativeSourceLastHotwarAttackAge(s, *row, pair[1]); age == nil || *age != 9999 {
			t.Fatal("declaration changed actual attack history", pair)
		}
	}
}

func TestOrdinaryHotAttackWithoutClockInvalidatesOnlyVictimDate(t *testing.T) {
	s := nativeSourceAIRecipientWindowFixture()
	for i := range s.NativeDiplomacy.Actors {
		s.NativeDiplomacy.Actors[i].Hotwar = newNativeDiplomaticHotwarHistory()
	}
	recordDiplomaticHotAttack(&s, "sender", "recipient")
	victim := nativeDiplomaticParticipantFor(&s, "recipient")
	if victim.Hotwar.Attacks[1] != nil || *nativeDiplomaticParticipantFor(&s, "sender").Hotwar.Attacks[2] != -1 {
		t.Fatal("a real attack without a selected clock left false or reciprocal attack history")
	}
}
