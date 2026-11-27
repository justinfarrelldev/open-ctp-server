package engine

import "testing"

func TestParticipantValidationReadAcrossCityHistory(t *testing.T) {
	s := capturedBatchState(t)
	r, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	read := participantValidationRead{state: &s, runtime: r}
	if err := read.validateParticipantCursors(); err != nil {
		t.Fatal(err)
	}
	if read.program == nil {
		t.Fatal("roster did not admit its immutable program")
	}
	for _, city := range s.Cities {
		if city.NativeEconomy == nil || city.NativeEconomy.SourcePreProduction == nil {
			continue
		}
		if n := testing.AllocsPerRun(5, func() {
			if err := read.validateNativeCityPreProduction(city); err != nil {
				t.Fatal(err)
			}
		}); n != 0 {
			t.Fatal("reopened admitted city history", n)
		}
		economy := *city.NativeEconomy
		history := *economy.SourcePreProduction
		city.NativeEconomy, economy.SourcePreProduction = &economy, &history
		history.Callback.EventSerial = s.NativeSourceTurn.Events.NextSerial
		if err := read.validateNativeCityPreProduction(city); err == nil {
			t.Fatal("cached receipt frontier")
		}
		history.Callback.EventSerial--
		history.Callback.NativeIdentityHash = "foreign"
		if err := read.validateNativeCityPreProduction(city); err == nil {
			t.Fatal("cached receipt namespace")
		}
		return
	}
	t.Fatal("missing city history")
}

func TestParticipantValidationReadJoinsSchedulerLanes(t *testing.T) {
	s := capturedBatchState(t)
	r, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	read := participantValidationRead{state: &s, runtime: r}
	if err := read.validateNativeSourceSchedulerState(); err != nil {
		t.Fatal(err)
	}
	if len(read.actors) < 7 || read.program == nil {
		t.Fatalf("scheduler discarded its verified participants/program: %d actors", len(read.actors))
	}
}

func TestStandaloneSchedulerSweepDoesNotImportPriorRead(t *testing.T) {
	s := capturedBatchState(t)
	r, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	var output schedulerRowCursors
	if err := scanNativeSourceSchedulerWork(s, r, &output); err != nil {
		t.Fatal(err)
	}
	for _, c := range output {
		if c != nil {
			c.Version = "invalid"
			break
		}
	}
	if err := scanNativeSourceSchedulerWork(s, r, &output); err == nil {
		t.Fatal("standalone scheduler imported an invalid actor from its output")
	}
}

func TestParticipantValidationReadDoesNotAdmitAnotherRuntime(t *testing.T) {
	s := nativeProgressFixture(t)
	r, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	read := participantValidationRead{state: &s, runtime: r}
	if c, err := read.cursor("robot"); err != nil || c == nil {
		t.Fatalf("first admission: %v", err)
	}
	other, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	other.NativeController.Catalog[len(other.NativeController.Catalog)/2] ^= 1
	if c, err := read.forRuntime(other).cursor("robot"); err == nil || c != nil {
		t.Fatal("admission crossed runtime boundary")
	}
	// Mutable history still precedes the rules program in the admission order.
	nationForID(&s, nationForPlayer(s, "robot")).NativeParticipant.Invocation = 0
	fresh := participantValidationRead{state: &s, runtime: other}
	if _, err := fresh.cursor("robot"); err == nil || err.Error() != "invalid/unpinned native participant source cursor" {
		t.Fatalf("changed admission order: %v", err)
	}
}
