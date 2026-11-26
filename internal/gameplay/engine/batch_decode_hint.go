package engine

import "bytes"

// BatchDecodeHint retains only the snapshot's private normalized graph (never
// its section encodings). It is neither a revision witness nor admission.
type BatchDecodeHint struct{ state State }

func (s *BatchStateSnapshot) DecodeHint() *BatchDecodeHint {
	if s == nil || s.fields == nil {
		return nil
	}
	return &BatchDecodeHint{state: s.state}
}

// Decode a locked aggregate, with the ordinary cold decoder as the authority
// on misses and failures. The hint is safe to replace between game turns.
func (h *BatchDecodeHint) Decode(raw []byte) (*BatchStateSnapshot, error) {
	if snap, ok := h.tryDecode(raw); ok {
		return snap, nil
	}
	return DecodeBatchStateSnapshot(raw)
}
func (h *BatchDecodeHint) tryDecode(raw []byte) (*BatchStateSnapshot, bool) {
	if h == nil {
		return nil, false
	}
	s := h.state
	wire, err := marshalCanonicalState(s, NativeDiplomaticReplyActor(s))
	if err != nil || !bytes.Equal(wire, raw) {
		return nil, false
	}
	// Matching bytes only identify the source of the JSON. The raw guards still
	// govern storage-only metadata, and the typed graph still crosses the same
	// JSON-semantic copy, validation and normalization boundaries as a cold read.
	if validateCityProductionMetadataJSON(raw) != nil || validateCanonicalSourceJSONForDecode(raw) != nil {
		return nil, false
	}
	parsed, err := copyOwnedStateFields(s)
	if err != nil {
		return nil, false
	}
	owned, err := canonicalClone(parsed)
	if err != nil {
		return nil, false
	}
	return &BatchStateSnapshot{state: owned, locked: wire}, true
}
