// Package jsoncopy makes owned copies of fixed gameplay model values with the
// semantics of encoding/json marshal then unmarshal. It is not validation,
// canonical admission, callback isolation or authority to execute a command.
package jsoncopy

import (
	"encoding"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"strings"
	"sync"
	"unicode/utf8"
)

// Transform is a narrow model-specific value transform. It must be pure and
// independently preserve that type's JSON semantics. Unknown types return false.
type Transform func(reflect.Value) (reflect.Value, bool, error)

// Copier owns an immutable type-only policy and is safe for concurrent readers.
// Inputs must remain immutable during copying, as with encoding/json itself.
type Copier struct {
	fieldsOnly      map[reflect.Type]bool
	transform       Transform
	typedTransforms map[reflect.Type]Transform
}

// New owns its type-only policy. FieldsOnly is ONLY for audited guard-only
// decoders whose raw ambiguities cannot occur in typed values; nested codecs
// still run. Future custom encoders automatically disable that exception.
func New(fieldsOnly []reflect.Type, transform Transform) *Copier {
	c := &Copier{transform: transform}
	if len(fieldsOnly) == 0 {
		return c
	}
	return c.WithFieldsOnly(fieldsOnly...)
}

// WithFieldsOnly derives a copier with additional audited decoder exceptions,
// without mutating the original policy or changing its transforms.
func (c *Copier) WithFieldsOnly(types ...reflect.Type) *Copier {
	next := *c
	next.fieldsOnly = make(map[reflect.Type]bool, len(c.fieldsOnly)+len(types))
	for typ := range c.fieldsOnly {
		next.fieldsOnly[typ] = true
	}
	for _, typ := range types {
		if !hasEncoder(typ) {
			next.fieldsOnly[typ] = true
		}
	}
	return &next
}

// NewTyped binds pure transforms to exact structured model types. It owns the
// type/function map; no gameplay values or admission decisions are retained.
// Slices of model structs can also register an exact bulk copy. Scalar or
// arbitrary collection transforms retain the general New constructor instead.
func NewTyped(fieldsOnly []reflect.Type, transforms map[reflect.Type]Transform) (*Copier, error) {
	owned := make(map[reflect.Type]Transform, len(transforms))
	for typ, fn := range transforms {
		if typ == nil || fn == nil || (typ.Kind() != reflect.Struct && ((typ.Kind() != reflect.Pointer && typ.Kind() != reflect.Slice) || typ.Elem().Kind() != reflect.Struct)) {
			return nil, fmt.Errorf("typed copy transform requires exact structured model type")
		}
		owned[typ] = fn
	}
	c := New(fieldsOnly, nil)
	c.typedTransforms = owned
	return c, nil
}

var ordinary = New(nil, nil)

// Copy makes an owned JSON-semantic copy without any model-specific exceptions.
func Copy[T any](value T) (T, error) {
	var zero T
	source := reflect.ValueOf(value)
	if reflect.TypeOf((*T)(nil)).Elem().Kind() == reflect.Interface {
		source = reflect.ValueOf(&value).Elem()
	}
	copied, err := ordinary.CopyReflect(source)
	if err != nil {
		return zero, err
	}
	if copied.Kind() == reflect.Interface && copied.IsNil() {
		return zero, nil
	}
	return copied.Interface().(T), nil
}
func (c *Copier) CopyReflect(value reflect.Value) (reflect.Value, error) {
	next := reflect.New(value.Type()).Elem()
	if err := c.copyInto(next, value, 0); err != nil {
		return reflect.Value{}, err
	}
	return next, nil
}

var jsonMarshaler = reflect.TypeOf((*json.Marshaler)(nil)).Elem()
var jsonUnmarshaler = reflect.TypeOf((*json.Unmarshaler)(nil)).Elem()
var textMarshaler = reflect.TypeOf((*encoding.TextMarshaler)(nil)).Elem()
var textUnmarshaler = reflect.TypeOf((*encoding.TextUnmarshaler)(nil)).Elem()
var rawMessageType = reflect.TypeOf(json.RawMessage{})

func hasEncoder(typ reflect.Type) bool {
	return typ.Implements(jsonMarshaler) || reflect.PointerTo(typ).Implements(jsonMarshaler) || typ.Implements(textMarshaler) || reflect.PointerTo(typ).Implements(textMarshaler)
}
func hasCodec(typ reflect.Type) bool {
	if typ.NumMethod() == 0 && reflect.PointerTo(typ).NumMethod() == 0 {
		return false
	}
	return hasEncoder(typ) || typ.Implements(jsonUnmarshaler) || reflect.PointerTo(typ).Implements(jsonUnmarshaler) || typ.Implements(textUnmarshaler) || reflect.PointerTo(typ).Implements(textUnmarshaler)
}

// CodecCopy retains actual custom/map/interface semantics, including errors,
// exact RawMessage escaping/compaction and time.Time zone/monotonic normalization.
func CodecCopy(value reflect.Value) (reflect.Value, error) {
	input := value.Interface()
	// encoding/json sees addressable slice/pointer fields and may invoke a
	// pointer-only encoder. Retain that distinction; root values stay ordinary
	// unaddressable values, just as json.Marshal(value) receives them.
	if value.CanAddr() && (reflect.PointerTo(value.Type()).Implements(jsonMarshaler) || reflect.PointerTo(value.Type()).Implements(textMarshaler)) {
		input = value.Addr().Interface()
	}
	raw, err := json.Marshal(input)
	if err != nil {
		return reflect.Value{}, err
	}
	if value.Type() == rawMessageType {
		// Marshal already owns and validates this exact stdlib RawMessage output,
		// including compaction/HTML escaping and nil -> literal null. Its decoder
		// would only validate and append the same bytes again. Keep those owned
		// bytes, NOT the untrusted input; no other custom codec is bypassed.
		return reflect.ValueOf(json.RawMessage(raw)), nil
	}
	next := reflect.New(value.Type())
	if err := json.Unmarshal(raw, next.Interface()); err != nil {
		return reflect.Value{}, err
	}
	return next.Elem(), nil
}

type field struct {
	scalar        bool
	index         int
	omit, ignored bool
}
type plan struct {
	fields   []field
	ordinary bool
}

var plans sync.Map // reflect.Type -> immutable field plan; never gameplay data
func structPlan(typ reflect.Type) plan {
	if found, ok := plans.Load(typ); ok {
		return found.(plan)
	}
	result := plan{ordinary: true}
	names := map[string]bool{}
	for index := 0; index < typ.NumField(); index++ {
		f := typ.Field(index)
		tag := f.Tag.Get("json")
		// Embedded/unexported fields and string-tag subtleties keep their actual
		// codec instead of approximating field promotion or private metadata.
		if f.Anonymous || f.PkgPath != "" || strings.Contains(","+tag+",", ",string,") {
			result.ordinary = false
			break
		}
		ignored := tag == "-"
		parts := strings.Split(tag, ",")
		name := parts[0]
		if name == "" {
			name = f.Name
		}
		// Let encoding/json resolve invalid/unusual tag spelling rather than
		// accidentally changing its fallback name and collision rules.
		for _, r := range name {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
				result.ordinary = false
				break
			}
		}
		if !result.ordinary {
			break
		}
		if !ignored && names[name] {
			result.ordinary = false
			break
		}
		if !ignored {
			names[name] = true
		}
		for _, option := range parts[1:] {
			if option != "" && option != "omitempty" {
				result.ordinary = false
			}
		}
		if !result.ordinary {
			break
		}
		switch f.Type.Kind() {
		case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			if !ignored && !hasCodec(f.Type) {
				continue
			}
		}
		scalar := !ignored && !hasCodec(f.Type) && (f.Type.Kind() == reflect.String || f.Type.Kind() == reflect.Float32 || f.Type.Kind() == reflect.Float64)
		result.fields = append(result.fields, field{scalar: scalar, index: index, ignored: ignored, omit: strings.Contains(","+tag+",", ",omitempty,")})
	}
	actual, _ := plans.LoadOrStore(typ, result)
	return actual.(plan)
}
func (c *Copier) codecInto(dst, src reflect.Value) error {
	value, err := CodecCopy(src)
	if err != nil {
		return err
	}
	dst.Set(value)
	return nil
}
func (c *Copier) copyInto(dst, src reflect.Value, depth int) error {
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
			if err := c.copyInto(dst.Field(f.index), original, depth+1); err != nil {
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
		if err := c.copyInto(next.Elem(), src.Elem(), depth+1); err != nil {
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
		if typ.Elem().Kind() == reflect.Struct && c.tryBulkScalarStructSlice(next, src) {
			dst.Set(next)
			return nil
		}
		switch typ.Elem().Kind() {
		case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			reflect.Copy(next, src)
		default:
			for n := 0; n < src.Len(); n++ {
				if err := c.copyInto(next.Index(n), src.Index(n), depth+1); err != nil {
					return err
				}
			}
		}
		dst.Set(next)
		return nil
	case reflect.Array:
		if c.tryBulkIntegralArray(dst, src) {
			return nil
		}
		for n := 0; n < src.Len(); n++ {
			if err := c.copyInto(dst.Index(n), src.Index(n), depth+1); err != nil {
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
func empty(value reflect.Value) bool {
	switch value.Kind() {
	case reflect.Array, reflect.Map, reflect.Slice, reflect.String:
		return value.Len() == 0
	case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Float32, reflect.Float64, reflect.Interface, reflect.Pointer:
		return value.IsZero()
	default:
		return false
	}
}
