package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

// decodeRequiredRuntimeObject preserves explicit positive zero/false knowledge:
// every listed field occurs exactly once, unknown/null fields fail. Callers
// supply fresh destination maps; consuming the map tracks missing/duplicates.
// Nested closed records use their own decoders; this is encoding admission,
// never a source/personality/execution authority seal.
func decodeRequiredRuntimeObject(raw []byte, fields map[string]any, scope string) error {
	return decodeRuntimeObject(raw, fields, nil, scope)
}

func decodeRuntimeObject(raw []byte, required, optional map[string]any, scope string) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return fmt.Errorf("%s requires object", scope)
	}
	for d.More() {
		token, err = d.Token()
		if err != nil {
			return err
		}
		key, ok := token.(string)
		if !ok {
			return fmt.Errorf("invalid %s key", scope)
		}
		target, ok := required[key]
		if !ok {
			target, ok = optional[key]
			if !ok {
				return fmt.Errorf("unknown/duplicate %s field %q", scope, key)
			}
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("null %s field %q", scope, key)
		}
		if err := json.Unmarshal(value, target); err != nil {
			return err
		}
		delete(required, key)
		delete(optional, key)
	}
	if _, err := d.Token(); err != nil {
		return err
	}
	if len(required) != 0 {
		return fmt.Errorf("missing %s fields", scope)
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("trailing %s data", scope)
	}
	return nil
}
