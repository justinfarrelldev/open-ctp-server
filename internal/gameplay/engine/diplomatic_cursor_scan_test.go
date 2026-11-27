package engine

import "testing"

func TestDiplomaticCursorScanResolvesEachActorOnce(t *testing.T) {
	s := capturedBatchState(t)
	r, e := runtimeRulesForState(s)
	if e != nil {
		t.Fatal(e)
	}
	scan := participantValidationRead{state: &s, runtime: r}
	var actor string
	for _, row := range s.NativeDiplomacy.Actors {
		if row.Self != nil && row.Self.Callback != nil {
			actor = row.PlayerID
			break
		}
	}
	if actor == "" {
		t.Fatal("no self regard")
	}
	var cursor *NativeParticipantCursor
	if n := testing.AllocsPerRun(5, func() {
		c, e := scan.cursor(actor)
		if e != nil || c == nil || c.PlayerID != actor {
			t.Fatal(c, e)
		}
		cursor = c
	}); n != 0 {
		t.Fatal("revalidated unchanged actor", n)
	}
	if other, e := scan.cursor("absent"); e != nil || other != nil {
		t.Fatal("used another actor's cursor")
	}
	v := cursor.Invocation
	cursor.Invocation = 0
	fresh := participantValidationRead{state: &s, runtime: r}
	if _, e := fresh.cursor(actor); e == nil {
		t.Fatal("reused stale cursor across scans")
	}
	cursor.Invocation = v
}
