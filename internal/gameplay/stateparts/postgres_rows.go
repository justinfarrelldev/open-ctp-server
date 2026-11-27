package stateparts

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// JoinPostgresRows joins payload::text values read directly from PostgreSQL
// jsonb rows. The underlying scalar and nested JSON text is left alone. Only
// containers removed by the row writer need delimiters and object-key order.
// The caller must use the DB reader on unsupported row shapes. This is not a
// serializer for arbitrary JSON text or a substitute for gameplay admission.
func JoinPostgresRows(rows Document) ([]byte, error) { return joinRows(rows, encodePostgresContainer) }

func encodePostgresContainer(container any) ([]byte, error) {
	switch x := container.(type) {
	case []json.RawMessage:
		size := 2
		for _, v := range x {
			size += len(v) + 2
		}
		b := make([]byte, 1, size)
		b[0] = '['
		for i, v := range x {
			if i != 0 {
				b = append(b, ", "...)
			}
			b = append(b, v...)
		}
		return append(b, ']'), nil
	case map[string]json.RawMessage:
		keys := make([]string, 0, len(x))
		size := 2
		for k, v := range x {
			for i := range len(k) {
				if k[i] < 0x20 || k[i] >= 0x7f || k[i] == '"' || k[i] == '\\' {
					return nil, fmt.Errorf("unsupported stored field name %q", k)
				}
			}
			keys = append(keys, k)
			size += len(k) + len(v) + 6
		}
		slices.SortFunc(keys, func(a, b string) int {
			if c := cmp.Compare(len(a), len(b)); c != 0 {
				return c
			}
			return strings.Compare(a, b)
		})
		b := make([]byte, 1, size)
		b[0] = '{'
		for i, k := range keys {
			if i != 0 {
				b = append(b, ", "...)
			}
			b = append(b, '"')
			b = append(b, k...)
			b = append(b, `": `...)
			b = append(b, x[k]...)
		}
		return append(b, '}'), nil
	default:
		return nil, fmt.Errorf("unexpected stored container %T", container)
	}
}
