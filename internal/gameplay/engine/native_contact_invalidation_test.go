package engine

import "testing"

func TestUnjoinedVisionDoesNotForgetEstablishedContacts(t *testing.T) {
	a, b, c := 1, 2, 0
	ab, ba, none := uint32(1<<b), uint32(1<<a), uint32(0)
	s := State{Players: []Player{{ID: "a", NationID: "na", NativeIndex: &a}, {ID: "b", NationID: "nb", NativeIndex: &b}, {ID: "neutral", NationID: "nc", NativeIndex: &c}}, Nations: []Nation{{ID: "na", NativeParticipant: &NativeParticipantCursor{ContactedPlayers: &ab}}, {ID: "nb", NativeParticipant: &NativeParticipantCursor{ContactedPlayers: &ba}}, {ID: "nc", NativeParticipant: &NativeParticipantCursor{ContactedPlayers: &none}}}, Units: []Unit{{OwnerID: "a"}, {OwnerID: "b"}}}
	invalidateNativeContactsForUnjoinedVision(&s, "a")
	for _, n := range s.Nations {
		if n.NativeParticipant.ContactedPlayers == nil {
			t.Fatalf("forgot %s despite no possible first contact", n.ID)
		}
	}
}

func TestEstablishContactPreservesPriorMutualDiscovery(t *testing.T) {
	a, b := 1, 2
	ab, ba := uint32(1<<b), uint32(1<<a)
	s := State{Players: []Player{{ID: "a", NationID: "na", NativeIndex: &a, Lifecycle: PlayerActive}, {ID: "b", NationID: "nb", NativeIndex: &b, Lifecycle: PlayerActive}}, Nations: []Nation{{ID: "na", NativeParticipant: &NativeParticipantCursor{ContactedPlayers: &ab}}, {ID: "nb", NativeParticipant: &NativeParticipantCursor{ContactedPlayers: &ba}}}}
	if _, _, err := establishContact(&s, "a", contactPayload{TargetPlayerID: "b"}); err != nil {
		t.Fatal(err)
	}
	if !nativeDirectionalContactEstablished(s, "a", "b") || !nativeDirectionalContactEstablished(s, "b", "a") {
		t.Fatal("ordinary introduction erased both discovery histories")
	}
	s.Nations[1].NativeParticipant.ContactedPlayers = nil
	if _, _, err := establishContact(&s, "a", contactPayload{TargetPlayerID: "b"}); err != nil {
		t.Fatal(err)
	}
	if !nativeDirectionalContactEstablished(s, "a", "b") || s.Nations[1].NativeParticipant.ContactedPlayers != nil {
		t.Fatal("asymmetric discovery lost known direction or invented reverse history")
	}
}
