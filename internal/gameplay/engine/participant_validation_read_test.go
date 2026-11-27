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
		return
	}
	t.Fatal("missing city history")
}

func TestParticipantValidationReadChecksWarmCityHistory(t *testing.T) {
	s := nativeReadinessSourceEventState(t)
	if err := beginNativeSourceEvent(&s); err != nil {
		t.Fatal(err)
	}
	r := mustNativeBirthRuntime(t, s)
	ref, err := CurrentNativeSourceCallbackReference(s, "human", NativeSourceCallbackPlayerBegin)
	if err != nil {
		t.Fatal(err)
	}
	// Model a city history entry in this actor's admitted round and namespace.
	ref.EventKind, ref.Callback, ref.CallbackOrdinal = NativeSourceEventCityPreProduction, NativeSourceCallbackCityPreProduction, 0
	read := participantValidationRead{state: &s, runtime: r}
	validateReceipt := func(receipt NativeSourceCallbackReference) error {
		history := NativeCityPreProductionState{Version: NativeCityPreProductionVersion, CityID: "home", OwnerID: ref.Actor, Callback: receipt}
		city := City{ID: history.CityID, OwnerID: history.OwnerID, NativeEconomy: &NativeCityEconomyState{SourcePreProduction: &history}}
		return read.validateNativeCityPreProduction(city)
	}
	if err := validateReceipt(ref); err != nil {
		t.Fatal(err)
	}
	if read.actors[ref.Actor] == nil {
		t.Fatal("valid receipt did not warm actor admission")
	}
	t.Run("frontier", func(t *testing.T) {
		future := ref
		future.EventSerial = s.NativeSourceTurn.Events.NextSerial
		if err := validateReceipt(future); err == nil {
			t.Fatal("warm read accepted receipt at next serial")
		}
	})
	t.Run("identity", func(t *testing.T) {
		foreign := ref
		foreign.NativeIdentityHash = "foreign"
		if err := validateReceipt(foreign); err == nil {
			t.Fatal("warm read accepted foreign identity")
		}
	})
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
	session := unrankedMatchingFixture(t)
	s, r := *session.state, session.runtime
	var output schedulerRowCursors
	if err := scanNativeSourceSchedulerWork(s, r, &output); err != nil {
		t.Fatal(err)
	}
	cursor := nationForID(&s, "nation-normal").NativeParticipant
	if output[1] != cursor || cursor == nil {
		t.Fatal("missing scheduler admission for normal slot")
	}
	cursor.Version = "invalid"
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
