package engine

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"reflect"
	"testing"
)

func TestCapturedAllCitiesOpensOnActorRecords(t *testing.T) {
	path := os.Getenv("CTP_ECONOMY_RUN_ENTRY_CAPTURE")
	if path == "" {
		t.Skip("set captured BeginAllCities FIFO input")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var input State
	if err := json.Unmarshal(b, &input); err != nil {
		t.Fatal(err)
	}
	makeSession := func() *nativeSourceResolutionSession {
		state, err := copyOwnedStateFields(input)
		if err != nil {
			t.Fatal(err)
		}
		runtime, err := runtimeRulesForState(state)
		if err != nil {
			t.Fatal(err)
		}
		return &nativeSourceResolutionSession{state: &state, runtime: runtime, ctx: context.Background(), actor: state.NativeSourceTurn.Actor, purpose: nativeParticipantExecute, processing: true}
	}
	cold, hot := makeSession(), makeSession()
	hot.sources.actorWriter = new(LockedActorWriter)
	before := *hot.state
	if len(before.Units) == 0 {
		t.Fatal("capture requires occupied unit roster")
	}
	var coldWriter, hotWriter economyCallbackWriter
	if err := cold.runEconomyCallback(NativeSourceCallbackBeginAllCities, callbackNeedsAdmission, &coldWriter); err != nil {
		t.Fatal(err)
	}
	if err := hot.runEconomyCallback(NativeSourceCallbackBeginAllCities, callbackNeedsAdmission, &hotWriter); err != nil {
		t.Fatal(err)
	}
	if coldWriter != hotWriter || !sameActorStorage(reflect.ValueOf(*cold.state), reflect.ValueOf(*hot.state)) {
		t.Fatal("first callback diverged, including successor admission")
	}
	if &before.Units[0] != &hot.state.Units[0] {
		t.Fatal("country counter reset recopied the unmodified physical unit roster")
	}
	t.Run("traced entry is not a successor proof", func(t *testing.T) {
		h := makeSession()
		h.sources.actorWriter = new(LockedActorWriter)
		prev := &aiObservationTrace{production: []AIProductionObservation{{Operation: "earlier"}}}
		h.state.AIObservationTrace = prev
		unit := &h.state.Units[0]
		var w economyCallbackWriter
		if err := h.runEconomyCallback(NativeSourceCallbackBeginAllCities, callbackNeedsAdmission, &w); err != nil {
			t.Fatal(err)
		}
		if w.fixed || &h.state.Units[0] != unit {
			t.Fatal("traced run must use record entry without admitting its successor")
		}
		h.state.AIObservationTrace.production[0].Operation = "new"
		if prev.production[0].Operation != "earlier" {
			t.Fatal("traced entry published a borrowed observation")
		}
	})
	t.Run("late refusal after country counter writes", func(t *testing.T) {
		h := makeSession()
		h.sources.actorWriter = new(LockedActorWriter)
		h.state.NativeSourceTurn.Generation = math.MaxUint64
		h.state.NativeSourceTurn.Events.Current.CallbackFrameGeneration = math.MaxUint64
		before, err := copyOwnedStateFields(*h.state)
		if err != nil {
			t.Fatal(err)
		}
		var w economyCallbackWriter
		err = h.runEconomyCallback(NativeSourceCallbackBeginAllCities, callbackNeedsAdmission, &w)
		if err != ErrNativeSourceFrameUnavailable || w.fixed || !sameActorStorage(reflect.ValueOf(before), reflect.ValueOf(*h.state)) {
			t.Fatalf("late all-cities refusal changed counters or admitted successor: %v", err)
		}
	})
}
