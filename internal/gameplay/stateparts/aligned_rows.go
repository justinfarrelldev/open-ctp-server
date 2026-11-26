package stateparts

import (
	"bytes"
	"encoding/json"
	"strconv"
)

// If a few rows change payload but not identity or position, the manifest
// cannot change. A duplicate id still uses the position, just as in Split.
// Bound the number of scans; reordered or densely edited arrays use Split.
func sparseAlignedRows(oldDoc, newDoc Document, name string, before, after rawSection) bool {
	field, ok := entityKeys[name]
	if !ok || len(before) == 0 || len(after) == 0 || before[0] != '[' || after[0] != '[' {
		return false
	}
	var old, next []rawSection
	if json.Unmarshal(before, &old) != nil || json.Unmarshal(after, &next) != nil || len(old) != len(next) {
		return false
	}
	var changed [8]int
	n := 0
	for i := range old {
		if !bytes.Equal(old[i], next[i]) {
			if n == len(changed) {
				return false
			}
			changed[n] = i
			n++
		}
	}
	var keys [len(changed)]Key
	for j, i := range changed[:n] {
		id, e := entityID(old[i], field)
		if e != nil {
			return false
		}
		newID, e := entityID(next[i], field)
		if e != nil || id != newID {
			return false
		}
		member := "#" + strconv.Itoa(i)
		if id != "" {
			unique, known := uniqueAt(old, field, id, i)
			if !known {
				return false
			}
			if unique {
				member = "id:" + id
			}
		}
		keys[j] = Key{name, member}
	}
	// Publish deltas only after proving that every row retained its member key.
	for j, i := range changed[:n] {
		oldDoc[keys[j]] = Value{JSON: json.RawMessage(old[i])}
		newDoc[keys[j]] = Value{JSON: json.RawMessage(next[i])}
	}
	return true
}

// A plain ASCII id in valid JSON must occur literally with quotes or use
// an escape. This is a negative filter only: ambiguous rows are decoded by
// the same case-sensitive, last-key-wins reader as the complete split.
func uniqueAt(items []rawSection, field, id string, index int) (unique, known bool) {
	for i := 0; i < len(id); i++ {
		if id[i] < ' ' || id[i] >= 127 || id[i] == '"' || id[i] == '\\' {
			return false, false
		}
	}
	needle := []byte(`"` + id + `"`)
	for i, item := range items {
		if i == index || (!bytes.Contains(item, needle) && bytes.IndexByte(item, '\\') < 0) {
			continue
		}
		other, e := entityID(item, field)
		if e != nil {
			return false, false
		}
		if other == id {
			return false, true
		}
	}
	return true, true
}
