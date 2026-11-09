package jsoncopy

import (
	"math"
	"reflect"
	"unicode/utf8"
)

// tryBulkScalarStructSlice accepts ONLY ordinary inline scalar rows without
// codecs or transforms. No borrowed function can run during the scan/copy, so
// reading a later row early cannot cross a callback that mutates that row.
// Uncertain shapes/values keep the original recursive path and its exact errors.
func (c *Copier) tryBulkScalarStructSlice(dst, src reflect.Value) bool {
	if src.Kind() != reflect.Slice || dst.Type() != src.Type() || dst.Len() != src.Len() || src.IsNil() || src.Type().Elem().Kind() != reflect.Struct || c.transform != nil {
		return false
	}
	typ := src.Type().Elem()
	if c.typedTransforms[typ] != nil || hasCodec(typ) {
		return false
	}
	p := structPlan(typ)
	if !p.ordinary {
		return false
	}
	// Integral/bool noncodec fields are already absent from the ordinary plan.
	// Reject every other field except actual codec-free string/float leaves.
	for _, f := range p.fields {
		if !f.scalar || f.ignored {
			return false
		}
	}
	for n := 0; n < src.Len(); n++ {
		row := src.Index(n)
		for _, f := range p.fields {
			value := row.Field(f.index)
			if value.Kind() == reflect.String {
				if !utf8.ValidString(value.String()) {
					return false
				}
			} else if number := value.Float(); math.IsNaN(number) || math.IsInf(number, 0) || (f.omit && number == 0 && math.Signbit(number)) {
				return false
			}
		}
	}
	reflect.Copy(dst, src)
	return true
}
