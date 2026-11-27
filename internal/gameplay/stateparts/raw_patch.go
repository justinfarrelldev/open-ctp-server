package stateparts

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"strings"
)

// rawSection is a read-only window into one admitted command document. The
// JSON decoder still checks syntax, escaping, key spelling and trailing data.
// No custom scanner and no copy of an entire ruleset or terrain array.
type rawSection []byte

func (s *rawSection) UnmarshalJSON(b []byte) error { *s = b; return nil }

func readSections(b []byte) (map[string]rawSection, error) {
	var m map[string]rawSection
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	if m == nil {
		return nil, fmt.Errorf("expected canonical state object")
	}
	return m, nil
}

// DiffRaw only expands differing sections. Names, manifests, duplicate IDs and
// PostgreSQL-reordered objects use exactly the same row semantics as Split.
// Payloads can reference the inputs: keep both byte slices immutable until the
// patch is consumed. The transactional caller immediately marshals it to SQL.
func DiffRaw(before, after []byte) (Patch, error) {
	old, err := readSections(before)
	if err != nil {
		return Patch{}, err
	}
	next, err := readSections(after)
	if err != nil {
		return Patch{}, err
	}
	return diffSections(old, next, nil, nil, nil, nil)
}

func diffSections(old, next map[string]rawSection, oldSlots, newSlots Document, oldTiles, newTiles *tileRows) (Patch, error) {
	return diffSectionsExcept(old, next, oldSlots, newSlots, oldTiles, newTiles, nil, nil)
}
func diffSectionsExcept(old, next map[string]rawSection, oldSlots, newSlots Document, oldTiles, newTiles *tileRows, unchanged func(string) bool, sameEnvelope func(Key) bool) (Patch, error) {
	a, b := Document{}, Document{}

	for name, raw := range old {
		// Indexed scheduler shells compare around their shared Sort fields below.
		indexed := name == sourceTurnSection && sameEnvelope != nil && oldSlots != nil && newSlots != nil
		if unchanged != nil && unchanged(name) || !indexed && bytes.Equal(raw, next[name]) {
			continue
		}
		if name == "tiles" && indexedTileChanges(a, b, raw, next[name], oldTiles, newTiles) {
			continue
		}
		if sparseAlignedRows(a, b, name, raw, next[name]) {
			continue
		}
		if err := splitIndexedSection(a, name, raw, oldSlots); err != nil {
			return Patch{}, err
		}
		if n, exists := next[name]; exists {
			if err := splitIndexedSection(b, name, n, newSlots); err != nil {
				return Patch{}, err
			}
		}
	}
	for name, raw := range next {
		if _, exists := old[name]; !exists {
			if err := splitIndexedSection(b, name, raw, newSlots); err != nil {
				return Patch{}, err
			}
		}
	}
	if oldSlots != nil && newSlots != nil {
		// Indexed archive envelopes end with the canonical signed counts written
		// by appendEnvelopeRows. A different count proves the row changed,
		// regardless of the (often megabyte-sized) preceding shell. Forget
		// only the local comparison value; Diff must still emit the whole row.
		for k, v := range b {
			if k.Section == sourceTurnSection && strings.HasPrefix(k.Member, "archive-slot:") {
				if sameEnvelope != nil && sameEnvelope(k) {
					delete(a, k)
					delete(b, k)
					continue
				}
				if prior, ok := a[k]; ok && !bytes.Equal(archiveCountSuffix(prior.JSON), archiveCountSuffix(v.JSON)) {
					delete(a, k)
				}
			}
		}
	}
	return Diff(a, b), nil
}

// Only for indexed envelopes created by appendEnvelopeRows, never arbitrary
// input JSON. Scan backwards over the small tuple, not through the shell.
func archiveCountSuffix(envelope []byte) []byte {
	end := len(envelope)
	for range passFamilies {
		end = bytes.LastIndexByte(envelope[:end], ',')
	}
	return envelope[end:]
}

func splitIndexedSection(d Document, name string, raw rawSection, slots Document) error {
	if name == sourceTurnSection && slots != nil {
		maps.Copy(d, slots)
		return nil
	}
	return splitSection(d, name, json.RawMessage(raw))
}
