package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

func (q *TurnPolicyCommand) UnmarshalJSON(raw []byte) error {
	type wire TurnPolicyCommand
	var v wire
	if physicalQueueBindingAbsent(raw) {
		if err := json.Unmarshal(raw, &v); err != nil {
			return err
		}
		*q = TurnPolicyCommand(v)
		return nil
	}
	// Legacy queue fields keep their existing decoder semantics. The new optional
	// guard cannot be null, duplicated or shadowed by a case-folded spelling.
	d := json.NewDecoder(bytes.NewReader(raw))
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		return fmt.Errorf("queued command requires object")
	}
	seen := false
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		if strings.EqualFold(key.(string), "native_physical_binding") {
			if key != "native_physical_binding" || seen || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
				return fmt.Errorf("duplicate/null/aliased physical queue binding")
			}
			seen = true
		}
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return err
	}
	*q = TurnPolicyCommand(v)
	return nil
}

// A one-sided absence proof, never an alternate JSON parser. Only an ASCII,
// escape-free object with NO case-folded optional marker can skip token guards.
// Escaped keys, Unicode folds, marker substrings (even in values) and everything
// uncertain retain the exact old decoder. Plain Unmarshal still validates every
// legacy field/type/number, rejects malformed JSON and owns nested raw payloads.
func physicalQueueBindingAbsent(raw []byte) bool {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return false
	}
	const marker = "native_physical_binding"
	for n, c := range raw {
		if c == '\\' || c >= 0x80 {
			return false
		}
		if c != 'n' && c != 'N' || n+len(marker) > len(raw) {
			continue
		}
		match := true
		for k := 0; k < len(marker); k++ {
			actual := raw[n+k]
			if actual >= 'A' && actual <= 'Z' {
				actual += 'a' - 'A'
			}
			if actual != marker[k] {
				match = false
				break
			}
		}
		if match {
			return false
		}
	}
	return true
}

// Normalized evidence requests have one spelling/key per concept. JSONB object
// formatting/order is harmless; duplicate or case-aliased keys are not evidence.
func validatePhysicalEvidenceJSONKeys(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	type frame struct {
		object, key bool
		seen        map[string]bool
	}
	var stack []frame
	for {
		token, err := d.Token()
		if err == io.EOF {
			if len(stack) != 0 {
				return fmt.Errorf("unfinished physical evidence JSON")
			}
			return nil
		}
		if err != nil {
			return err
		}
		if delim, ok := token.(json.Delim); ok && (delim == '}' || delim == ']') {
			if len(stack) == 0 {
				return fmt.Errorf("invalid physical evidence JSON")
			}
			stack = stack[:len(stack)-1]
			continue
		}
		if len(stack) > 0 {
			p := &stack[len(stack)-1]
			if p.object && p.key {
				key, ok := token.(string)
				if !ok || key != strings.ToLower(key) || p.seen[key] {
					return fmt.Errorf("duplicate/aliased physical evidence key")
				}
				p.seen[key] = true
				p.key = false
				continue
			}
		}
		if delim, ok := token.(json.Delim); ok {
			if len(stack) > 0 && stack[len(stack)-1].object {
				stack[len(stack)-1].key = true
			}
			f := frame{object: delim == '{', key: delim == '{'}
			if f.object {
				f.seen = map[string]bool{}
			}
			stack = append(stack, f)
		} else if len(stack) > 0 && stack[len(stack)-1].object {
			stack[len(stack)-1].key = true
		}
	}
}
