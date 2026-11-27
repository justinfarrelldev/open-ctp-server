package engine

import (
	"bytes"
	"reflect"
	"strings"
)

// The canonical writer has normalized and admitted the pin. A repeated field
// in the same transaction still has to match its exact input, not just its
// declared hash. This stores wire data only, not rules or validation authority.
type batchRulesWire struct {
	pin   RulesPin
	field []byte
}

func (j *batchPassWireJournal) encodeRules(f batchField, state reflect.Value) ([]byte, error) {
	pin := state.Field(f.index).Interface().(RulesPin)
	if prev := j.rules; prev != nil && prev.pin.Version == pin.Version && prev.pin.ContentHash == pin.ContentHash && bytes.Equal(prev.pin.Definitions, pin.Definitions) {
		return prev.field, nil
	}
	raw, err := f.encode(state)
	if err != nil {
		return nil, err
	}
	j.rules = nil
	// A small legacy pin isn't worth retaining. Bound both the detached key
	// and the escaped field, including metadata, before keeping either.
	if len(pin.Definitions) >= 64<<10 && len(pin.Definitions) <= 2<<20 && len(raw) <= 2<<20 {
		pin.Definitions = bytes.Clone(pin.Definitions)
		pin.Version = strings.Clone(pin.Version)
		pin.ContentHash = strings.Clone(pin.ContentHash)
		j.rules = &batchRulesWire{pin, raw}
	}
	return raw, nil
}
