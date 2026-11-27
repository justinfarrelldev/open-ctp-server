package engine

import (
	"context"
	"math"
	"reflect"
	"testing"
)

// Compare the two real writers against independent, guarded callback trials.
// Exhaustion happens at finish, after production has already paid its ledger.
func TestEconomyWriterProductionSavepoint(t *testing.T) {
	for _, fail := range []bool{false, true} {
		session := queuedEconomyWriterFixture(t)
		s := session.state
		var writer economyCallbackWriter
		for _, kind := range []NativeSourceCallbackKind{NativeSourceCallbackCityPreProduction, NativeSourceCallbackBeginProduction} {
			if err := beginNativeSourceEvent(s); err != nil {
				t.Fatal(err)
			}
			if fail && kind == NativeSourceCallbackBeginProduction {
				s.NativeSourceTurn.Generation = math.MaxUint64
				s.NativeSourceTurn.Events.Current.CallbackFrameGeneration = math.MaxUint64
			}
			coldState := cloneStateForNormalization(*s)
			cold := *session
			cold.state = &coldState
			tiles := &s.Tiles[0]
			before := cloneStateForNormalization(*s)
			want := cold.runEconomyCallback(kind, callbackNeedsAdmission, nil)
			got := session.runEconomyCallback(kind, callbackNeedsAdmission, &writer)
			if (got == nil) != (want == nil) || got != nil && got.Error() != want.Error() || !reflect.DeepEqual(*s, coldState) {
				t.Fatalf("%s fail=%v hot=%v cold=%v", kind, fail, got, want)
			}
			if kind == NativeSourceCallbackBeginProduction {
				if (got != nil) != fail || tiles != &s.Tiles[0] || fail && !reflect.DeepEqual(*s, before) {
					t.Fatalf("production failed to preserve savepoint/storage: %v", got)
				}
			} else if got != nil {
				t.Fatal(got)
			}
		}
	}
}

func queuedEconomyWriterFixture(t *testing.T) *nativeSourceResolutionSession {
	t.Helper()
	s, r := nativeSourceCityTradeFixture(t)
	actor := "source-owner"
	h := nativeSourceResolutionSession{state: &s, runtime: r, actor: actor, ctx: context.Background(), processing: true, purpose: nativeParticipantExecute}
	if err := beginNativeSourceEvent(&s); err != nil {
		t.Fatal(err)
	}
	if err := h.insertBatch(nativeSourceTail, []NativeSourceEvent{{Kind: NativeSourceEventCityPreProduction, Actor: actor, SubjectID: "source"}, {Kind: NativeSourceEventBeginProduction, Actor: actor}}); err != nil {
		t.Fatal(err)
	}
	if err := h.finishCurrentSourceEvent(); err != nil {
		t.Fatal(err)
	}
	return &h
}

func TestEconomyCallbackRunRetainsEnteredFailure(t *testing.T) {
	h := queuedEconomyWriterFixture(t)
	s := h.state
	if err := beginNativeSourceEvent(s); err != nil {
		t.Fatal(err)
	}
	s.NativeSourceTurn.Generation = math.MaxUint64 - 2
	s.NativeSourceTurn.Events.Current.CallbackFrameGeneration = s.NativeSourceTurn.Generation
	want := cloneStateForNormalization(*s)
	cold := *h
	cold.state = &want
	if err := cold.runEconomyCallback(NativeSourceCallbackCityPreProduction, callbackNeedsAdmission, nil); err != nil {
		t.Fatal(err)
	}
	if err := cold.beginAdmittedFIFOEvent(cloneNativeSourceTurn); err != nil {
		t.Fatal(err)
	}
	late := cold.runEconomyCallback(NativeSourceCallbackBeginProduction, callbackInputRead(true), nil)
	if late != ErrNativeSourceFrameUnavailable {
		t.Fatal("want generation exhaustion", late)
	}
	err := h.runEconomyCallbacks(NativeSourceCallbackCityPreProduction, callbackNeedsAdmission)
	if err != late || !reflect.DeepEqual(*s, want) {
		t.Fatalf("run lost prior publication or leaked partial production: %v", err)
	}
}

func TestEconomyCallbackRunStopsAtBorrowedBoundary(t *testing.T) {
	s := queuedEconomyWriterFixture(t)
	s.ctx = context.WithValue(s.ctx, struct{}{}, true)
	if err := beginNativeSourceEvent(s.state); err != nil {
		t.Fatal(err)
	}
	if err := s.runEconomyCallbacks(NativeSourceCallbackCityPreProduction, callbackNeedsAdmission); err != nil {
		t.Fatal(err)
	}
	f := s.state.NativeSourceTurn.Events
	if f.Current != nil || len(f.Queue) != 1 || f.Queue[0].Kind != NativeSourceEventBeginProduction {
		t.Fatal("borrowed run consumed successor")
	}
}

func TestEconomySavepointRejectsPhysicalDeparture(t *testing.T) {
	s := nativeKillState(t)
	appendNativeHealthUnit(t, &s, "unit", "player-a", s.Tiles[0].ID)
	r, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	before := cloneStateForNormalization(s)
	err = killNativeReadinessOverBudgetInTrial(context.Background(), &s, "player-a", 0, r, productionOwnsEconomy)
	if err != errEconomyPhysicalWrite || !reflect.DeepEqual(s, before) {
		t.Fatalf("partial physical writer: %v", err)
	}
}
