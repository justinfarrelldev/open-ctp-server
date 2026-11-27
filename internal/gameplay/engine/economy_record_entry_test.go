package engine

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"reflect"
	"testing"
)

func TestCapturedFirstProductionOwnsPaymentsWithoutForkingTheMap(t *testing.T) {
	path := os.Getenv("CTP_SOURCE_PRODUCTION_CAPTURE")
	if path == "" {
		t.Skip("set actual BeginProduction collector input")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var input State
	if err = json.Unmarshal(raw, &input); err != nil {
		t.Fatal(err)
	}
	session := func() *nativeSourceResolutionSession {
		s, err := copyOwnedStateFields(input)
		if err != nil {
			t.Fatal(err)
		}
		r, err := runtimeRulesForState(s)
		if err != nil {
			t.Fatal(err)
		}
		return &nativeSourceResolutionSession{ctx: context.Background(), state: &s, runtime: r, actor: s.NativeSourceTurn.Actor, purpose: nativeParticipantExecute, processing: true}
	}
	cold, hot := session(), session()
	hot.sources.actorWriter = new(LockedActorWriter)
	before := *hot.state
	if err := cold.runEconomyCallback(NativeSourceCallbackBeginProduction, callbackNeedsAdmission, nil); err != nil {
		t.Fatal(err)
	}
	var writer economyCallbackWriter
	if err := hot.runEconomyCallback(NativeSourceCallbackBeginProduction, callbackNeedsAdmission, &writer); err != nil {
		t.Fatal(err)
	}
	if !sameActorStorage(reflect.ValueOf(*hot.state), reflect.ValueOf(*cold.state)) {
		t.Fatal("locked first payment differs from guarded")
	}
	if &before.Tiles[0] != &hot.state.Tiles[0] {
		t.Fatal("non-destructive first production copied all tiles")
	}
	if writer.fixed {
		t.Fatal("first production admitted a successor without the old run proof")
	}
	for _, tc := range []struct {
		name   string
		change func(*nativeSourceResolutionSession)
	}{
		{"borrowed", func(h *nativeSourceResolutionSession) { h.ctx = context.WithValue(h.ctx, struct{}{}, 1) }},
		{"escaped", func(h *nativeSourceResolutionSession) { h.sources.disableTileSharing() }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := session()
			h.sources.actorWriter = new(LockedActorWriter)
			tc.change(h)
			before := &h.state.Tiles[0]
			// A displaced slice root alone does not detach a callback's
			// retained pointers into cell inventories.
			var inventory *NativeCellObjects
			for _, tile := range h.state.Tiles {
				if tile.NativeCellObjects != nil {
					inventory = tile.NativeCellObjects
					break
				}
			}
			if inventory == nil {
				t.Fatal("capture requires a retained physical inventory")
			}
			if err := h.runEconomyCallback(NativeSourceCallbackBeginProduction, callbackNeedsAdmission, &economyCallbackWriter{}); err != nil {
				t.Fatal(err)
			}
			inventory.TileID = "mutated by predecessor"
			if before == &h.state.Tiles[0] || !sameActorStorage(reflect.ValueOf(*h.state), reflect.ValueOf(*cold.state)) {
				t.Fatal("borrowed/escaped production did not detach like ordinary production")
			}
		})
	}
	t.Run("late-rollback", func(t *testing.T) {
		h := session()
		h.sources.actorWriter = new(LockedActorWriter)
		h.state.NativeSourceTurn.Generation = math.MaxUint64
		h.state.NativeSourceTurn.Events.Current.CallbackFrameGeneration = math.MaxUint64
		before, err := copyOwnedStateFields(*h.state)
		if err != nil {
			t.Fatal(err)
		}
		want := session()
		want.state.NativeSourceTurn.Generation = math.MaxUint64
		want.state.NativeSourceTurn.Events.Current.CallbackFrameGeneration = math.MaxUint64
		coldErr := want.runEconomyCallback(NativeSourceCallbackBeginProduction, callbackNeedsAdmission, nil)
		got := h.runEconomyCallback(NativeSourceCallbackBeginProduction, callbackNeedsAdmission, &economyCallbackWriter{})
		if got != ErrNativeSourceFrameUnavailable || got != coldErr || !reflect.DeepEqual(*h.state, before) {
			t.Fatalf("failed production leaked payments or changed error: cold=%v locked=%v", coldErr, got)
		}
	})
}
