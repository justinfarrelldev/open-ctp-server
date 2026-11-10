package rules

import (
	"math"
	"reflect"
	"sync"
	"testing"
)

// Frozen pre-optimization clone. Does not call the new nil-reference predicate.
func originalNilReferenceClone(value reflect.Value) reflect.Value {
	switch value.Kind() {
	case reflect.Pointer:
		if value.IsNil() {
			return reflect.Zero(value.Type())
		}
		next := reflect.New(value.Type().Elem())
		next.Elem().Set(originalNilReferenceClone(value.Elem()))
		return next
	case reflect.Slice:
		if value.IsNil() {
			return reflect.Zero(value.Type())
		}
		next := reflect.MakeSlice(value.Type(), value.Len(), value.Len())
		switch value.Type().Elem().Kind() {
		case reflect.String, reflect.Bool, reflect.Int, reflect.Int32, reflect.Int64, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Float64:
			reflect.Copy(next, value)
			return next
		case reflect.Struct:
			reflect.Copy(next, value)
			fields := rulesCloneFields[value.Type().Elem()]
			for i := 0; i < value.Len() && len(fields) != 0; i++ {
				source, target := value.Index(i), next.Index(i)
				for _, index := range fields {
					target.Field(index).Set(originalNilReferenceClone(source.Field(index)))
				}
			}
			return next
		}
		for i := 0; i < value.Len(); i++ {
			next.Index(i).Set(originalNilReferenceClone(value.Index(i)))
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
			key.SetIterKey(iter)
			entry.SetIterValue(iter)
			next.SetMapIndex(key, originalNilReferenceClone(entry))
		}
		return next
	case reflect.Struct:
		fields := rulesCloneFields[value.Type()]
		if len(fields) == 0 {
			return value
		}
		next := reflect.New(value.Type()).Elem()
		next.Set(value)
		for _, index := range fields {
			next.Field(index).Set(originalNilReferenceClone(value.Field(index)))
		}
		return next
	case reflect.String, reflect.Bool, reflect.Int, reflect.Int32, reflect.Int64, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Float64:
		return value
	default:
		panic("unsupported closed rules leaf " + value.Type().String())
	}
}

// Build a fully populated real model, then independently choose nil/empty/full
// references. Scalars include literal invalid UTF8: Go ownership copying must
// preserve it, not silently become JSON normalization.
func mixedNilRulesValue(typ reflect.Type, data []byte) reflect.Value {
	value := filledRulesValue(typ, "original")
	at := 0
	var mix func(reflect.Value)
	mix = func(v reflect.Value) {
		switch v.Kind() {
		case reflect.Struct:
			for n := 0; n < v.NumField(); n++ {
				mix(v.Field(n))
			}
		case reflect.Pointer, reflect.Slice, reflect.Map:
			mode := byte(2)
			if len(data) > 0 {
				mode = data[at%len(data)] % 3
			}
			at++
			if mode == 0 {
				v.SetZero()
				return
			}
			if mode == 1 && v.Kind() == reflect.Slice {
				v.Set(reflect.MakeSlice(v.Type(), 0, 0))
				return
			}
			if mode == 1 && v.Kind() == reflect.Map {
				v.Set(reflect.MakeMap(v.Type()))
				return
			}
			switch v.Kind() {
			case reflect.Pointer:
				mix(v.Elem())
			case reflect.Slice:
				for n := 0; n < v.Len(); n++ {
					mix(v.Index(n))
				}
			case reflect.Map:
				iter := v.MapRange()
				for iter.Next() {
					child := reflect.New(v.Type().Elem()).Elem()
					child.Set(iter.Value())
					mix(child)
					v.SetMapIndex(iter.Key(), child)
				}
			}
		case reflect.String:
			if len(data) > 0 {
				v.SetString(string(data))
			}
		}
	}
	mix(value)
	return value
}

func mutateMixedRulesCopy(v reflect.Value) {
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			mutateMixedRulesCopy(v.Elem())
		}
	case reflect.Slice:
		for n := 0; n < v.Len(); n++ {
			mutateMixedRulesCopy(v.Index(n))
		}
	case reflect.Map:
		iter := v.MapRange()
		for iter.Next() {
			child := reflect.New(v.Type().Elem()).Elem()
			child.Set(iter.Value())
			mutateMixedRulesCopy(child)
			v.SetMapIndex(iter.Key(), child)
		}
	case reflect.Struct:
		for n := 0; n < v.NumField(); n++ {
			mutateMixedRulesCopy(v.Field(n))
		}
	default:
		mutateRulesLeaves(v)
	}
}

func checkMixedNilRulesCopy(t testing.TB, typ reflect.Type, data []byte) {
	t.Helper()
	source := mixedNilRulesValue(typ, data)
	expected := originalNilReferenceClone(source)
	result := cloneRulesValue(source)
	if !reflect.DeepEqual(result.Interface(), expected.Interface()) {
		t.Fatal("nil/empty/full reference copy changed", typ)
	}
	// Own the top-level Go value just as production cloneRuntime's type assertion
	// and struct-row Set do. Returning an immutable scalar/nil value is permitted.
	owned := reflect.New(typ).Elem()
	owned.Set(result)
	mutateMixedRulesCopy(owned)
	if !reflect.DeepEqual(source.Interface(), expected.Interface()) {
		t.Fatal("copied graph retained mutable input storage", typ)
	}
}

func TestRulesCloneNilScalarBitsAreNotJSONNormalized(t *testing.T) {
	for _, bits := range []uint64{0, 1 << 63, 0x7ff0000000000000, 0xfff0000000000000, 0x7ff8000000001234} {
		input := RuntimeNativeGoods{Version: string([]byte{255, 0, 128}), MinimumValue: math.Float64frombits(bits)}
		actual := cloneRulesValue(reflect.ValueOf(input)).Interface().(RuntimeNativeGoods)
		if actual.Version != input.Version || math.Float64bits(actual.MinimumValue) != bits || actual.Records != nil {
			t.Fatal("Go clone normalized scalar/nil data", bits)
		}
	}
}

func TestRulesCloneNilEmptyAndPopulatedActualModelOracle(t *testing.T) {
	t.Logf("compare all %d closed rules struct models with five nil/empty/full masks", len(rulesCloneFields))
	for typ := range rulesCloneFields {
		for _, data := range [][]byte{{0}, {1}, {2}, {0, 1, 2}, {2, 0, 1, 255, 0, 128}} {
			checkMixedNilRulesCopy(t, typ, data)
		}
	}
}

func TestRulesCloneMixedNilConcurrentOwnership(t *testing.T) {
	source := mixedNilRulesValue(reflect.TypeOf(RuntimeRules{}), []byte{0, 1, 2, 255})
	expected := originalNilReferenceClone(source).Interface()
	var workers sync.WaitGroup
	for range 16 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for range 8 {
				result := cloneRuntime(source.Interface().(RuntimeRules))
				if !reflect.DeepEqual(result, expected) {
					t.Error("concurrent source changed")
					return
				}
				mutateMixedRulesCopy(reflect.ValueOf(&result).Elem())
			}
		}()
	}
	workers.Wait()
	if !reflect.DeepEqual(source.Interface(), expected) {
		t.Fatal("concurrent copies poisoned source")
	}
}

func FuzzRulesCloneMixedNilReferenceOracle(f *testing.F) {
	for _, seed := range [][]byte{{0}, {1}, {2}, {0, 1, 2, 255, 128}} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 64 {
			data = data[:64]
		}
		checkMixedNilRulesCopy(t, reflect.TypeOf(RuntimeRules{}), data)
	})
}
