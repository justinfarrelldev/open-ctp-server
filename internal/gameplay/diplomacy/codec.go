package diplomacy

import (
	"bytes"
	"encoding"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
)

func participantJSONShape(raw []byte, typ reflect.Type) error {
	if typ.Kind() == reflect.Pointer {
		if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			return nil
		}
		return participantJSONShape(raw, typ.Elem())
	}
	if typ.Kind() == reflect.Slice || typ.Kind() == reflect.Array {
		if typ.Kind() == reflect.Slice && bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			return nil
		}
		var rows []json.RawMessage
		if err := json.Unmarshal(raw, &rows); err != nil {
			return err
		}
		if typ.Kind() == reflect.Array && len(rows) != typ.Len() {
			return fmt.Errorf("invalid participant source array width")
		}
		for _, row := range rows {
			if err := participantJSONShape(row, typ.Elem()); err != nil {
				return err
			}
		}
		return nil
	}
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return fmt.Errorf("null participant source scalar")
	}
	if typ.Kind() != reflect.Struct {
		return nil
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return fmt.Errorf("participant source object required")
	}
	fields := map[string]reflect.Type{}
	for n := 0; n < typ.NumField(); n++ {
		f := typ.Field(n)
		name := strings.Split(f.Tag.Get("json"), ",")[0]
		if name == "" {
			name = f.Name
		}
		fields[name] = f.Type
	}
	for d.More() {
		token, err = d.Token()
		if err != nil {
			return err
		}
		name := token.(string)
		field, ok := fields[name]
		if !ok {
			return fmt.Errorf("unknown/duplicate participant source field")
		}
		delete(fields, name)
		var value json.RawMessage
		if err = d.Decode(&value); err != nil {
			return err
		}
		if err = participantJSONShape(value, field); err != nil {
			return err
		}
	}
	if _, err = d.Token(); err != nil {
		return err
	}
	if len(fields) != 0 {
		return fmt.Errorf("missing participant source field")
	}
	return nil
}

type plainParticipantCore ParticipantCore

// A value encoded by this closed graph has exactly the required field set and
// array widths. Disable the shortcut if a future field can omit a key, flatten
// an embedded struct, or choose its own wire representation.
var canonicalCoreShape = plainParticipantShape(reflect.TypeFor[plainParticipantCore](), map[reflect.Type]bool{})

func plainParticipantShape(t reflect.Type, visiting map[reflect.Type]bool) bool {
	if visiting[t] {
		return false
	}
	for _, codec := range []reflect.Type{reflect.TypeFor[json.Marshaler](), reflect.TypeFor[json.Unmarshaler](), reflect.TypeFor[encoding.TextMarshaler](), reflect.TypeFor[encoding.TextUnmarshaler]()} {
		if t.Implements(codec) || reflect.PointerTo(t).Implements(codec) {
			return false
		}
	}
	visiting[t] = true
	defer delete(visiting, t)
	switch t.Kind() {
	case reflect.Bool, reflect.String, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Float32, reflect.Float64:
		return true
	case reflect.Slice:
		if t.Elem().Kind() == reflect.Uint8 { // JSON represents byte slices as base64, not arrays.
			return false
		}
		fallthrough
	case reflect.Pointer, reflect.Array:
		return plainParticipantShape(t.Elem(), visiting)
	case reflect.Struct:
		names := map[string]bool{}
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			name := f.Tag.Get("json")
			if name == "" {
				name = f.Name
			}
			const plainNameChars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_"
			if !f.IsExported() || f.Anonymous || names[name] || strings.Trim(name, plainNameChars) != "" || !plainParticipantShape(f.Type, visiting) {
				return false
			}
			names[name] = true
		}
		return true
	}
	return false
}

func (c *ParticipantCore) UnmarshalJSON(raw []byte) error {
	if len(raw) > 8<<20 {
		return fmt.Errorf("participant source cache exceeds bound")
	}
	var next plainParticipantCore
	if canonicalCoreShape {
		decodeErr := json.Unmarshal(raw, &next)
		if decodeErr == nil {
			if canonical, err := json.Marshal(next); err == nil && bytes.Equal(raw, canonical) {
				*c = ParticipantCore(next)
				return nil
			}
		}
		// Preserve strict diagnostics and accept valid noncanonical encodings.
		if err := participantJSONShape(raw, reflect.TypeFor[plainParticipantCore]()); err != nil {
			return err
		}
		if decodeErr != nil {
			return decodeErr
		}
		*c = ParticipantCore(next)
		return nil
	}
	if err := participantJSONShape(raw, reflect.TypeFor[plainParticipantCore]()); err != nil {
		return err
	}
	if err := json.Unmarshal(raw, &next); err != nil {
		return err
	}
	*c = ParticipantCore(next)
	return nil
}
