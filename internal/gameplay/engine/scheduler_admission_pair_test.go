package engine

import "testing"

func TestPrimaryRosterAdmissionChecksWorkOnce(t *testing.T) {
	s := beginSchedulerCapture(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	cold := testing.AllocsPerRun(4, func() {
		_, err := CurrentNativeSourceCallbackReference(*s.state, s.actor, NativeSourceCallbackBeginScheduler)
		check(err)
		_, err = SourceActorArmyRoster(*s.state, s.actor)
		check(err)
		_, err = SourceActorUnitRoster(*s.state, s.actor)
		check(err)
		check(validateNativeSourceSchedulerWork(*s.state, s.runtime))
	})
	got := testing.AllocsPerRun(4, func() { _, _, err := s.primaryRosterAdmission(); check(err) })
	t.Logf("primary roster ingress %.0f vs %.0f allocations", got, cold)
	if got >= cold {
		t.Fatal("duplicate work scan")
	}
	s.state.NativeSourceTurn.Scheduler.Slots[31].NewGoals = []NativeSourceGoal{{}}
	if _, _, err := s.primaryRosterAdmission(); err == nil {
		t.Fatal("ignored damaged unrelated slot")
	}
}
