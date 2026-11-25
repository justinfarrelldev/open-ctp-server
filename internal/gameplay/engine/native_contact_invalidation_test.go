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
