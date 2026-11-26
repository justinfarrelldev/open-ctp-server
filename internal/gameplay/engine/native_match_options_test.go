package engine

import (
	"os"
	"reflect"
	"testing"
)

func TestCapturedMatchOptionsBindOnce(t *testing.T) {
	path := os.Getenv("CTP_NATIVE_PAIRED_MATCH_STATE")
	if path == "" {
		t.Skip("requires queued paired match checkpoint")
	}
	raw, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	s, e := DecodeCanonicalStateJSON(raw)
	if e != nil {
		t.Fatal(e)
	}
	actor := "account-8"
	var want NativeSourceMatchOptions
	cold := testing.AllocsPerRun(3, func() {
		want.Refuel, e = OwnNativeSourceRefuelOpportunity(s, actor)
		if e != nil || want.Refuel != nil {
			t.Fatal("fixture refuel", e)
		}
		want.Bombard, e = OwnNativeSourceBombardOpportunity(s, actor)
		if e != nil || want.Bombard != nil {
			t.Fatal("fixture bombard", e)
		}
		want.Strategic, e = OwnNativeStrategicOpportunity(s, actor)
		if e != nil || want.Strategic != nil {
			t.Fatal("fixture strategic", e)
		}
		want.Task, e = OwnNativeSourceMatchingTask(s, actor)
		if e != nil || want.Task == nil {
			t.Fatal("missing task", e)
		}
	})
	var got NativeSourceMatchOptions
	combined := testing.AllocsPerRun(3, func() {
		got, e = OwnNativeSourceMatchOptions(s, actor)
		if e != nil {
			t.Fatal(e)
		}
	})
	if !reflect.DeepEqual(want, got) || combined >= cold*.7 {
		t.Fatal("projection mismatch or duplicate scans", combined, cold)
	}
	t.Logf("%.0f vs %.0f allocations", combined, cold)
	s.NativeSourceTurn.Events.Current.CallbackOrdinal++
	if _, e = OwnNativeSourceMatchOptions(s, actor); e == nil {
		t.Fatal("accepted corrupted current callback")
	}
}
