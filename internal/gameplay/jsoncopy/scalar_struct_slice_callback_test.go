package jsoncopy

import (
	"encoding/json"
	"reflect"
	"testing"
)

type scalarSliceEncodedInt int

func (v scalarSliceEncodedInt) MarshalJSON() ([]byte, error) { return json.Marshal(int(v) + 1) }

type scalarSliceEncodedRow struct{ Value int }

func (v scalarSliceEncodedRow) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct{ Value int }{Value: v.Value + 1})
}

type scalarSliceDecodedRow struct{ Value int }

func (v *scalarSliceDecodedRow) UnmarshalJSON(raw []byte) error {
	type plain scalarSliceDecodedRow
	var p plain
	if err := json.Unmarshal(raw, &p); err != nil {
		return err
	}
	v.Value = p.Value + 3
	return nil
}

func TestScalarStructSliceNeverBatchesActualCodecs(t *testing.T) {
	for _, rows := range []any{[]struct{ Value scalarSliceEncodedInt }{{5}}, []scalarSliceEncodedRow{{7}}, []scalarSliceDecodedRow{{9}}} {
		src := reflect.ValueOf(rows)
		dst := reflect.MakeSlice(src.Type(), src.Len(), src.Len())
		if ordinary.tryBulkScalarStructSlice(dst, src) {
			t.Fatal("actual row/field codec accepted", src.Type())
		}
		expected := reflect.New(src.Type())
		raw, err := json.Marshal(rows)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, expected.Interface()); err != nil {
			t.Fatal(err)
		}
		actual, err := ordinary.CopyReflect(src)
		if err != nil || !reflect.DeepEqual(actual.Interface(), expected.Elem().Interface()) {
			t.Fatal("actual codec result changed", rows, err)
		}
	}
	// A field-only guard exception is not evidence of absence of callbacks.
	c := New([]reflect.Type{reflect.TypeOf(scalarSliceDecodedRow{})}, nil)
	src := reflect.ValueOf([]scalarSliceDecodedRow{{7}})
	dst := reflect.MakeSlice(src.Type(), src.Len(), src.Len())
	if c.tryBulkScalarStructSlice(dst, src) {
		t.Fatal("fields-only is not a batch codec whitelist")
	}
}

func TestScalarStructSliceRowTransformCanStillMutateLaterRow(t *testing.T) {
	rows := []scalarSliceRow{{ID: "first"}, {ID: "before"}}
	calls := 0
	c, err := NewTyped(nil, map[reflect.Type]Transform{reflect.TypeOf(scalarSliceRow{}): func(v reflect.Value) (reflect.Value, bool, error) {
		calls++
		if calls == 1 {
			rows[1].ID = "after"
		}
		return v, false, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.CopyReflect(reflect.ValueOf(rows))
	if err != nil || calls != 2 || got.Interface().([]scalarSliceRow)[1].ID != "after" {
		t.Fatal("row transform read order changed", got, err, calls)
	}
}
