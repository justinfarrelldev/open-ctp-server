package engine

import (
	"encoding/json"
	"reflect"
	"slices"
	"strconv"
)

// Match a one-step extension of an already measured compact pass. The key is
// only a lookup hint. All fields outside the append and the three scalars are
// compared against the memo's private image, including the existing steps.
func matchingReceiptSize(row *NativeSourceMatchingPass) (int, error) {
	prior := matchingWireSizes.candidate(row.Digest)
	if prior.matches(row) {
		return prior.size, nil
	}
	if next, ok := extendedMoveMeasurement(prior, row); ok {
		matchingWireSizes.replaceMeasurement(prior.owned.Digest, prior, next)
		return next.size, nil
	}
	return matchingWireSizes.measure(row.Digest, row)
}

func extendedMoveMeasurement(prior measuredWire[NativeSourceMatchingPass], row *NativeSourceMatchingPass) (measuredWire[NativeSourceMatchingPass], bool) {
	var miss measuredWire[NativeSourceMatchingPass]
	if prior.owned == nil || prior.owned.Move == nil || row.Move == nil {
		return miss, false
	}
	old, next := prior.owned.Move, row.Move
	n := len(old.Steps)
	if old.Steps == nil || n >= 4 || len(next.Steps) != n+1 || !slices.Equal(old.Steps, next.Steps[:n]) {
		return miss, false
	}
	// Remove only the fields accounted below from both comparison operands.
	a, b := *old, *next
	a.Steps, b.Steps = nil, nil
	a.ArmySerial, a.UnitsSerial, a.Complete = b.ArmySerial, b.UnitsSerial, b.Complete
	x, y := *prior.owned, *row
	x.Move, y.Move = nil, nil
	if !equalPassWireValue(reflect.ValueOf(a), reflect.ValueOf(b)) || !equalPassWireValue(reflect.ValueOf(x), reflect.ValueOf(y)) {
		return miss, false
	}
	step := next.Steps[n]
	raw, err := json.Marshal(&step)
	if err != nil || len(raw) > maxWireMemoBytes {
		return miss, false
	}
	size := prior.size + len(raw) + moveProgressWidth(next) - moveProgressWidth(old)
	if n != 0 {
		size++
	} // second and later array elements have a comma
	var owned NativeSourceCallbackReference
	if size > maxWireMemoBytes || json.Unmarshal(raw, &owned) != nil || owned != step {
		return miss, false
	}
	move := *old
	move.ArmySerial, move.UnitsSerial, move.Complete = next.ArmySerial, next.UnitsSerial, next.Complete
	move.Steps = append(slices.Clip(old.Steps), owned)
	x.Move = &move
	return measuredWire[NativeSourceMatchingPass]{&x, size}, true
}

// None of these fields is omitted on zero. Their key names and separators
// cancel; only the compact JSON spelling of each value can change length.
func moveProgressWidth(m *NativeSourceMatchedMove) int {
	var buf [20]byte
	return len(strconv.AppendUint(buf[:0], m.ArmySerial, 10)) +
		len(strconv.AppendUint(buf[:0], m.UnitsSerial, 10)) + len(strconv.FormatBool(m.Complete))
}
