package diplomacy

import (
	"bytes"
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
func (c *ParticipantCore) UnmarshalJSON(raw []byte) error {
	type plain ParticipantCore
	if len(raw) > 8<<20 {
		return fmt.Errorf("participant source cache exceeds bound")
	}
	if err := participantJSONShape(raw, reflect.TypeOf(plain{})); err != nil {
		return err
	}
	var next plain
	if err := json.Unmarshal(raw, &next); err != nil {
		return err
	}
	*c = ParticipantCore(next)
	return nil
}
