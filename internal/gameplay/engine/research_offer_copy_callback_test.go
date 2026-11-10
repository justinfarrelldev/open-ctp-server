package engine

import (
	"encoding/json"
	"reflect"
	"testing"
)

type researchOfferCopyCallback struct {
	Run func() `json:"-"`
}

func (c researchOfferCopyCallback) MarshalJSON() ([]byte, error) {
	if c.Run != nil {
		c.Run()
	}
	return []byte(`{}`), nil
}

type researchOfferCopyCallbackFrame struct {
	Before researchOfferCopyCallback `json:"before"`
	Cache  *NativeResearchOfferCache `json:"cache"`
	After  researchOfferCopyCallback `json:"after"`
}

func TestResearchOfferCopyDoesNotCrossBorrowedParentCallbacks(t *testing.T) {
	run := func(optimized bool) (researchOfferCopyCallbackFrame, *NativeResearchOfferCache, int) {
		source := researchOfferCopyFixture()
		calls := 0
		frame := researchOfferCopyCallbackFrame{
			Before: researchOfferCopyCallback{Run: func() { calls++; source.Ages[0] = 9; *source.LastAdvanceID = "before" }},
			Cache:  source,
			After:  researchOfferCopyCallback{Run: func() { calls++; source.Ages[0] = 19; *source.LastAdvanceID = "after" }},
		}
		if optimized {
			out, err := copyJSONValue(reflect.ValueOf(frame))
			if err != nil {
				t.Fatal(err)
			}
			return out.Interface().(researchOfferCopyCallbackFrame), source, calls
		}
		raw, err := json.Marshal(frame)
		if err != nil {
			t.Fatal(err)
		}
		var out researchOfferCopyCallbackFrame
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		return out, source, calls
	}
	got, source, calls := run(true)
	want, _, originalCalls := run(false)
	if !reflect.DeepEqual(got, want) || calls != 2 || originalCalls != 2 || got.Cache.Ages[0] != 9 || *got.Cache.LastAdvanceID != "before" || source.Ages[0] != 19 || *source.LastAdvanceID != "after" {
		t.Fatal("copy crossed parent callback/ownership boundary", calls, originalCalls)
	}
}
