package engine

import "strings"

// slic.l151 only recognizes // comments terminated by a newline. There is no
// C-style block-comment rule. Preserve quoted strings/identifiers, including
// event mentions, for conservative absence checking. Unsupported/unterminated
// quoting or block syntax fails closed; do not silently reinterpret C/C++ as
// SLIC. The admitted raw closure/hash is never changed by this lexical view.
func nativeSourceScriptLiveText(source string) (string, bool) {
	var out strings.Builder
	for i := 0; i < len(source); {
		if source[i] == '\'' || source[i] == '"' {
			quote := source[i]
			start := i
			i++
			closed := false
			for i < len(source) {
				if source[i] == '\\' {
					if i+1 >= len(source) {
						return "", false
					}
					i += 2
					continue
				}
				if source[i] == quote {
					i++
					closed = true
					break
				}
				if source[i] == '\n' || source[i] == '\r' {
					return "", false
				}
				i++
			}
			if !closed {
				return "", false
			}
			out.WriteString(source[start:i])
			continue
		}
		if source[i] == '/' && i+1 < len(source) {
			if source[i+1] == '*' {
				return "", false
			}
			if source[i+1] == '/' {
				end := strings.IndexByte(source[i+2:], '\n')
				if end < 0 {
					return "", false
				}
				i += end + 3
				out.WriteByte('\n')
				continue
			}
		}
		out.WriteByte(source[i])
		i++
	}
	return out.String(), true
}
