package engine

import "reflect"

// Clone the decoder output, not a semantic cursor projection. A caller can
// reslice a returned field, so even capacity and spare elements are observable.
// Prepare the closed type's reference-bearing branches once. If the schema
// acquires an unsupported reference type, leave the ordinary codec in charge.
type cursorCopyFunc func(dst, src reflect.Value)

var copyDecodedCursor, cursorShapeSupported = cursorCopyPlan(reflect.TypeFor[*NativeParticipantCursor]())

func cursorCopyPlan(t reflect.Type) (cursorCopyFunc, bool) {
	return buildCursorCopyPlan(t, make(map[reflect.Type]bool))
}

func buildCursorCopyPlan(t reflect.Type, visiting map[reflect.Type]bool) (cursorCopyFunc, bool) {
	if visiting[t] {
		return nil, false
	}
	visiting[t] = true
	defer delete(visiting, t)
	childPlan := func(t reflect.Type) (cursorCopyFunc, bool) { return buildCursorCopyPlan(t, visiting) }
	switch t.Kind() {
	case reflect.Pointer:
		child, ok := childPlan(t.Elem())
		return func(d, s reflect.Value) {
			if s.IsNil() {
				return
			}
			v := reflect.New(t.Elem())
			v.Elem().Set(s.Elem())
			if child != nil {
				child(v.Elem(), s.Elem())
			}
			d.Set(v)
		}, ok
	case reflect.Slice:
		child, ok := childPlan(t.Elem())
		return func(d, s reflect.Value) {
			if s.IsNil() {
				return
			}
			n := s.Cap()
			a := s
			if n != s.Len() {
				a = s.Slice(0, n)
			}
			v := reflect.MakeSlice(t, n, n)
			reflect.Copy(v, a)
			if child != nil {
				for i := 0; i < n; i++ {
					child(v.Index(i), a.Index(i))
				}
			}
			if n != s.Len() {
				v = v.Slice(0, s.Len())
			}
			d.Set(v)
		}, ok
	case reflect.Array:
		child, ok := childPlan(t.Elem())
		if child == nil {
			return nil, ok
		}
		return func(d, s reflect.Value) {
			for i := 0; i < t.Len(); i++ {
				child(d.Index(i), s.Index(i))
			}
		}, ok
	case reflect.Struct:
		type field struct {
			i    int
			copy cursorCopyFunc
		}
		var fields []field
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			c, ok := childPlan(f.Type)
			if !ok || c != nil && !f.IsExported() {
				return nil, false
			}
			if c != nil {
				fields = append(fields, field{i, c})
			}
		}
		if len(fields) == 0 {
			return nil, true
		}
		return func(d, s reflect.Value) {
			for _, f := range fields {
				f.copy(d.Field(f.i), s.Field(f.i))
			}
		}, true
	case reflect.Map:
		key, ok := childPlan(t.Key())
		if !ok || key != nil {
			return nil, false
		}
		value, ok := childPlan(t.Elem())
		if !ok || value != nil {
			return nil, false
		}
		return func(d, s reflect.Value) {
			if s.IsNil() {
				return
			}
			v := reflect.MakeMapWithSize(t, s.Len())
			it := s.MapRange()
			for it.Next() {
				v.SetMapIndex(it.Key(), it.Value())
			}
			d.Set(v)
		}, true
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.UnsafePointer:
		return nil, false
	default:
		return nil, true
	}
}

func ownedDecodedCursor(src *NativeParticipantCursor) reflect.Value {
	var dst *NativeParticipantCursor
	v := reflect.ValueOf(&dst).Elem()
	copyDecodedCursor(v, reflect.ValueOf(src))
	return v
}
