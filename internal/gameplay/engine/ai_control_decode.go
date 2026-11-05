package engine

import (
	"bytes"
	"encoding/json"
	"io"
	"reflect"
	"strings"
)

// Type/index metadata only: no pin, player, work, validation or source authority.
// Unknown codecs/embeddings/ambiguous names use the unchanged original decoder.
var aiControlFields = prepareAIControlFields(reflect.TypeOf(AIControlState{}))

type aiControlField struct {
	name  string
	index int
}

func prepareAIControlFields(root reflect.Type) []aiControlField {
	if root == nil || root.Kind() != reflect.Struct {
		return nil
	}
	var ordinary func(reflect.Type, int) bool
	ordinary = func(t reflect.Type, depth int) bool {
		if depth > 16 || t.NumMethod() != 0 || reflect.PointerTo(t).NumMethod() != 0 {
			return false
		}
		switch t.Kind() {
		case reflect.String, reflect.Bool, reflect.Int, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint32, reflect.Uint64, reflect.Uint8, reflect.Float64:
			return true
		case reflect.Slice, reflect.Pointer:
			return ordinary(t.Elem(), depth+1)
		case reflect.Struct:
			for n := 0; n < t.NumField(); n++ {
				f := t.Field(n)
				if f.Anonymous || f.PkgPath != "" || !ordinary(f.Type, depth+1) {
					return false
				}
			}
			return true
		default:
			return false
		}
	}
	fields := make([]aiControlField, 0, root.NumField())
	for n := 0; n < root.NumField(); n++ {
		f := root.Field(n)
		if f.Anonymous || f.PkgPath != "" || !ordinary(f.Type, 0) {
			return nil
		}
		tag := strings.Split(f.Tag.Get("json"), ",")
		name := tag[0]
		if name == "-" {
			return nil
		}
		if name == "" {
			name = f.Name
		}
		for _, c := range name {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_') {
				return nil
			}
		}
		for _, option := range tag[1:] {
			if option != "" && option != "omitempty" {
				return nil
			}
		}
		for _, other := range fields {
			if strings.EqualFold(other.name, name) {
				return nil
			}
		}
		fields = append(fields, aiControlField{name, n})
	}
	return fields
}

// Decode ordinary fields directly instead of first copying/scanning players as
// RawMessage and then decoding the entire pin again. All errors/uncertain shapes
// rerun the frozen original raw-first path, retaining its first-error ordering.
// Child decoders are closed ordinary stdlib types, never borrowed callbacks.
func decodeAIControlFields(raw []byte) (AIControlState, bool) {
	if aiControlFields == nil {
		return AIControlState{}, false
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return AIControlState{}, false
	}
	var out AIControlState
	target := reflect.ValueOf(&out).Elem()
	seen := make(map[string]bool, 4)
	for d.More() {
		token, err := d.Token()
		if err != nil {
			return AIControlState{}, false
		}
		name, ok := token.(string)
		if !ok {
			return AIControlState{}, false
		}
		var destination any
		for _, field := range aiControlFields {
			if strings.EqualFold(name, field.name) {
				destination = target.Field(field.index).Addr().Interface()
				break
			}
		}
		protected := name == "diplomatic_history_version" || name == "ordinary_body_history_version" || name == "evidence_verification_version" || name == "physical_body_history_version"
		if protected || destination == nil {
			var value json.RawMessage
			if err := d.Decode(&value); err != nil {
				return AIControlState{}, false
			}
			if protected {
				if seen[name] || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
					return AIControlState{}, false
				}
				seen[name] = true
				if destination == nil || json.Unmarshal(value, destination) != nil {
					return AIControlState{}, false
				}
			}
		} else if err := d.Decode(destination); err != nil {
			return AIControlState{}, false
		}
	}
	if token, err := d.Token(); err != nil || token != json.Delim('}') {
		return AIControlState{}, false
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return AIControlState{}, false
	}
	return out, true
}
