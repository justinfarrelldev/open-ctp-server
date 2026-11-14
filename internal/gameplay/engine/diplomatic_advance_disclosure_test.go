package engine

import (
	"encoding/json"
	"testing"
)

// A named advance in a REQUEST, stop promise or receiver-authored counter is
// not intelligence. Only a provider-authored validated OFFER or completed
// ordinary transfer supplies a recipient-scoped source proof.
func TestNativeDirectedAdvanceDisclosureActualProviderOfferAndReplacedRef(t *testing.T) {
	s := diplomaticAdvanceFixture(t)
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandProposeAgreement, `{"proposal_id":"dip:1:2:1","target_player_id":"player-b","kind":"offer-give-advance","advance_id":"Z"}`)
	i, err := NewInspector(s)
	if err != nil {
		t.Fatal(err)
	}
	own := i.OwnNativeDiplomacy("player-b")
	if len(own.DirectedAdvances) != 1 {
		t.Fatal("actual validated directed offer was not disclosed")
	}
	ref := own.DirectedAdvances[0]
	if err := ValidateNativeDirectedAdvanceDisclosure(s, "player-b", ref); err != nil {
		t.Fatal(err)
	}
	if err := ValidateNativeDirectedAdvanceDisclosure(s, "player-a", ref); err == nil {
		t.Fatal("provider's own knowledge became foreign intelligence permission")
	}
	raw, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	s, err = DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateNativeDirectedAdvanceDisclosure(s, "player-b", ref); err != nil {
		t.Fatal("restart lost actual source proof", err)
	}
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandProposeAgreement, `{"proposal_id":"dip:1:2:2","target_player_id":"player-b","kind":"offer-give-advance","advance_id":"Z"}`)
	if err := ValidateNativeDirectedAdvanceDisclosure(s, "player-b", ref); err == nil {
		t.Fatal("new same-tech negotiation resurrected retired proof")
	}
}
func TestNativeDirectedAdvanceDisclosureCounterAndRequestCannotForgeOwnership(t *testing.T) {
	s := diplomaticAdvanceFixture(t)
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandProposeAgreement, `{"proposal_id":"dip:1:2:1","target_player_id":"player-b","kind":"request-give-advance","advance_id":"A"}`)
	s = applyNativeDiplomaticFixture(t, s, "player-b", CommandCounterAgreement, `{"proposal_id":"dip:1:2:1","second":{"kind":"offer-give-advance","advance_id":"A"}}`)
	i, err := NewInspector(s)
	if err != nil {
		t.Fatal(err)
	}
	if len(i.OwnNativeDiplomacy("player-a").DirectedAdvances) != 0 || len(i.OwnNativeDiplomacy("player-b").DirectedAdvances) != 0 {
		t.Fatal("unfunded request/counter manufactured ownership intelligence")
	}
	// A new genuine provider OFFER is validated against its actual own reserves.
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandProposeAgreement, `{"proposal_id":"dip:1:2:2","target_player_id":"player-b","kind":"offer-give-advance","advance_id":"Z"}`)
	i, err = NewInspector(s)
	if err != nil {
		t.Fatal(err)
	}
	ref := i.OwnNativeDiplomacy("player-b").DirectedAdvances[0]
	for _, bad := range []string{"game", "provider", "recipient", "advance", "generation", "stage", "term"} {
		raw, _ := json.Marshal(ref)
		var changed NativeDirectedAdvanceDisclosure
		if err := json.Unmarshal(raw, &changed); err != nil {
			t.Fatal(err)
		}
		switch bad {
		case "game":
			changed.GameID++
		case "provider":
			changed.ProviderID = "third"
		case "recipient":
			changed.RecipientID = "third"
		case "advance":
			changed.AdvanceID = "A"
		case "generation":
			changed.Generation++
		case "stage":
			changed.SourceStage = "accepted"
		case "term":
			changed.TermIndex = 1
		}
		if err := ValidateNativeDirectedAdvanceDisclosure(s, "player-b", changed); err == nil {
			t.Fatal("forged directed proof accepted", bad)
		}
	}
}
