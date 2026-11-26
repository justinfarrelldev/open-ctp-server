package engine

import (
	"bytes"
	"encoding/json"
	"errors"
)

// BatchStateSnapshot owns both representations. Canonical bytes can differ
// from re-encoding a read (e.g. JSON's escaping of invalid UTF-8), and the
// storage normalization copy alone does not own all nested state pointers.
type BatchStateSnapshot struct {
	state State
	// prefix is the complete admitted document unless suffix is non-nil.
	prefix, suffix []byte
	tiles          []Tile
}

// DecodeBatchStateSnapshot retains the exact admitted storage bytes, including
// database key order, separately from the normalized private read graph.
func DecodeBatchStateSnapshot(raw []byte) (*BatchStateSnapshot, error) {
	state, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		return nil, err
	}
	return &BatchStateSnapshot{state: state, prefix: bytes.Clone(raw)}, nil
}

// PrepareBatchStateSnapshot admits the actual post-visibility frontier before
// history can be staged. Only final flush serializes the terrain.
func PrepareBatchStateSnapshot(state State) (*BatchStateSnapshot, error) {
	normalized, err := prepareCanonicalState(state)
	if err != nil {
		return nil, err
	}
	actor := NativeDiplomaticReplyActor(normalized)
	tiles := normalized.Tiles
	normalized.Tiles = nil
	// Admit every fallible JSON field now. TestBatchWorldTileEncodingIsInfallible
	// guards the only deferred field; cloneStateForNormalization owns its leaves.
	header, err := marshalCanonicalState(normalized, actor)
	if err != nil {
		return nil, err
	}
	owned, err := copyAndNormalizeState(state)
	if err != nil {
		return nil, err
	}
	offset, err := batchTilesNullOffset(header)
	if err != nil {
		return nil, err
	}
	return &BatchStateSnapshot{state: owned, prefix: header[:offset], suffix: header[offset+len("null"):], tiles: tiles}, nil
}

// The encoder emits the required top-level tiles field exactly once. When a
// raw nested object has the same spelling, resolve the top-level field with
// the JSON decoder rather than substituting into that nested object.
func batchTilesNullOffset(header []byte) (int, error) {
	marker := []byte(`"tiles":null`)
	before, after, found := bytes.Cut(header, marker)
	if found && !bytes.Contains(after, marker) {
		return len(before) + len(marker) - len("null"), nil
	}
	dec := json.NewDecoder(bytes.NewReader(header))
	if _, err := dec.Token(); err != nil {
		return 0, err
	}
	var value json.RawMessage
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return 0, err
		}
		if err := dec.Decode(&value); err != nil {
			return 0, err
		}
		if key == "tiles" && bytes.Equal(value, []byte("null")) {
			return int(dec.InputOffset()) - len("null"), nil
		}
	}
	return 0, errors.New("canonical batch header is missing its tiles field")
}

func (s *BatchStateSnapshot) ReadOwned() (State, error) {
	if s == nil || s.prefix == nil {
		return State{}, errors.New("missing canonical batch snapshot")
	}
	return copyOwnedStateFields(s.state)
}

func (s *BatchStateSnapshot) CanonicalJSON() ([]byte, error) {
	if s == nil || s.prefix == nil {
		return nil, errors.New("missing canonical batch snapshot")
	}
	if s.suffix == nil {
		return bytes.Clone(s.prefix), nil
	}
	tiles, err := json.Marshal(s.tiles)
	if err != nil {
		return nil, err
	}
	return bytes.Join([][]byte{s.prefix, tiles, s.suffix}, nil), nil
}
