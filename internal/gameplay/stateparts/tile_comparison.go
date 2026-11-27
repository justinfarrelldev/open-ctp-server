package stateparts

import (
	"bytes"
	"unicode/utf8"

	"github.com/mailru/easyjson/jlexer"
)

// sameIndexedTileValue is a positive-only comparison of two already parsed
// row windows. PG jsonb orders object members differently from encoding/json.
// Match their small objects by literal keys and arrays by position without
// allocating two interface trees. Unsupported shapes go to the usual Diff;
// in particular do not reinterpret numbers, escapes, or duplicate keys. This
// is not a parser for untrusted input and never supplies writer bytes.
func sameIndexedTileValue(a, b []byte, depth int) bool {
	if bytes.Equal(a, b) {
		return true
	}
	if len(a) == 0 || len(b) == 0 || a[0] != b[0] || depth >= 8 {
		return false
	}
	left, right := jlexer.Lexer{Data: a}, jlexer.Lexer{Data: b}
	switch a[0] {
	case '[':
		left.Delim('[')
		right.Delim('[')
		for left.Ok() && right.Ok() && !left.IsDelim(']') && !right.IsDelim(']') {
			if !sameIndexedTileValue(left.Raw(), right.Raw(), depth+1) {
				return false
			}
			left.WantComma()
			right.WantComma()
		}
		return left.IsDelim(']') && right.IsDelim(']') && left.Ok() && right.Ok()
	case '{':
		return sameIndexedTileObject(&left, &right, depth)
	}
	return false
}

// Erase matched members so a repeated key cannot match twice. Keep this
// scratch bounded independently of input size: larger objects use Diff.
func sameIndexedTileObject(left, right *jlexer.Lexer, depth int) bool {
	var members [24]struct{ key, value []byte }
	n := 0
	left.Delim('{')
	for left.Ok() && !left.IsDelim('}') {
		if n == len(members) {
			return false
		}
		k := left.Raw()
		if bytes.IndexByte(k, '\\') >= 0 || !utf8.Valid(k) {
			return false
		}
		for i := 0; i < n; i++ {
			if bytes.Equal(k, members[i].key) {
				return false
			}
		}
		left.WantColon()
		members[n].key, members[n].value = k, left.Raw()
		n++
		left.WantComma()
	}
	if !left.Ok() {
		return false
	}
	right.Delim('{')
	for right.Ok() && !right.IsDelim('}') {
		key := right.Raw()
		right.WantColon()
		value := right.Raw()
		i := 0
		for i < n && !bytes.Equal(members[i].key, key) {
			i++
		}
		if i == n || !sameIndexedTileValue(members[i].value, value, depth+1) {
			return false
		}
		n--
		members[i] = members[n]
		right.WantComma()
	}
	return right.Ok() && n == 0
}
