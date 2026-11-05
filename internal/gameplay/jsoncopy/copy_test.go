package jsoncopy

import (
	"encoding/json"
	"math"
	"reflect"
	"strconv"
	"sync"
	"testing"
	"time"
)

type pointerNumber int

func (p *pointerNumber) MarshalJSON() ([]byte, error) { return json.Marshal(int(*p) + 10) }
func (p *pointerNumber) UnmarshalJSON(raw []byte) error {
	var n int
	if err := json.Unmarshal(raw, &n); err != nil {
		return err
	}
	*p = pointerNumber(n - 10)
	return nil
}

type numberHolder struct {
	N pointerNumber `json:"n"`
}
type embeddedBase struct {
	Value int `json:"value"`
}
type unusualModel struct {
	embeddedBase
	Private string `json:"-"`
	Number  int    `json:"number,string"`
}

func golden[T any](t *testing.T, input T) {
	t.Helper()
	raw, oldErr := json.Marshal(input)
	var want T
	if oldErr == nil {
		oldErr = json.Unmarshal(raw, &want)
	}
	got, newErr := Copy(input)
	if (oldErr == nil) != (newErr == nil) || oldErr == nil && !reflect.DeepEqual(got, want) {
		t.Fatalf("JSON semantic copy changed for %T: olderr=%v newerr=%v got=%#v want=%#v", input, oldErr, newErr, got, want)
	}
}
func TestCopyMatchesWholeJSONSemantics(t *testing.T) {
	type value struct {
		ID      string          `json:"id"`
		Data    []byte          `json:"data"`
		Empty   []string        `json:"empty,omitempty"`
		Raw     json.RawMessage `json:"raw"`
		When    time.Time       `json:"when"`
		Count   uint64          `json:"count"`
		Ignored bool            `json:"-"`
		Map     map[string]any  `json:"map"`
	}
	for _, data := range [][]byte{nil, {}, {0xff, 1, 0}} {
		golden(t, value{ID: "bad-\xff", Data: data, Empty: []string{}, Raw: json.RawMessage(` {"a":"<tag>","b":9007199254740993} `), When: time.Unix(100, 0).In(time.FixedZone("named", 3600)), Count: 9007199254740993, Ignored: true, Map: map[string]any{"number": int64(9007199254740993)}})
	}
	golden(t, []numberHolder{{N: 1}, {N: 2}})
	golden(t, &numberHolder{N: 1})
	golden(t, numberHolder{N: 1})
	golden(t, pointerNumber(1))
	// Build the deliberately ambiguous schema dynamically so vet remains useful
	// for actual static model mistakes; keep the exact collision regression.
	typ := reflect.StructOf([]reflect.StructField{{Name: "First", Type: reflect.TypeOf(0), Tag: `json:"same"`}, {Name: "Second", Type: reflect.TypeOf(0), Tag: `json:"same"`}})
	ambiguous := reflect.New(typ).Elem()
	ambiguous.Field(0).SetInt(1)
	ambiguous.Field(1).SetInt(2)
	want, oldErr := CodecCopy(ambiguous)
	got, newErr := ordinary.CopyReflect(ambiguous)
	if oldErr != nil || newErr != nil || !reflect.DeepEqual(got.Interface(), want.Interface()) {
		t.Fatal("ambiguous JSON tags no longer follow codec", oldErr, newErr)
	}
	invalidTag := reflect.StructOf([]reflect.StructField{{Name: "Field", Type: reflect.TypeOf(0), Tag: reflect.StructTag("json:" + strconv.Quote("bad\\name"))}, {Name: "Alias", Type: reflect.TypeOf(0), Tag: `json:"Field"`}})
	invalid := reflect.New(invalidTag).Elem()
	invalid.Field(0).SetInt(1)
	invalid.Field(1).SetInt(2)
	want, oldErr = CodecCopy(invalid)
	got, newErr = ordinary.CopyReflect(invalid)
	if oldErr != nil || newErr != nil || !reflect.DeepEqual(got.Interface(), want.Interface()) {
		t.Fatal("invalid JSON tag codec fallback changed", oldErr, newErr)
	}
	golden(t, unusualModel{embeddedBase: embeddedBase{Value: 4}, Private: "omit", Number: 12})
	golden(t, (*numberHolder)(nil))
	golden[any](t, nil)
	golden[any](t, map[string]any{"number": int64(9007199254740993)})
}
func TestCopyOwnsSlicesPointersAndMaps(t *testing.T) {
	type leaf struct {
		Values []string
		Count  *int
		Map    map[string][]byte
	}
	count := 1
	input := leaf{Values: []string{"own"}, Count: &count, Map: map[string][]byte{"data": {1, 2}}}
	got, err := Copy(input)
	if err != nil {
		t.Fatal(err)
	}
	got.Values[0] = "changed"
	*got.Count = 9
	got.Map["data"][0] = 9
	if input.Values[0] != "own" || count != 1 || input.Map["data"][0] != 1 {
		t.Fatal("copy borrowed mutable input")
	}
}
func TestCopyRetainsErrorsAndBoundsRecursiveReflection(t *testing.T) {
	for _, input := range []any{math.NaN(), math.Inf(1), json.RawMessage(`bad`), make(chan int), func() {}} {
		golden(t, input)
	}
	type link struct{ Next *link }
	cycle := &link{}
	cycle.Next = cycle
	if _, err := Copy(cycle); err == nil {
		t.Fatal("cycle not rejected")
	}
	chain := &link{}
	cursor := chain
	for n := 0; n < 100; n++ {
		cursor.Next = &link{}
		cursor = cursor.Next
	}
	golden(t, chain)
}
func TestCopyPlansConcurrentAndGuardPolicyOwned(t *testing.T) {
	types := []reflect.Type{reflect.TypeOf(numberHolder{})}
	copier := New(types, nil)
	types[0] = reflect.TypeOf(pointerNumber(0))
	if !copier.fieldsOnly[reflect.TypeOf(numberHolder{})] || copier.fieldsOnly[reflect.TypeOf(pointerNumber(0))] {
		t.Fatal("copier retained caller policy slice")
	}
	var wg sync.WaitGroup
	for n := 0; n < 8; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for k := 0; k < 32; k++ {
				input := numberHolder{N: 1}
				if _, err := copier.CopyReflect(reflect.ValueOf(input)); err != nil {
					t.Error(err)
				}
			}
		}()
	}
	wg.Wait()
	// A future custom encoder cannot be waived by fields-only policy.
	policy := New([]reflect.Type{reflect.TypeOf(pointerNumber(0))}, nil)
	v, err := policy.CopyReflect(reflect.ValueOf(pointerNumber(1)))
	if err != nil || v.Interface().(pointerNumber) != -9 {
		t.Fatal("custom encoder bypassed", err)
	}
}
