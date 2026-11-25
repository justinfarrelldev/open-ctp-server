package engine

import (
	"bytes"
	"encoding/binary"
)

// These child keys are the complete dependencies of the audited raw guards.
// Root dependencies are derived from the live guard table, not duplicated here.
// exact_health conservatively covers the independently developed legacy child;
// unselected old runtimes still use their unchanged ordinary decoding semantics.
var canonicalSourceChildKeys = []string{
	"native_trader_position", "native_movement", "native_health", "native_vision", "exact_health",
	"native_environment", "native_cell_objects", "native", "native_transit",
}
var canonicalSourceAbsenceKeys = func() [][]byte {
	var keys [][]byte
	for _, key := range canonicalSourceChildKeys {
		keys = append(keys, []byte(key))
	}
	for _, guard := range canonicalSourceJSONGuards {
		for _, field := range guard.fields {
			// Container shape is proved by successful typed decoding, not by this scan.
			if field != "units" && field != "tiles" && field != "pollution" {
				keys = append(keys, []byte(field))
			}
		}
	}
	return keys
}()

// Derived once from the complete same guard/child inventory above. The plan
// contains only immutable protected identifiers, never world values or approval.
// EqualFold rejects different lengths anyway; avoid those unrelated comparisons.
var canonicalSourceKeysByLength = func() map[int][][]byte {
	plan := make(map[int][][]byte)
	for _, key := range canonicalSourceAbsenceKeys {
		plan[len(key)] = append(plan[len(key)], key)
	}
	return plan
}()

func canonicalSourceKeyCandidates(length int) [][]byte {
	return canonicalSourceKeysByLength[length]
}

// A one-sided absence proof, NOT a JSON parser or state admission. Only an
// escape-free ASCII object with no protected quoted token anywhere qualifies.
// Values/nested unknown keys may conservatively force fallback too. Unicode,
// escapes, malformed quote structure and every uncertainty retain ordinary raw
// guards. Successful complete typed decoding is mandatory before skipping them.
func canonicalSourceKeysAbsent(raw []byte) bool {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return false
	}
	if bytes.IndexByte(raw, '\\') >= 0 {
		return false
	}
	// Standard bounded unaligned reads, not unsafe aliasing: inspect the high
	// bit of eight bytes together, then the remainder. All non-ASCII bytes
	// (valid Unicode OR malformed UTF-8) still force the original raw guards.
	index := 0
	for ; len(raw)-index >= 8; index += 8 {
		if binary.LittleEndian.Uint64(raw[index:index+8])&0x8080808080808080 != 0 {
			return false
		}
	}
	for ; index < len(raw); index++ {
		if raw[index] >= 0x80 {
			return false
		}
	}
	for index := 0; index < len(raw); {
		next := bytes.IndexByte(raw[index:], '"')
		if next < 0 {
			return true
		}
		index += next + 1
		end := bytes.IndexByte(raw[index:], '"')
		if end < 0 {
			return false
		}
		token := raw[index : index+end]
		for _, key := range canonicalSourceKeyCandidates(len(token)) {
			if bytes.EqualFold(token, key) {
				return false
			}
		}
		index += end + 1
	}
	return true
}
