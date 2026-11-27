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

func TestEconomyCallbackRunRetriesOverBudgetProduction(t *testing.T) {
	for _, tc := range []struct {
		name        string
		publicWorks int
		wantError   string
		firstLocked bool
	}{
		{"paid", 10, "", false},
		{"payment-overflow", math.MaxInt32, "source federal materials overflow", false},
		{"locked-first-payment", 10, "", true},
		{"locked-first-overflow", math.MaxInt32, "source federal materials overflow", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := queuedEconomyWriterFixture(t)
			s := h.state
			n := nationForID(s, nationForPlayer(*s, h.actor))
			for _, id := range []string{"first", "second"} {
				appendNativeHealthUnit(t, s, id, h.actor, s.Tiles[0].ID)
			}
			percent := 100
			n.PublicWorksPercent = &percent
			// Four production plus two franchise shields supports one of the two
			// 4.5-cost warriors. After departure, two shields go to readiness and
			// the other two go to public works at the selected 100% rate.
			n.FranchiseProduction = 2
			n.PublicWorks = tc.publicWorks
			if err := beginNativeSourceEvent(s); err != nil {
				t.Fatal(err)
			}
			cold := *h
			want := cloneStateForNormalization(*s)
			cold.state = &want
			if err := cold.runEconomyCallback(NativeSourceCallbackCityPreProduction, callbackNeedsAdmission, nil); err != nil {
				t.Fatal(err)
			}
			if err := beginNativeSourceEvent(&want); err != nil {
				t.Fatal(err)
			}
			// Start the locked variant at the already-entered production event,
			// without a preceding economy writer proof. A real unit departure
			// must retry from here, never from partially paid ledgers.
			if tc.firstLocked {
				*s = cloneStateForNormalization(want)
				h.sources.actorWriter = new(LockedActorWriter)
			}
			coldErr := cold.runEconomyCallback(NativeSourceCallbackBeginProduction, callbackNeedsAdmission, nil)
			var got error
			if tc.firstLocked {
				got = h.runEconomyCallback(NativeSourceCallbackBeginProduction, callbackNeedsAdmission, &economyCallbackWriter{})
			} else {
				got = h.runEconomyCallbacks(NativeSourceCallbackCityPreProduction, callbackNeedsAdmission)
			}
			if reflect.TypeOf(got) != reflect.TypeOf(coldErr) || got != nil && got.Error() != coldErr.Error() {
				t.Fatalf("first error: hot=%v cold=%v", got, coldErr)
			}
			if !reflect.DeepEqual(*s, want) {
				t.Fatal("queued result differs from guarded callbacks")
			}
			if tc.wantError != "" {
				if got == nil || got.Error() != tc.wantError {
					t.Fatalf("expected payment failure, got %v", got)
				}
				return
			}
			if got != nil {
				t.Fatal(got)
			}
			roster, err := SourceActorUnitRoster(*s, h.actor)
			if err != nil || !reflect.DeepEqual(roster, []string{"first"}) {
				t.Fatalf("expected last-born departure: roster=%v err=%v", roster, err)
			}
			n = nationForID(s, nationForPlayer(*s, h.actor))
			material := n.NativeEconomy.Readiness.Material
			if n.NativeEconomy.SourceProduction.TotalProduction != 4 || material.Cost != 4.5 || material.PercentLastTurn != .5 || n.PublicWorks != tc.publicWorks+2 || n.FranchiseProduction != 0 {
				t.Fatalf("expected a single payment: total=%d material=%+v works=%d franchise=%d", n.NativeEconomy.SourceProduction.TotalProduction, material, n.PublicWorks, n.FranchiseProduction)
			}
		})
	}
}
