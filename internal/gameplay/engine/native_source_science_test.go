package engine

import (
	"math"
	"testing"
)

func TestNativeSourceScienceRetainsSingleDeferredGrantAndExcess(t *testing.T) {
	for _, tc := range []struct {
		name               string
		level, delta, cost int32
		random             bool
		want               int32
		grant              bool
	}{
		{"below cost", 4, 5, 10, false, 9, false},
		{"at cost", 4, 6, 10, false, 0, true},
		{"excess stays banked for later events", 4, 100, 10, false, 94, true},
		{"wonder clamps below-cost balance", 4, 0, 10, true, 0, true},
		{"zero cost still queues only once", 4, 0, 0, false, 4, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, grant, err := nativeSourceScienceBalance(tc.level, tc.delta, tc.cost, tc.random)
			if err != nil || got != tc.want || grant != tc.grant {
				t.Fatalf("%+v: balance=%d grant=%v err=%v", tc, got, grant, err)
			}
		})
	}
}

func TestNativeSourceScienceRejectsOverflowAndNegativeInputs(t *testing.T) {
	for _, tc := range [][3]int32{{math.MaxInt32, 1, 1}, {-1, 0, 1}, {0, -1, 1}, {0, 0, -1}} {
		if _, _, err := nativeSourceScienceBalance(tc[0], tc[1], tc[2], false); err == nil {
			t.Fatal("unsafe source science arithmetic admitted", tc)
		}
	}
}
