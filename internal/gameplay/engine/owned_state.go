package engine

import (
	"encoding"
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// cloneOwnedState is the execution clone, equivalent for canonical inputs to
// the former JSON round trip without serializing/reparsing the entire world.
// JSON omission, raw-message escaping, timestamps and custom codecs must remain
// identical. The explicit deny-only preflight flag survives execution clones;
// such counterfactual inputs cannot use durable serialization or artifact hashes.
// A plain shallow copy or JSON-agnostic deep clone is unsafe.
func cloneOwnedState(state State) (State, error) {
	if err := ValidateState(state); err != nil {
		return State{}, err
	}
	value, err := copyJSONValue(reflect.ValueOf(state))
	if err != nil {
		return State{}, err
	}
	next := value.Interface().(State)
	// Denial is monotonic through counterfactual execution branches. Unlike
	// canonical metadata it is never JSON, but dropping it here would launder
	// a nested probe into a current physical source frame.
	next.NativeSourcePreflight = state.NativeSourcePreflight
	if err := normalizeState(&next); err != nil {
		return State{}, err
	}
	return next, nil
}

type jsonCopyField struct {
	index   int
	omit    bool
	ignored bool
}

var jsonCopyPlans sync.Map // reflect.Type -> []jsonCopyField; fixed data-model types only
var jsonMarshalerType = reflect.TypeOf((*json.Marshaler)(nil)).Elem()
var jsonUnmarshalerType = reflect.TypeOf((*json.Unmarshaler)(nil)).Elem()
var textMarshalerType = reflect.TypeOf((*encoding.TextMarshaler)(nil)).Elem()
var textUnmarshalerType = reflect.TypeOf((*encoding.TextUnmarshaler)(nil)).Elem()

// Tile's custom decoder rejects duplicate/null/aliased optional envelope keys.
// A validated typed Tile cannot contain those raw-JSON ambiguities. Copy its
// fields with the ordinary JSON-semantic copier instead of reparsing every map
// cell. Nested native codecs, UTF-8 replacement, omission and ownership remain.
// The alias tracks future Tile fields automatically; this exception is NOT a
// blanket bypass for custom codecs or for untrusted canonical JSON admission.
type tileCopyFields Tile

var tileCopyType = reflect.TypeOf(Tile{})
var tileCopyFieldsType = reflect.TypeOf(tileCopyFields{})

// The queued envelope decoder only rejects raw optional-binding ambiguities.
// Validated typed fields cannot encode duplicate/null/aliased keys. Keep nested
// physical binding and RawMessage codecs, JSON omissions and owned references;
// this does NOT remove untrusted admission or any execution validation/copy.
var queueCopyType = reflect.TypeOf(TurnPolicyCommand{})

// Any future custom encoder invalidates the guard-only decoder assumption.
var queueCopyFieldsEnabled = !queueCopyType.Implements(jsonMarshalerType) &&
	!reflect.PointerTo(queueCopyType).Implements(jsonMarshalerType) &&
	!queueCopyType.Implements(textMarshalerType) &&
	!reflect.PointerTo(queueCopyType).Implements(textMarshalerType)

// The control decoder guards optional history-version raw keys and trailing
// syntax only. Typed validated fields cannot represent those ambiguities. Keep
// complete metadata/work bytes and all upstream state/digest/CAS validation.
var controlCopyType = reflect.TypeOf(AIControlState{})
var controlPointerCopyType = reflect.PointerTo(controlCopyType)
var controlCopyFieldsEnabled = !controlCopyType.Implements(jsonMarshalerType) &&
	!controlPointerCopyType.Implements(jsonMarshalerType) &&
	!controlCopyType.Implements(textMarshalerType) &&
	!controlPointerCopyType.Implements(textMarshalerType)

func customJSONCodec(typ reflect.Type) bool {
	if typ.NumMethod() == 0 && reflect.PointerTo(typ).NumMethod() == 0 {
		return false
	}
	return typ.Implements(jsonMarshalerType) || reflect.PointerTo(typ).Implements(jsonUnmarshalerType) || typ.Implements(textMarshalerType) || reflect.PointerTo(typ).Implements(textUnmarshalerType)
}

// Bulk-copy scalar struct fields; inspect reference/string/float fields only.
// Plans contain types/indices, never game data, and are safe across goroutines.
func jsonCopyFields(typ reflect.Type) []jsonCopyField {
	if found, ok := jsonCopyPlans.Load(typ); ok {
		return found.([]jsonCopyField)
	}
	var fields []jsonCopyField
	for index := 0; index < typ.NumField(); index++ {
		field := typ.Field(index)
		tag := field.Tag.Get("json")
		ignored := tag == "-"
		switch field.Type.Kind() {
		case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			if !ignored && !customJSONCodec(field.Type) {
				continue
			}
		}
		fields = append(fields, jsonCopyField{index: index, ignored: ignored, omit: strings.Contains(","+tag+",", ",omitempty,")})
	}
	actual, _ := jsonCopyPlans.LoadOrStore(typ, fields)
	return actual.([]jsonCopyField)
}

// Maps and custom JSON types (notably time.Time and json.RawMessage) retain their
// actual codec semantics. World arrays and ordinary structs use an owned copy.
// In particular, RawMessage nil becomes literal null unless omitted by its
// enclosing field, and time.Time loses monotonic/named-zone audit-only internals
// exactly as it did in the old round trip.
func jsonCodecCopy(value reflect.Value) (reflect.Value, error) {
	raw, err := json.Marshal(value.Interface())
	if err != nil {
		return reflect.Value{}, err
	}
	next := reflect.New(value.Type())
	if err := json.Unmarshal(raw, next.Interface()); err != nil {
		return reflect.Value{}, err
	}
	return next.Elem(), nil
}

// Field-semantic struct copy, shared with the narrowly admitted typed queue
// envelope. No conversion/interface allocation per queued entry is necessary.
func copyJSONStruct(value reflect.Value) (reflect.Value, error) {
	typ := value.Type()
	next := reflect.New(typ).Elem()
	next.Set(value)
	for _, field := range jsonCopyFields(typ) {
		original := value.Field(field.index)
		if field.ignored || field.omit && jsonEmpty(original) {
			next.Field(field.index).Set(reflect.Zero(original.Type()))
			continue
		}
		copied, err := copyJSONValue(original)
		if err != nil {
			return reflect.Value{}, err
		}
		next.Field(field.index).Set(copied)
	}
	return next, nil
}

func copyJSONPointer(value reflect.Value) (reflect.Value, error) {
	typ := value.Type()
	if value.IsNil() {
		return reflect.Zero(typ), nil
	}
	copied, err := copyJSONValue(value.Elem())
	if err != nil {
		return reflect.Value{}, err
	}
	next := reflect.New(typ.Elem())
	next.Elem().Set(copied)
	return next, nil
}

func copyJSONValue(value reflect.Value) (reflect.Value, error) {
	typ := value.Type()
	if typ == reflect.TypeOf(RulesPin{}) {
		pin := value.Interface().(RulesPin)
		definitions, err := rules.CompactDefinitions(pin.Definitions)
		if err != nil {
			return reflect.Value{}, err
		}
		pin.Definitions = definitions
		if !utf8.ValidString(pin.Version) {
			pin.Version = string([]rune(pin.Version))
		}
		if !utf8.ValidString(pin.ContentHash) {
			pin.ContentHash = string([]rune(pin.ContentHash))
		}
		return reflect.ValueOf(pin), nil
	}
	if typ == tileCopyType {
		copied, err := copyJSONValue(value.Convert(tileCopyFieldsType))
		if err != nil {
			return reflect.Value{}, err
		}
		return copied.Convert(tileCopyType), nil
	}
	if typ == queueCopyType && queueCopyFieldsEnabled {
		return copyJSONStruct(value)
	}
	if controlCopyFieldsEnabled {
		if typ == controlCopyType {
			return copyJSONStruct(value)
		}
		if typ == controlPointerCopyType {
			return copyJSONPointer(value)
		}
	}
	if customJSONCodec(typ) {
		return jsonCodecCopy(value)
	}
	switch value.Kind() {
	case reflect.Struct:
		return copyJSONStruct(value)
	case reflect.Pointer:
		return copyJSONPointer(value)
	case reflect.Slice:
		if typ.Elem() != tileCopyType && typ.Elem() != queueCopyType && typ.Elem() != controlCopyType && customJSONCodec(typ.Elem()) {
			return jsonCodecCopy(value)
		}
		if value.IsNil() {
			return reflect.Zero(typ), nil
		}
		next := reflect.MakeSlice(typ, value.Len(), value.Len())
		switch typ.Elem().Kind() {
		case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			reflect.Copy(next, value)
			return next, nil
		}
		for index := 0; index < value.Len(); index++ {
			copied, err := copyJSONValue(value.Index(index))
			if err != nil {
				return reflect.Value{}, err
			}
			next.Index(index).Set(copied)
		}
		return next, nil
	case reflect.Array:
		next := reflect.New(typ).Elem()
		for index := 0; index < value.Len(); index++ {
			copied, err := copyJSONValue(value.Index(index))
			if err != nil {
				return reflect.Value{}, err
			}
			next.Index(index).Set(copied)
		}
		return next, nil
	case reflect.Map, reflect.Interface:
		// The engine's maps are small specialist maps. JSON's key sorting/collision
		// and interface-number behavior are preserved rather than reimplemented.
		return jsonCodecCopy(value)
	case reflect.String:
		if utf8.ValidString(value.String()) {
			return value, nil
		}
		next := reflect.New(typ).Elem()
		next.SetString(string([]rune(value.String())))
		return next, nil
	case reflect.Float32, reflect.Float64:
		if math.IsNaN(value.Float()) || math.IsInf(value.Float(), 0) {
			return jsonCodecCopy(value)
		}
		return value, nil
	case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return value, nil
	default:
		return jsonCodecCopy(value) // Preserve fail-closed codec behavior for unsupported future fields.
	}
}

// Match encoding/json's omitempty test, not reflect.IsZero for structs/arrays.
func jsonEmpty(value reflect.Value) bool {
	switch value.Kind() {
	case reflect.Array, reflect.Map, reflect.Slice, reflect.String:
		return value.Len() == 0
	case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Float32, reflect.Float64, reflect.Interface, reflect.Pointer:
		return value.IsZero()
	default:
		return false
	}
}
