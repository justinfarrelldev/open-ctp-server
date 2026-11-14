package engine

import (
	"bytes"
	"testing"
)

func TestDiplomaticProtocolParentGoldReceiptCannotExceedSourceInt32(t *testing.T) {
	state := nativeGoldFixture(t)
	state.Nations[1].Gold = 2147483647
	state = applyNativeDiplomaticFixture(t, state, "player-a", CommandProposeAgreement, `{"proposal_id":"dip:1:2:1","target_player_id":"player-b","kind":"offer-give-gold","argument":{"gold":1}}`)
	command := fixtureCommand()
	command.ActorPlayerID = "player-b"
	command.Type = CommandRespondAgreement
	command.Payload = []byte(`{"proposal_id":"dip:1:2:1","accept":true}`)
	before, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	if _, events, _, err := Apply(state, command, state.Rules, fixtureSources()); err == nil || events != nil {
		t.Fatal("native gold recipient exceeded source signed32")
	}
	after, err := CanonicalStateJSON(state)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("overflow payment published partial protocol/balance", err)
	}
}

func TestDiplomaticProtocolParentTwoStageDepartureRetiresPendingNuclearBeforePoolRemoval(t *testing.T) {
	state := followNativeDestroyFixture(t, diplomaticNuclearIntentFixture(t), "player-a", "player-b")
	before := nativeParticipantPolicy(&state, "player-a").NuclearAttempts
	if len(before) != 1 || before[0].Status != "pending" {
		t.Fatal("missing genuine pending intent", before)
	}
	if _, err := nativePhysicalUnitDeparting(&state, "weapon"); err != nil {
		t.Fatal("shared root-before-cargo departure", err)
	}
	if _, present := unitByID(state, "weapon"); !present {
		t.Fatal("departure removed pool row before final phase")
	}
	after := nativeParticipantPolicy(&state, "player-a").NuclearAttempts[0]
	if after.Status != "cancelled" || after.EndedTurn == nil || *after.EndedTurn != state.Phase.Turn {
		t.Fatal("two-stage death retained unit lifetime permission", after)
	}
}

func TestDiplomaticProtocolParentCanonicalRootCannotBeOverridden(t *testing.T) {
	state, program := diplomaticProtocolFixture(t)
	state, err := InitializeDiplomaticProtocol(state, program)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	for _, prefix := range []string{`"diplomatic_protocol":null,"diplomatic_protocol":{`, `"DIPLOMATIC_PROTOCOL":null,"diplomatic_protocol":{`} {
		forged := bytes.Replace(raw, []byte(`"diplomatic_protocol":{`), []byte(prefix), 1)
		if bytes.Equal(raw, forged) {
			t.Fatal("test did not change root")
		}
		if _, err := DecodeCanonicalStateJSON(forged); err == nil {
			t.Fatal("duplicate/aliased protocol authority admitted", prefix)
		}
	}
}
