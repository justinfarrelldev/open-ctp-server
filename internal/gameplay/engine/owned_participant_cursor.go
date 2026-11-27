package engine

import (
	"bytes"
	"encoding/json"
	"hash/maphash"
	"reflect"
	"sync/atomic"
)

// Repeated world branches usually carry the same participant cursors. Keep a
// bounded set of private decoder outputs, never an input or a returned cursor.
// Equality of the complete marshal output (not actor/revision or hash alone)
// makes a hit equivalent to running the same closed and nested codecs again.
// This is not an admission cache: no world-dependent checks live here.
var ownedCursorSeed = maphash.MakeSeed()
var ownedCursorSlots [64]atomic.Pointer[ownedCursorEntry]

type ownedCursorEntry struct {
	wire    []byte
	decoded *NativeParticipantCursor
}

func copyOwnedParticipantCursor(v reflect.Value) (reflect.Value, bool, error) {
	p := v.Interface().(*NativeParticipantCursor)
	if p == nil {
		return v, true, nil
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return reflect.Value{}, true, err
	}
	// Larger legitimate histories retain the ordinary decoder, without retention.
	var slot *atomic.Pointer[ownedCursorEntry]
	if len(raw) <= 32<<10 {
		slot = &ownedCursorSlots[maphash.Bytes(ownedCursorSeed, raw)%uint64(len(ownedCursorSlots))]
		if hit := slot.Load(); hit != nil && bytes.Equal(hit.wire, raw) {
			return reflect.ValueOf(cloneNativeParticipantCursor(hit.decoded)), true, nil
		}
	}
	var decoded *NativeParticipantCursor
	if err = json.Unmarshal(raw, &decoded); err != nil {
		return reflect.Value{}, true, err
	}
	if slot == nil {
		return reflect.ValueOf(decoded), true, nil
	}
	slot.Store(&ownedCursorEntry{wire: raw, decoded: decoded})
	return reflect.ValueOf(cloneNativeParticipantCursor(decoded)), true, nil
}
