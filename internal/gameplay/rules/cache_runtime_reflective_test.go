package rules

import "reflect"

// Temporary reflective migration baseline; it does not participate in cache reads.
// Precompute reference-bearing struct fields once. Bulk-copy scalar fields and
// scalar slices: reflecting thousands of individual numeric rule fields would
// otherwise make defensive ownership itself a hot-path cost.
var rulesCloneFields = referenceFields(reflect.TypeOf(RuntimeRules{}))

func referenceFields(root reflect.Type) map[reflect.Type][]int {
	result := make(map[reflect.Type][]int)
	var inspect func(reflect.Type) bool
	inspect = func(typ reflect.Type) bool {
		switch typ.Kind() {
		case reflect.Pointer, reflect.Slice:
			inspect(typ.Elem())
			return true
		case reflect.Map:
			if typ.Key().Kind() != reflect.String {
				panic("unsupported closed rules map key")
			}
			inspect(typ.Elem())
			return true
		case reflect.Struct:
			if fields, ok := result[typ]; ok {
				return len(fields) > 0
			}
			var fields []int
			for i := 0; i < typ.NumField(); i++ {
				if inspect(typ.Field(i).Type) {
					fields = append(fields, i)
				}
			}
			result[typ] = fields
			return len(fields) > 0
		default:
			return false
		}
	}
	inspect(root)
	return result
}

// Struct copying has already preserved nil fields exactly. Do not allocate or
// reflectively write them again. Nested structs and unknown future kinds stay
// on the existing recursive path; this is not JSON/codec or authority caching.
func rulesReferenceNeedsCopy(value reflect.Value) bool {
	switch value.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Map:
		return !value.IsNil()
	default:
		return true
	}
}

func cloneRulesValue(value reflect.Value) reflect.Value {
	switch value.Kind() {
	case reflect.Pointer:
		if value.IsNil() {
			return reflect.Zero(value.Type())
		}
		next := reflect.New(value.Type().Elem())
		next.Elem().Set(cloneRulesValue(value.Elem()))
		return next
	case reflect.Slice:
		if value.IsNil() {
			return reflect.Zero(value.Type())
		}
		next := reflect.MakeSlice(value.Type(), value.Len(), value.Len())
		switch value.Type().Elem().Kind() {
		case reflect.String, reflect.Bool, reflect.Int, reflect.Int32, reflect.Int64, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Float64:
			// In particular, canonical catalogs are large named []byte slices.
			// Own their backing storage without reflecting every scalar byte.
			reflect.Copy(next, value)
			return next
		case reflect.Struct:
			// Own the entire row array once. Copy scalar fields in bulk, then
			// repair ONLY reference-bearing fields directly in those owned rows;
			// avoid allocating a reflected temporary struct for every record.
			reflect.Copy(next, value)
			fields := rulesCloneFields[value.Type().Elem()]
			for i := 0; i < value.Len() && len(fields) != 0; i++ {
				source, target := value.Index(i), next.Index(i)
				for _, index := range fields {
					field := source.Field(index)
					if rulesReferenceNeedsCopy(field) {
						target.Field(index).Set(cloneRulesValue(field))
					}
				}
			}
			return next
		}
		for i := 0; i < value.Len(); i++ {
			next.Index(i).Set(cloneRulesValue(value.Index(i)))
		}
		return next
	case reflect.Map:
		if value.Type().Key().Kind() != reflect.String {
			panic("unsupported closed rules map key")
		}
		if value.IsNil() {
			return reflect.Zero(value.Type())
		}
		next := reflect.MakeMapWithSize(value.Type(), value.Len())
		iter := value.MapRange()
		key := reflect.New(value.Type().Key()).Elem()
		entry := reflect.New(value.Type().Elem()).Elem()
		for iter.Next() {
			// Reuse iterator destinations instead of allocating reflected key
			// and value temporaries per entry. String keys are immutable just
			// like scalar string struct/slice fields; only the map is mutable.
			key.SetIterKey(iter)
			entry.SetIterValue(iter)
			next.SetMapIndex(key, cloneRulesValue(entry))
		}
		return next
	case reflect.Struct:
		fields := rulesCloneFields[value.Type()]
		var next reflect.Value
		for _, index := range fields {
			field := value.Field(index)
			if !rulesReferenceNeedsCopy(field) {
				continue
			}
			if !next.IsValid() {
				next = reflect.New(value.Type()).Elem()
				next.Set(value)
			}
			next.Field(index).Set(cloneRulesValue(field))
		}
		if !next.IsValid() {
			// No mutable references need repair. The caller copies this value
			// just as it already copies scalar-only structs. A nil slice/map/
			// pointer owns no backing storage; nonnil empty values still do.
			return value
		}
		return next
	case reflect.String, reflect.Bool, reflect.Int, reflect.Int32, reflect.Int64, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Float64:
		return value
	default:
		panic("unsupported closed rules leaf " + value.Type().String())
	}
}
