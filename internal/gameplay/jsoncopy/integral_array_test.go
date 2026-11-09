package jsoncopy

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
)

type arrayCodecInt int32

type arrayCodecWords [2]int32

func (arrayCodecWords) MarshalJSON() ([]byte, error) { return nil, fmt.Errorf("codec array denied") }

func (n arrayCodecInt) MarshalJSON() ([]byte, error) { return nil, fmt.Errorf("codec integer denied") }
func TestIntegralArrayBulkCopyIsExactAndDoesNotSkipTransformOrCodec(t *testing.T) {
	src := reflect.ValueOf([56]int32{1, 2, -3})
	dst := reflect.New(src.Type()).Elem()
	if !ordinary.tryBulkIntegralArray(dst, src) || !reflect.DeepEqual(dst.Interface(), src.Interface()) {
		t.Fatal("exact integral array not bulk copied")
	}
	calls := 0
	c := New(nil, func(v reflect.Value) (reflect.Value, bool, error) {
		if v.Kind() == reflect.Int32 {
			calls++
			return reflect.ValueOf(int32(9)), true, nil
		}
		return reflect.Value{}, false, nil
	})
	out, err := c.CopyReflect(src)
	if err != nil || calls != 56 || out.Interface().([56]int32)[0] != 9 {
		t.Fatal("bulk skipped general scalar transforms", calls, err)
	}
	dst = reflect.New(src.Type()).Elem()
	if c.tryBulkIntegralArray(dst, src) {
		t.Fatal("transform array incorrectly batch copied")
	}
	custom := reflect.ValueOf([2]arrayCodecInt{1, 2})
	target := reflect.New(custom.Type()).Elem()
	if ordinary.tryBulkIntegralArray(target, custom) {
		t.Fatal("array integer codec bypassed")
	}
	_, we := json.Marshal(custom.Interface())
	_, ge := ordinary.CopyReflect(custom)
	if we == nil || ge == nil {
		t.Fatal("custom array error lost", we, ge)
	}
	words := reflect.ValueOf(arrayCodecWords{1, 2})
	if ordinary.tryBulkIntegralArray(reflect.New(words.Type()).Elem(), words) {
		t.Fatal("named array codec bypassed")
	}
	_, we = json.Marshal(words.Interface())
	_, ge = ordinary.CopyReflect(words)
	if we == nil || ge == nil || we.Error() != ge.Error() {
		t.Fatal("named array codec error changed", we, ge)
	}
}
func TestIntegralArrayPreparationAllKindsAndFloatStringFallback(t *testing.T) {
	for _, input := range []any{[3]bool{true, false, true}, [3]int{-1, 0, 1}, [2]int8{-128, 127}, [2]int16{-32768, 32767}, [2]int64{-9223372036854775808, 9223372036854775807}, [2]uint{0, ^uint(0)}, [2]uint8{0, 255}, [2]uint16{0, 65535}, [2]uint32{0, 4294967295}, [2]uint64{0, ^uint64(0)}, [0]int32{}, [2]float64{1.25, -2}, [2]string{"text", string([]byte{255})}} {
		src := reflect.ValueOf(input)
		want, we := bulkReferenceCopy(ordinary, src)
		got, ge := ordinary.CopyReflect(src)
		if we != nil || ge != nil || !reflect.DeepEqual(want.Interface(), got.Interface()) {
			t.Fatal("array result changed", input, we, ge)
		}
	}
}

func FuzzIntegralArrayPreparationMatchesFrozenAndStandardJSON(f *testing.F) {
	f.Add([]byte{0, 1, 255, 128})
	f.Fuzz(func(t *testing.T, data []byte) {
		var input [56]int32
		for n, value := range data {
			input[n%len(input)] = input[n%len(input)]*31 + int32(int8(value))
		}
		src := reflect.ValueOf(input)
		want, we := bulkReferenceCopy(ordinary, src)
		got, ge := ordinary.CopyReflect(src)
		if we != nil || ge != nil || !reflect.DeepEqual(got.Interface(), want.Interface()) {
			t.Fatal("frozen array copy differs", we, ge)
		}
		raw, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		var standard [56]int32
		if err := json.Unmarshal(raw, &standard); err != nil {
			t.Fatal(err)
		}
		if got.Interface().([56]int32) != standard {
			t.Fatal("stdlib array copy differs")
		}
	})
}

func BenchmarkIntegralArrayCopyPreparation(b *testing.B) {
	src := reflect.ValueOf([56]int32{1, 2, -3})
	for _, reference := range []bool{true, false} {
		name := "prepared"
		if reference {
			name = "recursive"
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for n := 0; n < b.N; n++ {
				var err error
				if reference {
					_, err = bulkReferenceCopy(ordinary, src)
				} else {
					_, err = ordinary.CopyReflect(src)
				}
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
