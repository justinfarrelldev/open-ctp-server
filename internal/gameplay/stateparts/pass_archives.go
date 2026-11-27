package stateparts

import (
	"bytes"
	"encoding/json"
	"errors"
	"strconv"
)

// Each family's last row can be either current or retired without changing
// its member key. The signed lengths in the shell are negative iff the last
// row is current. A missing, null, or unrecognized field stays in the shell
// unless it has actual rows to detach. This is storage, not input admission.
var passFamilies = [...]struct{ key, current, history string }{{"m", "matching", "matching_history"}, {"h", "human_sort", "human_sort_history"}}

type passArchives struct {
	shell   json.RawMessage
	rows    [len(passFamilies)][]json.RawMessage
	current [len(passFamilies)]bool
}

func splitPassArchives(raw json.RawMessage) (*passArchives, error) {
	var slot, work map[string]json.RawMessage
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || raw[0] != '{' {
		return nil, nil
	}
	if err := json.Unmarshal(raw, &slot); err != nil {
		return nil, err
	}
	w := slot["work"]
	if len(w) == 0 || w[0] != '{' {
		return nil, nil
	}
	if err := json.Unmarshal(w, &work); err != nil {
		return nil, err
	}
	var a passArchives
	changed := false
	for i, f := range passFamilies {
		if h := work[f.history]; len(h) > 0 && h[0] == '[' {
			if err := json.Unmarshal(h, &a.rows[i]); err != nil {
				return nil, err
			}
			if len(a.rows[i]) > 0 {
				delete(work, f.history)
				changed = true
			}
		}
		if c := work[f.current]; len(c) > 0 && c[0] == '{' {
			a.rows[i] = append(a.rows[i], c)
			a.current[i] = true
			delete(work, f.current)
			changed = true
		}
	}
	if !changed {
		return nil, nil
	}
	var err error
	slot["work"], err = json.Marshal(work)
	if err != nil {
		return nil, err
	}
	a.shell, err = json.Marshal(slot)
	return &a, err
}
func archiveSlotKey(i int) string { return "archive-slot:" + strconv.Itoa(i) }
func archivePassPrefix(i, f int) string {
	return "pass:" + strconv.Itoa(i) + ":" + passFamilies[f].key + ":"
}
func (a *passArchives) appendRows(d Document, slot int, keys []string) []string {
	// Shell is an already encoded slot object. Do not reparse it to wrap it.
	envelope := make([]byte, 0, len(a.shell)+32)
	envelope = append(envelope, '[')
	envelope = append(envelope, a.shell...)
	return a.appendEnvelopeRows(envelope, d, slot, keys)
}
func (a *passArchives) appendEnvelopeRows(envelope []byte, d Document, slot int, keys []string) []string {
	envelope = finishArchiveEnvelope(envelope, a.rows, a.current)
	return indexArchiveRows(d, slot, keys, envelope, a.rows)
}

func finishArchiveEnvelope(envelope []byte, rows [len(passFamilies)][]json.RawMessage, current [len(passFamilies)]bool) []byte {
	for i, family := range rows {
		n := len(family)
		if current[i] {
			n = -n
		}
		envelope = append(envelope, ',')
		envelope = strconv.AppendInt(envelope, int64(n), 10)
	}
	return append(envelope, ']')
}

func indexArchiveRows(d Document, slot int, keys []string, envelope []byte, families [len(passFamilies)][]json.RawMessage) []string {
	first := len(keys)
	keys = appendArchiveKeys(keys, slot, families)
	indexArchiveMembers(d, keys[first:], envelope, families)
	return keys
}

func appendArchiveKeys(keys []string, slot int, families [len(passFamilies)][]json.RawMessage) []string {
	keys = append(keys, archiveSlotKey(slot))
	for f, rows := range families {
		prefix := archivePassPrefix(slot, f)
		for n := range len(rows) {
			keys = append(keys, prefix+strconv.Itoa(n))
		}
	}
	return keys
}

func indexArchiveMembers(d Document, keys []string, envelope []byte, families [len(passFamilies)][]json.RawMessage) {
	d[Key{sourceTurnSection, keys[0]}] = Value{JSON: envelope}
	n := 1
	for _, rows := range families {
		for _, row := range rows {
			d[Key{sourceTurnSection, keys[n]}] = Value{JSON: row}
			n++
		}
	}
}

var errPassArchive = errors.New("invalid scheduler pass archive")

// Consume one slot group from an ordered manifest. Check lengths against
// the remaining rows before negation, indexing, slicing or allocation.
func joinPassArchives(slot int, keys []string, values []json.RawMessage) (json.RawMessage, int, error) {
	return joinPassArchivesWith(slot, keys, values, json.Marshal)
}
func joinPassArchivesWith(slot int, keys []string, values []json.RawMessage, encode encodeContainer) (json.RawMessage, int, error) {
	if len(keys) == 0 || len(values) != len(keys) || keys[0] != archiveSlotKey(slot) {
		return nil, 0, errPassArchive
	}
	var envelope []json.RawMessage
	if err := json.Unmarshal(values[0], &envelope); err != nil || len(envelope) != 1+len(passFamilies) {
		return nil, 0, errPassArchive
	}
	var body, work map[string]json.RawMessage
	if json.Unmarshal(envelope[0], &body) != nil || json.Unmarshal(body["work"], &work) != nil || work == nil {
		return nil, 0, errPassArchive
	}
	pos := 1
	for i, f := range passFamilies {
		n, err := strconv.Atoi(string(envelope[i+1]))
		remaining := len(keys) - pos
		if err != nil || n < -remaining || n > remaining {
			return nil, 0, errPassArchive
		}
		current := n < 0
		if current {
			n = -n
		}
		end := pos + n
		prefix := archivePassPrefix(slot, i)
		for j, k := range keys[pos:end] {
			if k != prefix+strconv.Itoa(j) {
				return nil, 0, errPassArchive
			}
		}
		rows := values[pos:end]
		pos = end
		if current {
			if _, exists := work[f.current]; exists {
				return nil, 0, errPassArchive
			}
			last := rows[len(rows)-1]
			if len(last) == 0 || last[0] != '{' {
				return nil, 0, errPassArchive
			}
			work[f.current] = last
			rows = rows[:len(rows)-1]
		}
		if len(rows) > 0 {
			if _, exists := work[f.history]; exists {
				return nil, 0, errPassArchive
			}
			work[f.history], err = encode(rows)
			if err != nil {
				return nil, 0, err
			}
		}
	}
	if pos == 1 {
		return nil, 0, errPassArchive
	}
	var err error
	body["work"], err = encode(work)
	if err != nil {
		return nil, 0, err
	}
	out, err := encode(body)
	return out, pos, err
}
