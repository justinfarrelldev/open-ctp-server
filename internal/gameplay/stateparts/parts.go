// Package stateparts splits admitted canonical JSON into independently writable
// records. It is a storage representation, not a second gameplay authority.
package stateparts

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

type Key struct {
	Section string `json:"section"`
	Member  string `json:"member"`
}
type Value struct {
	JSON     json.RawMessage `json:"payload"`
	Manifest bool            `json:"manifest"`
}
type Row struct {
	Key
	Value
}
type Document map[Key]Value
type Patch struct {
	Set    []Row `json:"set"`
	Delete []Key `json:"delete"`
}

// For ordered entity collections the section row holds just the sequence of
// member keys. Inserting a unit writes that unit and the order, not all the
// following units. An unrecognized section remains lossless as a single row.
var entityKeys = map[string]string{"tiles": "id", "units": "id", "armies": "id", "cities": "id", "nations": "id", "players": "id", "overlays": "id", "trade_routes": "id", "fog": ""}

func Split(raw []byte) (Document, error) {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, err
	}
	if root == nil {
		return nil, fmt.Errorf("expected canonical state object")
	}
	d := Document{}
	for name, v := range root {
		if err := splitSection(d, name, v); err != nil {
			return nil, err
		}
	}
	return d, nil
}

func splitSection(d Document, name string, v json.RawMessage) error {
	if name == sourceTurnSection {
		if split, err := splitSchedulerSlots(d, v); split || err != nil {
			return err
		}
	}
	field, sharded := entityKeys[name]
	root := Key{Section: name}
	if !sharded || len(v) == 0 || v[0] != '[' {
		d[root] = Value{JSON: v}
		return nil
	}
	var items []json.RawMessage
	if err := json.Unmarshal(v, &items); err != nil {
		return err
	}
	order := make([]string, len(items))
	counts := make(map[string]int, len(items))
	for i, item := range items {
		member := "#" + strconv.Itoa(i)
		id, err := entityID(item, field)
		if err != nil {
			return err
		}
		if id != "" {
			member = "id:" + id
		}
		order[i] = member
		counts[member]++
	}
	for i, member := range order {
		if counts[member] > 1 {
			member = "#" + strconv.Itoa(i)
			order[i] = member
		}
		d[Key{name, member}] = Value{JSON: items[i]}
	}
	manifest, err := json.Marshal(order)
	if err != nil {
		return err
	}
	d[root] = Value{JSON: manifest, Manifest: true}
	return nil
}

func entityID(item []byte, field string) (string, error) {
	if field == "" || len(item) == 0 || item[0] != '{' {
		return "", nil
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(item, &obj); err != nil {
		return "", err
	}
	var id string
	if val := obj[field]; len(val) > 0 && json.Unmarshal(val, &id) == nil {
		return id, nil
	}
	return "", nil
}

func compareKey(a, b Key) int {
	if c := strings.Compare(a.Section, b.Section); c != 0 {
		return c
	}
	return strings.Compare(a.Member, b.Member)
}

// jsonb preserves authority but not object-key or whitespace formatting.
// Never compare through float64: adjacent full-width counters must differ.
func sameValue(a, b []byte) bool {
	if bytes.Equal(a, b) {
		return true
	}
	decode := func(raw []byte) (any, error) {
		var v any
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		err := dec.Decode(&v)
		return v, err
	}
	x, e := decode(a)
	if e != nil {
		return false
	}
	y, e := decode(b)
	return e == nil && reflect.DeepEqual(x, y)
}

func Diff(before, after Document) Patch {
	p := Patch{Set: []Row{}, Delete: []Key{}}
	for k, v := range after {
		old, found := before[k]
		if !found || old.Manifest != v.Manifest || !sameValue(old.JSON, v.JSON) {
			p.Set = append(p.Set, Row{k, v})
		}
	}
	for k := range before {
		if _, found := after[k]; !found {
			p.Delete = append(p.Delete, k)
		}
	}
	slices.SortFunc(p.Set, func(a, b Row) int { return compareKey(a.Key, b.Key) })
	slices.SortFunc(p.Delete, compareKey)
	return p
}
