package engine

import (
	"encoding/json"
	"reflect"
)

// The input was encoded directly from these Go types. Actors is the only
// nullable required outer field; a participant's required fields are scalars
// or a value core. Decode both closed envelopes in one pass, retaining all
// nested codecs (notably the core's stricter bound). The shadow Actors field
// overrides the embedded envelope and removes only the row-level rescan.
func copyOwnedDiplomacy(v reflect.Value) (reflect.Value, bool, error) {
	p := v.Interface().(*NativeDiplomacyState)
	if p == nil {
		return v, true, nil
	}
	if p.Actors == nil {
		return reflect.Value{}, false, nil
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return reflect.Value{}, true, err
	}
	if len(raw) > maxNativeDiplomacyBytes {
		return reflect.Value{}, false, nil
	}
	type envelope NativeDiplomacyState
	type row NativeDiplomaticParticipant
	var decoded struct {
		envelope
		Actors []row `json:"actors"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return reflect.Value{}, false, nil
	}
	next := NativeDiplomacyState(decoded.envelope)
	next.Actors = make([]NativeDiplomaticParticipant, len(decoded.Actors))
	for i, r := range decoded.Actors {
		next.Actors[i] = NativeDiplomaticParticipant(r)
	}
	return reflect.ValueOf(&next), true, nil
}
