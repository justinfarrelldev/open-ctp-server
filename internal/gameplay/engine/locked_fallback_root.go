package engine

import (
	"fmt"
	"reflect"
	"time"
)

// The compatibility constructor is allowed to mutate or retain its argument.
// Copy the typed raw image, including nil/empty, unusual text and slice tails.
// JSON would compact or repair precisely the values this API used to observe.
func copyLockedFallbackRoot(root State) (State, error) {
	if root.AIObservationTrace != nil || root.NativePhysicalOrderError != nil {
		return State{}, ErrNativeSourceFrameUnavailable
	}
	copy, err := rawPolicyCopy(reflect.ValueOf(root), make(map[rawPolicyReference]reflect.Value))
	if err != nil {
		return State{}, err
	}
	return copy.Interface().(State), nil
}

type rawPolicyReference struct {
	typ      reflect.Type
	ptr      uintptr
	capacity int
}

func rawPolicyCopy(src reflect.Value, seen map[rawPolicyReference]reflect.Value) (reflect.Value, error) {
	typ := src.Type()
	switch src.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice:
		if src.IsNil() {
			return src, nil
		}
		key := rawPolicyReference{typ: typ, ptr: src.Pointer()}
		if src.Kind() == reflect.Slice {
			key.capacity = src.Cap()
		}
		if v, ok := seen[key]; ok {
			if src.Kind() == reflect.Slice {
				return v.Slice(0, src.Len()), nil
			}
			return v, nil
		}
		switch src.Kind() {
		case reflect.Pointer:
			out := reflect.New(typ.Elem())
			seen[key] = out
			child, err := rawPolicyCopy(src.Elem(), seen)
			if err != nil {
				return reflect.Value{}, err
			}
			out.Elem().Set(child)
			return out, nil
		case reflect.Map:
			// Canonical map keys are scalar; reject new key types rather than
			// accidentally keeping a live alias reachable through a key.
			switch typ.Key().Kind() {
			case reflect.String, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			default:
				return reflect.Value{}, fmt.Errorf("unsupported raw policy map key %v", typ.Key())
			}
			out := reflect.MakeMapWithSize(typ, src.Len())
			seen[key] = out
			it := src.MapRange()
			for it.Next() {
				child, err := rawPolicyCopy(it.Value(), seen)
				if err != nil {
					return reflect.Value{}, err
				}
				out.SetMapIndex(it.Key(), child)
			}
			return out, nil
		case reflect.Slice:
			out := reflect.MakeSlice(typ, src.Cap(), src.Cap())
			seen[key] = out
			all := src.Slice(0, src.Cap())
			if typ.Elem().Kind() == reflect.Uint8 {
				reflect.Copy(out, all)
			} else {
				for i := 0; i < all.Len(); i++ {
					child, err := rawPolicyCopy(all.Index(i), seen)
					if err != nil {
						return reflect.Value{}, err
					}
					out.Index(i).Set(child)
				}
			}
			return out.Slice(0, src.Len()), nil
		}
	case reflect.Struct:
		switch typ {
		case reflect.TypeFor[ArchivedHumanSort](), reflect.TypeFor[frozenSortGeometry](), reflect.TypeFor[sortCheckpoint](), reflect.TypeFor[passCheckpoint]():
			// These contain sealed private wire/geometry only. Their readers
			// return owned data, and their writers replace the receiver.
			return src, nil
		case reflect.TypeFor[time.Time]():
			stamp := src.Interface().(time.Time)
			if stamp.Location() == time.UTC {
				return src, nil
			}
			if stamp != stamp.Round(0) {
				return reflect.Value{}, fmt.Errorf("raw policy time has a private monotonic reading")
			}
			loc := *stamp.Location()
			return reflect.ValueOf(stamp.In(&loc)), nil
		}
		out := reflect.New(typ).Elem()
		for i := 0; i < typ.NumField(); i++ {
			if !typ.Field(i).IsExported() {
				return reflect.Value{}, fmt.Errorf("unsupported private raw policy field %v.%s", typ, typ.Field(i).Name)
			}
			child, err := rawPolicyCopy(src.Field(i), seen)
			if err != nil {
				return reflect.Value{}, err
			}
			out.Field(i).Set(child)
		}
		return out, nil
	case reflect.Array:
		out := reflect.New(typ).Elem()
		for i := 0; i < src.Len(); i++ {
			child, err := rawPolicyCopy(src.Index(i), seen)
			if err != nil {
				return reflect.Value{}, err
			}
			out.Index(i).Set(child)
		}
		return out, nil
	case reflect.Interface:
		if src.IsNil() {
			return src, nil
		}
	case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Float32, reflect.Float64, reflect.String:
		return src, nil
	}
	return reflect.Value{}, fmt.Errorf("unsupported raw policy value %v", typ)
}
