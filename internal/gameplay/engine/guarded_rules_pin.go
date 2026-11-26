package engine

import (
	"bytes"
	"encoding/json"
	"sync/atomic"
)

// Immutable owned encodings, not authorization to use a ruleset. Runtime
// validation, content hashes, and the rest of the guard remain independent.
// At most one recently seen large pin is held beyond an individual guard.
type guardedRawPin struct{ input, wire []byte }

var recentGuardPin atomic.Pointer[guardedRawPin]

const maxGuardPinBytes = 2 << 20

func separateGuardPin(pin *RulesPin) *guardedRawPin {
	raw := pin.Definitions
	if len(raw) < 64<<10 || len(raw) > maxGuardPinBytes {
		return nil
	}
	saved := recentGuardPin.Load()
	if saved == nil || !bytes.Equal(saved.input, raw) {
		wire, err := json.Marshal(raw)
		if err != nil || len(wire) > maxGuardPinBytes {
			return nil
		} // marshal in source order on the original path
		saved = &guardedRawPin{input: bytes.Clone(raw), wire: wire}
		recentGuardPin.Store(saved)
	}
	pin.Definitions = nil
	return saved
}
func (g *guardedRawPin) separateMatch(pin *RulesPin) bool {
	if g == nil {
		return true
	}
	if !bytes.Equal(g.input, pin.Definitions) {
		wire, err := json.Marshal(pin.Definitions)
		if err != nil || !bytes.Equal(wire, g.wire) {
			return false
		}
	}
	pin.Definitions = nil
	return true
}
