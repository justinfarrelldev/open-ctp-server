package engine

import "bytes"

// matchesNativeJSONShape is a fast positive check of the outer field names,
// presence and non-null contract, NOT a JSON parser. The caller must still
// unmarshal the complete input (syntax, types, nested codecs and limits).
// Unusual encodings such as escaped keys use the original strict decoder.
func matchesNativeJSONShape(raw []byte, shape *nativeGenesisShape) bool {
	return matchNativeShapeField(raw, shape, "", nil)
}

// On a successful shape match, return the named field as a borrowed window
// for additional raw guards. A failed match provides no usable evidence.
func matchNativeShapeField(raw []byte, shape *nativeGenesisShape, field string, out *[]byte) bool {
	if len(shape.required) != 1 {
		return false
	}
	raw = bytes.TrimSpace(raw)
	if len(raw) < 2 || raw[0] != '{' || raw[len(raw)-1] != '}' {
		return false
	}
	fields := bytes.TrimSpace(raw[1 : len(raw)-1])
	var seen uint64
	for len(fields) > 0 {
		if fields[0] != '"' {
			return false
		}
		end := bytes.IndexByte(fields[1:], '"')
		if end < 0 {
			return false
		}
		key := fields[1 : 1+end]
		id, ok := shape.fieldIDs[string(key)]
		bit := uint64(1) << id
		if !ok || seen&bit != 0 {
			return false
		}
		seen |= bit
		fields = bytes.TrimSpace(fields[end+2:])
		if len(fields) == 0 || fields[0] != ':' {
			return false
		}
		fields = bytes.TrimSpace(fields[1:])
		if len(fields) == 0 || fields[0] == 'n' {
			return false
		}
		// Locate the next top-level comma. Delimiters inside strings/nested
		// values are data; encoding/json independently validates their syntax.
		next := nativeFieldEnd(fields)
		if out != nil && string(key) == field {
			*out = fields[:next]
		}
		if next == len(fields) {
			break
		}
		fields = bytes.TrimSpace(fields[next+1:])
	}
	return seen&shape.required[0] == shape.required[0]
}

func nativeFieldEnd(raw []byte) int {
	depth := 0
	quoted := false
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if quoted {
			switch c {
			case '\\':
				i++
			case '"':
				quoted = false
			}
			continue
		}
		switch c {
		case '"':
			quoted = true
		case '{', '[':
			depth++
		case '}', ']':
			depth--
		case ',':
			if depth == 0 {
				return i
			}
		}
	}
	return len(raw)
}
