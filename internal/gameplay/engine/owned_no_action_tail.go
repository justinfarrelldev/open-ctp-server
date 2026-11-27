package engine

import (
	"encoding/base64"
	"reflect"
)

// Only for a typed Work copy, never wire ingress. These two byte slices
// always marshal as base64 strings. Decode the remaining receipt normally,
// then detach the bytes into exactly the storage encoding/json would return.
func copyOwnedNoActionTail(v reflect.Value) (reflect.Value, bool, error) {
	p := v.Interface().(*NativeSourceMatchingNoActionTail)
	if p == nil {
		return v, true, nil
	}
	if p.BeforeCheckpoint == nil || p.PhysicalCheckpoint == nil || p.TaskIDs == nil || len(p.BeforeCheckpoint) > maxNativeSchedulerWorkBytes || len(p.PhysicalCheckpoint) > maxNativeSchedulerWorkBytes {
		return reflect.Value{}, false, nil
	}
	shell := *p
	shell.BeforeCheckpoint, shell.PhysicalCheckpoint = []byte{}, []byte{}
	out, err := jsonCodecCopy(reflect.ValueOf(&shell))
	if err != nil {
		return reflect.Value{}, false, nil
	} // Report any error against the complete input.
	q := out.Interface().(*NativeSourceMatchingNoActionTail)
	q.BeforeCheckpoint = decodedCheckpointBytes(p.BeforeCheckpoint)
	q.PhysicalCheckpoint = decodedCheckpointBytes(p.PhysicalCheckpoint)
	return out, true, nil
}

// encoding/json allocates the maximum decoded length before trimming padding.
// Spare bytes are zero, not the spare storage of the source slice.
func decodedCheckpointBytes(src []byte) []byte {
	out := make([]byte, len(src), base64.StdEncoding.DecodedLen(base64.StdEncoding.EncodedLen(len(src))))
	copy(out, src)
	return out
}
