package engine

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
)

// Compare complete root fields (including separators) in encoder order. The
// hint is private typed state, not an index supplied with untrusted bytes.
func admitHintFields(s State, replyActor string, locked []byte) bool {
	if len(locked) == 0 || locked[0] != '{' {
		return false
	}
	scan := hintFieldScan{rest: locked[1:], guards: make([][]byte, len(canonicalSourceJSONGuards))}
	v := reflect.ValueOf(s)
	for _, f := range batchFields {
		obj, err := f.encode(v)
		if err != nil || !scan.field(f.name, obj) {
			return false
		}
	}
	if replyActor != "" {
		obj, err := json.Marshal(struct {
			Actor string `json:"diplomatic_reply_actor"`
		}{replyActor})
		if err != nil || !scan.field("diplomatic_reply_actor", obj) {
			return false
		}
	}
	if len(scan.rest) != 1 || scan.rest[0] != '}' {
		return false
	}
	if err := checkCityProductionMetadataObject(hintObject(scan.cities)); err != nil {
		return false
	}
	for i, guard := range canonicalSourceJSONGuards {
		if err := guard.validate(hintObject(scan.guards[i])); err != nil {
			return false
		}
	}
	return true
}

type hintFieldScan struct {
	rest    []byte
	started bool
	cities  []byte
	guards  [][]byte
}

func (s *hintFieldScan) field(name string, object []byte) bool {
	if len(object) == 2 {
		return true
	} // omitempty encoded a standalone {}
	if s.started {
		if len(s.rest) == 0 || s.rest[0] != ',' {
			return false
		}
		s.rest = s.rest[1:]
	}
	s.started = true
	rest, equal := bytes.CutPrefix(s.rest, object[1:len(object)-1])
	if !equal {
		return false
	}
	s.rest = rest
	if strings.EqualFold(name, "cities") {
		s.cities = joinHintField(s.cities, object)
	}
	for i, g := range canonicalSourceJSONGuards {
		for _, key := range g.fields {
			if strings.EqualFold(name, key) || strings.ToLower(name) == key {
				s.guards[i] = joinHintField(s.guards[i], object)
				break
			}
		}
	}
	return true
}

func hintObject(object []byte) []byte {
	if object == nil {
		return []byte("{}")
	}
	return object
}

// Single-field projections share immutable bytes. A second field must allocate:
// multiple guards may be looking at the first object's closing brace.
func joinHintField(prefix, object []byte) []byte {
	if prefix == nil {
		return object
	}
	joined := make([]byte, 0, len(prefix)+len(object)-1)
	joined = append(joined, prefix[:len(prefix)-1]...)
	joined = append(joined, ',')
	return append(joined, object[1:]...)
}
