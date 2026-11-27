package stateparts

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
)

const sourceTurnSection = "native_source_turn"

// A turn with an actual slots array has an ordered manifest: the first member
// holds the turn minus that array; each remaining group rebuilds one slot.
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
	keys := []string{"header"}
	for i, slot := range slots {
		a, err := splitPassArchives(json.RawMessage(slot))
		if err != nil {
			return false, err
		}
		if a != nil {
			keys = a.appendRows(d, i, keys)
			continue
		}
		k := slotMember(i)
		keys = append(keys, k)
		d[Key{sourceTurnSection, k}] = Value{JSON: json.RawMessage(slot)}
	}
	d[Key{sourceTurnSection, ""}] = slotManifest(keys)
	return true, nil
}

func marshalTurnWithScheduler(turn, scheduler map[string]json.RawMessage) (json.RawMessage, error) {
	return encodeTurnWithScheduler(turn, scheduler, json.Marshal)
}
func encodeTurnWithScheduler(turn, scheduler map[string]json.RawMessage, encode encodeContainer) (json.RawMessage, error) {
	s, err := encode(scheduler)
	if err != nil {
		return nil, err
	}
	turn["scheduler"] = s
	return encode(turn)
}

func joinSchedulerSlots(keys []string, items []json.RawMessage, encode encodeContainer) (json.RawMessage, error) {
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
			row, n, err := joinPassArchivesWith(i, keys[pos:], items[pos:], encode)
			if err != nil {
				return nil, err
			}
			rows = append(rows, row)
			pos += n
		default:
			return nil, fmt.Errorf("invalid scheduler slot %d", i)
		}
	}
	slots, err := encode(rows)
	if err != nil {
		return nil, err
	}
	scheduler["slots"] = slots
	return encodeTurnWithScheduler(turn, scheduler, encode)
}

// SchedulerSection takes the actual encoded slots and a small encoded turn in
// which only scheduler.slots was set to null. Never substitute an ambiguous
// marker: the engine then uses its ordinary complete field encoder instead.
func SchedulerSection(field []byte, slots []SlotWire) (Section, bool, error) {
	prefix := []byte(`"native_source_turn":`)
	marker := []byte(`"slots":null`)
	if !bytes.HasPrefix(field, prefix) || bytes.Count(field, marker) != 1 {
		return Section{}, false, nil
	}
	// The sparse header is derived now; the world will splice slots later.
	// Keep the same private field for both, never a writable Section.Field.
	field = bytes.Clone(field)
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
	s := &slotEncoding{field: field, offset: offset, header: header, slots: slots}
	return Section{Name: sourceTurnSection, scheduler: s}, true, nil
}

type slotEncoding struct {
	field  []byte
	offset int
	header []byte
	slots  []SlotWire
}

func slotMember(i int) string { return "slot:" + strconv.Itoa(i) }

func slotManifest(keys []string) Value {
	raw, _ := json.Marshal(keys) // []string is infallible.
	return Value{JSON: raw, Manifest: true}
}
