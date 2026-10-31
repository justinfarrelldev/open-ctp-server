package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// Only the new optional source-order marker gains strict admission. Legacy
// arrays keep their existing decoder/canonical lexical-order semantics.
func (a *Army) UnmarshalJSON(raw []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return fmt.Errorf("army requires object")
	}
	seen := false
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return err
		}
		if strings.EqualFold(key.(string), "member_order_version") {
			if seen || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
				return fmt.Errorf("duplicate/null army source member order")
			}
			seen = true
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
