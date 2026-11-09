// Frozen recursive body before fixed-array preparation; source SHA256 29a0bd9b5194c4afed491397c4e8852d806c9a8390007dfc51558e5083ded262.
package jsoncopy

import (
	"math"
	"reflect"
	"unicode/utf8"
)

func bulkReferenceCopy(c *Copier, src reflect.Value) (reflect.Value, error) {
	dst := reflect.New(src.Type()).Elem()
	if err := bulkReferenceCopyInto(c, dst, src, 0); err != nil {
		return reflect.Value{}, err
	}
	return dst, nil
}

func bulkReferenceCopyInto(c *Copier, dst, src reflect.Value, depth int) error {
	typ := src.Type()
	// Bound recursive reflection; deep or cyclic future models retain ordinary
	// JSON's cycle/depth behavior rather than recursing without a limit.
	if depth > 64 {
		return c.codecInto(dst, src)
	}
	transform := c.transform
	if c.typedTransforms != nil {
		transform = c.typedTransforms[typ]
	}
	if transform != nil {
		value, handled, err := transform(src)
		if err != nil {
			return err
		}
		if handled {
			dst.Set(value)
			return nil
		}
	}
	if !c.fieldsOnly[typ] && hasCodec(typ) {
		return c.codecInto(dst, src)
	}
	switch src.Kind() {
	case reflect.Struct:
		p := structPlan(typ)
		if !p.ordinary {
			return c.codecInto(dst, src)
		}
		dst.Set(src)
		for _, f := range p.fields {
			original := src.Field(f.index)
			if f.ignored || f.omit && empty(original) {
				dst.Field(f.index).Set(reflect.Zero(original.Type()))
				continue
			}
			// The whole struct is already copied. Ordinary valid scalar leaves
			// need neither a destination Field nor recursive type/codec dispatch.
			// A model transform or actual codec still takes the unchanged path.
			if f.scalar && c.transform == nil {
				if original.Kind() == reflect.String {
					if utf8.ValidString(original.String()) {
						continue
					}
				} else if value := original.Float(); !math.IsNaN(value) && !math.IsInf(value, 0) {
					continue
				}
			}
			if err := bulkReferenceCopyInto(c, dst.Field(f.index), original, depth+1); err != nil {
				return err
			}
		}
		return nil
	case reflect.Pointer:
		if src.IsNil() {
			dst.Set(reflect.Zero(typ))
			return nil
		}
		next := reflect.New(typ.Elem())
		if err := bulkReferenceCopyInto(c, next.Elem(), src.Elem(), depth+1); err != nil {
			return err
		}
		dst.Set(next)
		return nil
	case reflect.Slice:
		if !c.fieldsOnly[typ.Elem()] && hasCodec(typ.Elem()) {
			return c.codecInto(dst, src)
		}
		if src.IsNil() {
			dst.Set(reflect.Zero(typ))
			return nil
		}
		next := reflect.MakeSlice(typ, src.Len(), src.Len())
		switch typ.Elem().Kind() {
		case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			reflect.Copy(next, src)
		default:
			for n := 0; n < src.Len(); n++ {
				if err := bulkReferenceCopyInto(c, next.Index(n), src.Index(n), depth+1); err != nil {
					return err
				}
			}
		}
		dst.Set(next)
		return nil
	case reflect.Array:
		for n := 0; n < src.Len(); n++ {
			if err := bulkReferenceCopyInto(c, dst.Index(n), src.Index(n), depth+1); err != nil {
				return err
			}
		}
		return nil
	case reflect.Map, reflect.Interface:
		return c.codecInto(dst, src)
	case reflect.String:
		if utf8.ValidString(src.String()) {
			dst.Set(src)
		} else {
			dst.SetString(string([]rune(src.String())))
		}
		return nil
	case reflect.Float32, reflect.Float64:
		if math.IsNaN(src.Float()) || math.IsInf(src.Float(), 0) {
			return c.codecInto(dst, src)
		}
		dst.Set(src)
		return nil
	case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		dst.Set(src)
		return nil
	default:
		return c.codecInto(dst, src)
	}
}
