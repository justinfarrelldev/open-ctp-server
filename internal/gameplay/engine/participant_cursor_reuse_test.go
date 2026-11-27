package engine

import "testing"

func TestNationRosterUsesSameReadAsDiplomaticRows(t *testing.T) {
	s := capturedBatchState(t)
	r, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	scan := participantValidationRead{state: &s, runtime: r}
	if err := scan.validateDiplomaticParticipants(); err != nil {
		t.Fatal(err)
	}
	for _, nation := range s.Nations {
		if c := nation.NativeParticipant; c != nil && scan.actors[c.PlayerID] == nil {
			t.Fatalf("fixture has no admitted cursor for %s", c.PlayerID)
		}
	}
	if n := testing.AllocsPerRun(3, func() {
		if err := scan.validateParticipantCursors(); err != nil {
			t.Fatal(err)
		}
	}); n != 0 {
		t.Fatalf("reopened participant cursor after diplomatic scan: %v allocations", n)
	}
	// A new admission must not reuse the preceding read.
	for i := range s.Nations {
		if c := s.Nations[i].NativeParticipant; c != nil {
			c.Invocation = 0
			break
		}
	}
	if err := validateNativeParticipantCursors(s, r); err == nil {
		t.Fatal("foreign cursor accepted")
	}
}
