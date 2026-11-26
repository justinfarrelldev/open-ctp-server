// Package digest checks the spelling of stored content digests.
package digest

import "crypto/sha256"

// IsSHA256 checks syntax only, not whether any payload has this checksum.
func IsSHA256(s string) bool {
	if len(s) != sha256.Size*2 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
