package engine

import (
	"encoding/json"
	"os"
	"testing"
)

func establishedSlotState(t *testing.T) State {
	t.Helper()
	path := os.Getenv("CTP_ESTABLISHED_MOVE_CAPTURE")
	if path == "" {
		t.Skip("set rev97 established capture")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var s State
	if err = json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	return s
}
func TestEstablishedArmyAgentSlotSharesItsActorRead(t *testing.T) {
	s := establishedSlotState(t)
	r, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range s.Players {
		if p.NativeIndex == nil {
			continue
		}
		w := s.NativeSourceTurn.Scheduler.Slots[*p.NativeIndex].Work
		if w == nil || len(w.AgentDeaths) == 0 || w.Classes == nil {
			continue
		}
		v := newNativeSchedulerReferenceValidator(s, p.ID, r)
		run := func() {
			if err := v.validateArmyAgents(w); err != nil {
				t.Fatal(err)
			}
		}
		cold := testing.AllocsPerRun(3, func() { v = newNativeSchedulerReferenceValidator(s, p.ID, r); run() })
		warm := testing.AllocsPerRun(3, run)
		if cold-warm < 10 {
			t.Fatalf("cold %.0f warm %.0f: no actor read amortized", cold, warm)
		}
		changed := *w
		classes := *w.Classes
		classes.Callback.Actor = "foreign"
		changed.Classes = &classes
		if v.validateArmyAgents(&changed) == nil {
			t.Fatal("skipped actual class reference")
		}
		t.Logf("%s cold %.0f warm %.0f", p.ID, cold, warm)
		return
	}
	t.Fatal("no slot with archived deaths")
}
