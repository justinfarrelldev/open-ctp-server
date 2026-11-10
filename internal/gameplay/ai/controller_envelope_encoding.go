package ai

import (
	"encoding/base64"
	"encoding/json"
)

// This is only an optimization bound. Larger values keep the original encoder,
// not an unavailable result or a new work/admission limit. It also bounds length
// arithmetic safely on both 32-bit and 64-bit Go targets.
const maxFastControllerEnvelopeBytes = 8 << 20

// Encoding only; current caller still validates the actual component checksum
// and identity/CAS/source admission independently. The fixed model guard is the
// same no-method/exact-field/tag guard used by canonical envelope decoding.
func marshalControllerEnvelope(envelope controllerComponentEnvelope) ([]byte, error) {
	if !canonicalControllerEnvelopeShape || envelope.Data == nil || len(envelope.Data) > maxFastControllerEnvelopeBytes || !controllerHashValid(envelope.SHA256) {
		return json.Marshal(envelope)
	}
	const prefix = `{"data":"`
	const separator = `","sha256":"`
	const suffix = `"}`
	// Base64 and lowercase hex contain no JSON escapes, invalid UTF8, HTML or
	// separator characters. Preserve exactly json.Marshal's field order/bytes;
	// encode directly into one owned result rather than a temporary buffer.
	n := base64.StdEncoding.EncodedLen(len(envelope.Data))
	out := make([]byte, len(prefix)+n+len(separator)+64+len(suffix))
	at := copy(out, prefix)
	base64.StdEncoding.Encode(out[at:at+n], envelope.Data)
	at += n
	at += copy(out[at:], separator)
	at += copy(out[at:], envelope.SHA256)
	copy(out[at:], suffix)
	return out, nil
}
