package engine

import "reflect"

type batchDecodedField struct {
	index int
	clone cursorCopyFunc
}

type batchDecodedFields []batchDecodedField

// Each listed field is locally codec-copied, never inherited from a section or
// changed by normalizeState. These decoders take wire values, not backing
// capacity, as input. When preparation observes identical producer and local
// values, the local field is therefore the exact result of its next codec.
// Clone the decoder storage (including spare elements), not the producer.
var localBatchDecodedFields = func() batchDecodedFields {
	var fields batchDecodedFields
	for _, name := range []string{"NativeDiplomacy", "NativePhysicalOrder", "NativeMapIntelligence", "NativeDiplomaticGenesis"} {
		field, ok := reflect.TypeFor[State]().FieldByName(name)
		if !ok {
			panic(name)
		}
		if clone, ok := cursorCopyPlan(field.Type); ok {
			fields = append(fields, batchDecodedField{field.Index[0], clone})
		}
	}
	return fields
}()

func (fields batchDecodedFields) codecInput(input State) State {
	v := reflect.ValueOf(&input).Elem()
	for _, field := range fields {
		v.Field(field.index).SetZero()
	}
	return input
}

func (fields batchDecodedFields) read(state State) (State, error) {
	if len(fields) == 0 {
		return copyOwnedStateFields(state)
	}
	next, err := copyOwnedStateFields(fields.codecInput(state))
	if err != nil {
		// A sparse state is not the original codec error boundary.
		return copyOwnedStateFields(state)
	}
	src, dst := reflect.ValueOf(state), reflect.ValueOf(&next).Elem()
	for _, field := range fields {
		field.clone(dst.Field(field.index), src.Field(field.index))
	}
	return next, nil
}
