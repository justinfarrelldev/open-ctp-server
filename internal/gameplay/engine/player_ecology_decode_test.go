package engine

import (
	"bytes"
	"encoding/json"
	"math"
	"reflect"
	"testing"
)

func TestPlayerEcologyReadsEachHistoryOnce(t *testing.T) {
	p := NativePlayerEcology{PollutionHistory: make([]int64, nativePollutionHistoryLength), EventHistory: make([]int64, nativeEventPollutionLength)}
	p.PollutionHistory[0] = math.MaxUint32
	p.EventHistory[0] = math.MinInt32
	raw, e := json.Marshal(p)
	if e != nil {
		t.Fatal(e)
	}
	var got NativePlayerEcology
	cost := testing.AllocsPerRun(8, func() {
		if e := got.UnmarshalJSON(raw); e != nil {
			t.Fatal(e)
		}
	})
	t.Logf("ecology decode: %.0f allocations", cost)
	if cost >= nativePollutionHistoryLength {
		t.Fatalf("%.0f allocations for %d integers", cost, nativePollutionHistoryLength)
	}
	if !reflect.DeepEqual(p, got) {
		t.Fatal("boundary integers altered")
	}
	for _, tc := range []struct{ a, b, want string }{{"4294967295", "null", "null source history entry"}, {"-2147483648", "null", "null source history entry"}, {"4294967295", "-1", "source history entry overflow"}, {"-2147483648", "2147483648", "source history entry overflow"}, {"4294967295,", "", "invalid source pollution_history length"}, {"-2147483648,", "", "invalid source event_history length"}} {
		b := bytes.Replace(raw, []byte(tc.a), []byte(tc.b), 1)
		if err := got.UnmarshalJSON(b); err == nil || err.Error() != tc.want {
			t.Fatalf("%s: %v want %s", tc.b, err, tc.want)
		}
	}
	p.OwnerID = "nullable"
	raw, _ = json.Marshal(p)
	if err := got.UnmarshalJSON(raw); err != nil || !reflect.DeepEqual(got, p) {
		t.Fatal("null substring changed valid data", err)
	}
}
