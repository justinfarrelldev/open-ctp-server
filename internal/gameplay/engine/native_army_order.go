package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// Optional source-order and Begin flags gain strict admission. Legacy arrays
// keep their existing decoder/canonical lexical-order semantics.
func (a *Army) UnmarshalJSON(raw []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return fmt.Errorf("army requires object")
	}
	seen := map[string]bool{}
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return err
		}
		field := ""
		for _, name := range []string{"member_order_version", "native_begin", "native_orders"} {
			if strings.EqualFold(key.(string), name) {
				field = name
				break
			}
		}
		if field != "" {
			if seen[field] || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
				return fmt.Errorf("duplicate/null army source %s", field)
			}
			seen[field] = true
		}
	}
	type plain Army
	var out plain
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	*a = Army(out)
	return nil
}
