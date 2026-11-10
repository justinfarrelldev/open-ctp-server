package engine

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func researchOfferCopyFixture() *NativeResearchOfferCache {
	last := ""
	c := &NativeResearchOfferCache{Version: NativeResearchOfferCacheVersion, Ages: make([]uint16, 32), Offered: make([]bool, 32), JustEnabled: 3, ResetCount: 17, LastAdvanceID: &last}
	for n := range c.Ages {
		c.Ages[n] = uint16(n % int(rules.MaxResearchOfferAge+1))
		c.Offered[n] = n%3 == 0
	}
	return c
}

func originalResearchOfferCopy(value reflect.Value) (reflect.Value, error) {
	// Frozen ordinary marshal -> unmarshal path, independent of ownedStateCopier
	// and its transforms. The original guard decoder remains in production.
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

func TestResearchOfferCopyAllocationBudgetAndCompleteOwnership(t *testing.T) {
	source := researchOfferCopyFixture()
	allocations := testing.AllocsPerRun(100, func() {
		value, err := copyJSONValue(reflect.ValueOf(source))
		if err != nil {
			t.Fatal(err)
		}
		c := value.Interface().(*NativeResearchOfferCache)
		if c == source || !reflect.DeepEqual(c, source) || &c.Ages[0] == &source.Ages[0] || &c.Offered[0] == &source.Offered[0] || c.LastAdvanceID == source.LastAdvanceID {
			t.Fatal("copy is not fully owned/equal")
		}
	})
	if allocations > 8 {
		t.Fatalf("valid typed cache copy allocated %g times; want <=8", allocations)
	}
}

func compareResearchOfferCopy(t *testing.T, source reflect.Value) {
	t.Helper()
	got, err := copyJSONValue(source)
	want, werr := originalResearchOfferCopy(source)
	if (err == nil) != (werr == nil) || err != nil && err.Error() != werr.Error() {
		t.Fatalf("copy error differs: got %v want %v", err, werr)
	}
	if err == nil && !reflect.DeepEqual(got.Interface(), want.Interface()) {
		t.Fatalf("copy value differs: got %#v want %#v", got.Interface(), want.Interface())
	}
}

func TestResearchOfferCopyRetainsOriginalGuardErrorsAndRepresentation(t *testing.T) {
	for _, mode := range []string{"valid", "nil-ages", "nil-offered", "empty-ages", "empty-offered", "different-length", "version", "max-slots", "too-many-slots", "max-age", "invalid-age", "zero-reset", "huge-reset", "negative-reset", "negative-enabled", "too-many-enabled", "nil-last", "utf8-last", "html-last", "known-no-last"} {
		t.Run(mode, func(t *testing.T) {
			c := researchOfferCopyFixture()
			switch mode {
			case "nil-ages":
				c.Ages = nil
			case "nil-offered":
				c.Offered = nil
			case "empty-ages":
				c.Ages = []uint16{}
			case "empty-offered":
				c.Offered = []bool{}
			case "different-length":
				c.Offered = c.Offered[:1]
			case "version":
				c.Version = "unsupported"
			case "max-slots":
				c.Ages = make([]uint16, rules.MaxResearchOfferAdvances)
				c.Offered = make([]bool, len(c.Ages))
			case "too-many-slots":
				c.Ages = make([]uint16, rules.MaxResearchOfferAdvances+1)
				c.Offered = make([]bool, len(c.Ages))
			case "max-age":
				c.Ages[0] = rules.MaxResearchOfferAge
			case "invalid-age":
				c.Ages[0] = rules.MaxResearchOfferAge + 1
			case "zero-reset":
				c.ResetCount = 0
			case "huge-reset":
				c.ResetCount = math.MaxInt64
			case "negative-reset":
				c.ResetCount = -1
			case "negative-enabled":
				c.JustEnabled = -1
			case "too-many-enabled":
				c.JustEnabled = len(c.Ages) + 1
			case "nil-last":
				c.LastAdvanceID = nil
			case "utf8-last":
				value := "a\xffb"
				c.LastAdvanceID = &value
			case "html-last":
				value := "<>&\u2028\u2029\x00"
				c.LastAdvanceID = &value
			}
			t.Run("pointer", func(t *testing.T) { compareResearchOfferCopy(t, reflect.ValueOf(c)) })
			t.Run("value", func(t *testing.T) { compareResearchOfferCopy(t, reflect.ValueOf(*c)) })
		})
	}
	compareResearchOfferCopy(t, reflect.ValueOf((*NativeResearchOfferCache)(nil)))
}

func TestResearchOfferCopyConcurrentReadersDetachEveryChild(t *testing.T) {
	source := researchOfferCopyFixture()
	before := cloneNativeResearchOffers(source)
	var readers sync.WaitGroup
	for n := 0; n < 16; n++ {
		readers.Add(1)
		go func() {
			defer readers.Done()
			for n := 0; n < 50; n++ {
				value, err := copyJSONValue(reflect.ValueOf(source))
				if err != nil {
					t.Error(err)
					return
				}
				c := value.Interface().(*NativeResearchOfferCache)
				c.Ages[0] = 1
				c.Offered[0] = !c.Offered[0]
				*c.LastAdvanceID = "changed"
				c.Version = "changed"
			}
		}()
	}
	readers.Wait()
	if !reflect.DeepEqual(source, before) {
		t.Fatal("concurrent caller outputs alias cache/source")
	}
}

func BenchmarkResearchOfferOwnedCopy(b *testing.B) {
	for _, size := range []int{32, 128} {
		c := researchOfferCopyFixture()
		c.Ages = make([]uint16, size)
		c.Offered = make([]bool, size)
		value := reflect.ValueOf(c)
		for _, implementation := range []struct {
			name string
			run  func(reflect.Value) (reflect.Value, error)
		}{{"original", originalResearchOfferCopy}, {"current", copyJSONValue}} {
			b.Run(fmt.Sprintf("%d/%s", size, implementation.name), func(b *testing.B) {
				b.ReportAllocs()
				for n := 0; n < b.N; n++ {
					out, err := implementation.run(value)
					if err != nil || len(out.Interface().(*NativeResearchOfferCache).Ages) != size {
						b.Fatal(err)
					}
				}
			})
		}
	}
}

func FuzzResearchOfferTypedCopyOriginal(f *testing.F) {
	f.Add([]byte{0, 1, 2, 3}, int64(1), 3, "", NativeResearchOfferCacheVersion)
	f.Add([]byte{255, 0}, int64(math.MaxInt64), -1, "\xff", "wrong")
	f.Fuzz(func(t *testing.T, data []byte, reset int64, enabled int, last, version string) {
		if len(data) > rules.MaxResearchOfferAdvances+1 {
			data = data[:rules.MaxResearchOfferAdvances+1]
		}
		c := &NativeResearchOfferCache{Version: version, Ages: make([]uint16, len(data)), Offered: make([]bool, len(data)), JustEnabled: enabled, ResetCount: reset, LastAdvanceID: &last}
		if strings.HasPrefix(version, "nil") {
			c.LastAdvanceID = nil
		}
		for n, value := range data {
			c.Ages[n] = uint16(value) * uint16(value)
			c.Offered[n] = value&1 != 0
		}
		compareResearchOfferCopy(t, reflect.ValueOf(c))
		compareResearchOfferCopy(t, reflect.ValueOf(*c))
	})
}
