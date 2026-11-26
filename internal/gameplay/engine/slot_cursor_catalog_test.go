package engine

import "testing"

func TestSlotCursorCatalogStillValidatesCurrentCursor(t *testing.T) {
	s := establishedSlotState(t)
	r, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	prog, err := r.NativeController.Program()
	if err != nil {
		t.Fatal(err)
	}
	measure := func(scan bool) float64 {
		return testing.AllocsPerRun(10, func() {
			refs := newNativeSchedulerReferenceValidator(s, "account-13", r)
			if scan {
				refs.scanProgram = prog
			}
			if c, err := refs.readActorCursor(); err != nil || c == nil {
				t.Fatal(c, err)
			}
		})
	}
	cold, warm := measure(false), measure(true)
	t.Logf("prepared %.0f fresh %.0f", warm, cold)
	if warm >= cold {
		t.Fatal("reopened the same program")
	}
	p, _ := playerByIDValue(s, "account-13")
	n := nationForID(&s, p.NationID)
	n.NativeParticipant.Genesis.InitialStrategy.Base = "changed"
	refs := newNativeSchedulerReferenceValidator(s, p.ID, r)
	refs.scanProgram = prog
	if _, err := refs.readActorCursor(); err == nil {
		t.Fatal("stale cursor accepted with prepared catalog")
	}
}
