package stateparts

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
)

const sourceTurnSection = "native_source_turn"

// A turn with an actual slots array has an ordered manifest: the first member
// holds the turn minus that array; all remaining members are exact slot values.
// Missing/null/non-array shapes remain scalar rows, just as in PostgreSQL.
func splitSchedulerSlots(d Document, value json.RawMessage) (bool, error) {
	var turn, scheduler map[string]json.RawMessage
	if len(value) == 0 || value[0] != '{' {
		return false, nil
	}
	if err := json.Unmarshal(value, &turn); err != nil {
		return false, err
	}
	s := turn["scheduler"]
	if len(s) == 0 || s[0] != '{' {
		return false, nil
	}
	if err := json.Unmarshal(s, &scheduler); err != nil {
		return false, err
	}
	raw := scheduler["slots"]
	if len(raw) == 0 || raw[0] != '[' {
		return false, nil
	}
	var slots []rawSection
	if err := json.Unmarshal(raw, &slots); err != nil {
		return false, err
	}
	delete(scheduler, "slots")
	header, err := marshalTurnWithScheduler(turn, scheduler)
	if err != nil {
		return false, err
	}
	d[Key{sourceTurnSection, "header"}] = Value{JSON: header}
	for i, slot := range slots {
		d[Key{sourceTurnSection, slotMember(i)}] = Value{JSON: json.RawMessage(slot)}
	}
	d[Key{sourceTurnSection, ""}] = slotManifest(len(slots))
	return true, nil
}

func marshalTurnWithScheduler(turn, scheduler map[string]json.RawMessage) (json.RawMessage, error) {
	s, err := json.Marshal(scheduler)
	if err != nil {
		return nil, err
	}
	turn["scheduler"] = s
	return json.Marshal(turn)
}

func joinSchedulerSlots(keys []string, items []json.RawMessage) (json.RawMessage, error) {
	if len(items) == 0 || len(keys) != len(items) || keys[0] != "header" {
		return nil, fmt.Errorf("missing scheduler header")
	}
	var turn, scheduler map[string]json.RawMessage
	if err := json.Unmarshal(items[0], &turn); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(turn["scheduler"], &scheduler); err != nil {
		return nil, err
	}
	if scheduler == nil || scheduler["slots"] != nil {
		return nil, fmt.Errorf("invalid scheduler header")
	}
	rows := make([]json.RawMessage, 0, len(keys)-1)
	for pos := 1; pos < len(keys); {
		i := len(rows)
		switch keys[pos] {
		case slotMember(i):
			rows = append(rows, items[pos])
			pos++
		case archiveSlotKey(i):
			row, n, err := joinPassArchives(i, keys[pos:], items[pos:])
			if err != nil {
				return nil, err
			}
			rows = append(rows, row)
			pos += n
		default:
			return nil, fmt.Errorf("invalid scheduler slot %d", i)
		}
	}
	slots, err := json.Marshal(rows)
	if err != nil {
		return nil, err
	}
	scheduler["slots"] = slots
	return marshalTurnWithScheduler(turn, scheduler)
}

// SchedulerSection takes the actual encoded slots and a small encoded turn in
// which only scheduler.slots was set to null. Never substitute an ambiguous
// marker: the engine then uses its ordinary complete field encoder instead.
func SchedulerSection(field []byte, slots [][]byte) (Section, bool, error) {
	prefix := []byte(`"native_source_turn":`)
	marker := []byte(`"slots":null`)
	if !bytes.HasPrefix(field, prefix) || bytes.Count(field, marker) != 1 {
		return Section{}, false, nil
	}
	var turn, scheduler map[string]json.RawMessage
	if err := json.Unmarshal(field[len(prefix):], &turn); err != nil {
		return Section{}, false, err
	}
	if err := json.Unmarshal(turn["scheduler"], &scheduler); err != nil {
		return Section{}, false, err
	}
	if !bytes.Equal(scheduler["slots"], []byte("null")) {
		return Section{}, false, nil
	}
	delete(scheduler, "slots")
	header, err := marshalTurnWithScheduler(turn, scheduler)
	if err != nil {
		return Section{}, false, err
	}
	offset := bytes.Index(field, marker) + len(marker) - len("null")
	s := &slotEncoding{offset: offset, header: header, slots: slots}
	return Section{Name: sourceTurnSection, Field: field, scheduler: s}, true, nil
}

type slotEncoding struct {
	offset int
	header []byte
	slots  [][]byte
}

func (s *slotEncoding) appendField(w *World, field []byte) {
	w.body = append(w.body, field[:s.offset]...)
	w.body = append(w.body, '[')
	rows := Document{}
	rows[Key{sourceTurnSection, "header"}] = Value{JSON: json.RawMessage(s.header)}
	for i, raw := range s.slots {
		if i > 0 {
			w.body = append(w.body, ',')
		}
		start := len(w.body)
		w.body = append(w.body, raw...)
		key := slotMember(i)
		rows[Key{sourceTurnSection, key}] = Value{JSON: json.RawMessage(w.body[start:])}
	}
	w.body = append(w.body, ']')
	w.body = append(w.body, field[s.offset+len("null"):]...)
	rows[Key{sourceTurnSection, ""}] = slotManifest(len(s.slots))
	w.schedulerRows = rows
}

func slotMember(i int) string { return "slot:" + strconv.Itoa(i) }

func slotManifest(count int) Value {
	keys := make([]string, count+1)
	keys[0] = "header"
	for i := 0; i < count; i++ {
		keys[i+1] = slotMember(i)
	}
	raw, _ := json.Marshal(keys) // []string is infallible.
	return Value{JSON: raw, Manifest: true}
}
