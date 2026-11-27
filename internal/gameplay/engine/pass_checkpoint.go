package engine

import (
	"encoding/base64"
	"encoding/json"
)

// passCheckpoint holds exact binary component evidence, not UTF-8 text. The
// zero value is JSON null; a present empty payload is the base64 string "".
// Copies share only immutable string storage, never a writable slice.
type passCheckpoint struct {
	raw     string
	present bool
}

func freezePassCheckpoint(b []byte) passCheckpoint {
	return passCheckpoint{raw: string(b), present: b != nil}
}
func (p passCheckpoint) bytes() []byte {
	if !p.present {
		return nil
	}
	return []byte(p.raw)
}
func (p passCheckpoint) MarshalJSON() ([]byte, error) {
	if !p.present {
		return []byte("null"), nil
	}
	dst := make([]byte, 2+base64.StdEncoding.EncodedLen(len(p.raw)))
	dst[0], dst[len(dst)-1] = '"', '"'
	base64.StdEncoding.Encode(dst[1:], []byte(p.raw))
	return dst, nil
}
func (p *passCheckpoint) UnmarshalJSON(raw []byte) error {
	var b []byte
	if err := json.Unmarshal(raw, &b); err != nil {
		return err
	}
	*p = freezePassCheckpoint(b)
	return nil
}
