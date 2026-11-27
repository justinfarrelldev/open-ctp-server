package engine

import "testing"

// All three retained Begin observations inspect one actor during one synchronous
// pass, but have independent namespace and chronology guards.
func TestDiplomaticBeginChecksShareOnlyTheCursor(t *testing.T) {
	s := capturedBatchState(t)
	r, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	scan := participantValidationRead{state: &s, runtime: r}
	for _, row := range s.NativeDiplomacy.Actors {
		if row.WorldUnion == nil || row.WorldUnion.LastCheck == nil || row.LastAgreementCheck == nil || row.Incursion == nil {
			continue
		}
		n := testing.AllocsPerRun(5, func() {
			if e := scan.validateWorldUnion(row); e != nil {
				t.Fatal(e)
			}
			if e := scan.validateBeginCheck(row, row.LastAgreementCheck, NativeSourceCallbackDiplomatAgreements); e != nil {
				t.Fatal(e)
			}
			if e := scan.validateIncursion(row); e != nil {
				t.Fatal(e)
			}
		})
		if n > 0 {
			t.Fatalf("allocated %.0f times checking settled Begin observations", n)
		}
		ref := *row.LastAgreementCheck
		ref.EventSerial = s.NativeSourceTurn.Events.NextSerial
		if e := scan.validateBeginCheck(row, &ref, NativeSourceCallbackDiplomatAgreements); e == nil || e.Error() != "unbound source agreement check frontier" {
			t.Fatalf("lost live frontier: %v", e)
		}
		return
	}
	t.Fatal("no complete Begin observations")
}
