package jsoncopy

import "reflect"

// An inline boolean/integral array owns no mutable children and needs no UTF8,
// omission or finite-float normalization. Its real codecs/transforms still run
// on the recursive path; this never touches RNG advancement or admission.
func (c *Copier) tryBulkIntegralArray(dst, src reflect.Value) bool {
	typ := src.Type()
	if src.Kind() != reflect.Array || c.transform != nil || (!c.fieldsOnly[typ] && hasCodec(typ)) {
		return false
	}
	elem := typ.Elem()
	if hasCodec(elem) {
		return false
	}
	switch elem.Kind() {
	case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		dst.Set(src)
		return true
	}
	return false
}
