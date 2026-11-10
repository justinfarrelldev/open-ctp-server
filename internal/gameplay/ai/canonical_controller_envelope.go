package ai

import (
	"bytes"
	"encoding/base64"
	"reflect"
)

// Immutable standard base64 alphabet/strict-padding configuration, not gameplay
// data or a retained admission decision.
var canonicalControllerBase64 = base64.StdEncoding.Strict()
var canonicalControllerEnvelopeShape = knownControllerEnvelopeShape(reflect.TypeOf(controllerComponentEnvelope{}))

// Closed type metadata only. Future fields, named field codecs or root methods
// disable the shortcut instead of silently bypassing new decoder semantics.
func knownControllerEnvelopeShape(typ reflect.Type) bool {
	if typ == nil || typ.Kind() != reflect.Struct || typ.NumField() != 2 || typ.NumMethod() != 0 || reflect.PointerTo(typ).NumMethod() != 0 {
		return false
	}
	data, hash := typ.Field(0), typ.Field(1)
	return !data.Anonymous && !hash.Anonymous && data.PkgPath == "" && hash.PkgPath == "" && data.Name == "Data" && hash.Name == "SHA256" && data.Type == reflect.TypeOf([]byte(nil)) && hash.Type == reflect.TypeOf("") && data.Tag == `json:"data"` && hash.Tag == `json:"sha256"`
}

// canonicalControllerEnvelope recognizes ONLY the exact ASCII/base64 two-field
// shape emitted by json.Marshal(controllerComponentEnvelope). It is a decoding
// shortcut, not byte/digest/context or actor/work/source admission. All uncertain
// inputs retain the strict JSON decoder, including its original first error.
func canonicalControllerEnvelope(raw []byte) (controllerComponentEnvelope, bool) {
	const prefix = `{"data":"`
	const separator = `","sha256":"`
	const suffix = `"}`
	const hashBytes = 64
	var envelope controllerComponentEnvelope
	if !canonicalControllerEnvelopeShape {
		return envelope, false
	}
	dataEnd := len(raw) - len(separator) - hashBytes - len(suffix)
	if dataEnd < len(prefix) || !bytes.HasPrefix(raw, []byte(prefix)) || !bytes.HasSuffix(raw, []byte(suffix)) {
		return envelope, false
	}
	hashStart := dataEnd + len(separator)
	if !bytes.Equal(raw[dataEnd:hashStart], []byte(separator)) {
		return envelope, false
	}
	hash := raw[hashStart : hashStart+hashBytes]
	// Do not turn malformed JSON strings into semantic hash errors. Noncanonical
	// hashes, escapes, quotes, Unicode and controls all use the unchanged parser.
	for _, v := range hash {
		if !(v >= '0' && v <= '9' || v >= 'a' && v <= 'f') {
			return envelope, false
		}
	}
	data := raw[len(prefix):dataEnd]
	for _, v := range data {
		// StdEncoding also ignores CR/LF, but literal CR/LF is INVALID JSON here.
		if !(v >= 'A' && v <= 'Z' || v >= 'a' && v <= 'z' || v >= '0' && v <= '9' || v == '+' || v == '/' || v == '=') {
			return envelope, false
		}
	}
	decoded := make([]byte, base64.StdEncoding.DecodedLen(len(data)))
	n, err := canonicalControllerBase64.Decode(decoded, data)
	if err != nil {
		return envelope, false
	}
	envelope.Data = decoded[:n]
	envelope.SHA256 = string(hash)
	return envelope, true
}
