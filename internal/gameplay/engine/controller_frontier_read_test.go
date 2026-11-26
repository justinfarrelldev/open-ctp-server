package engine

import (
	"os"
	"reflect"
	"testing"
)

func TestControllerFrontierReadAdmitsOnce(t *testing.T) {
	path := os.Getenv("CTP_NATIVE_PAIRED_MATCH_STATE")
	if path == "" {
		t.Skip("requires paired matching capture")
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
	var ref NativeSourceCallbackReference
	var opts NativeSourceMatchOptions
	separate := testing.AllocsPerRun(3, func() {
		if err := ValidateState(s); err != nil {
			t.Fatal(err)
		}
		ref, e = CurrentNativeSourceCallbackReference(s, actor, NativeSourceCallbackMatchResources)
		if e != nil {
			t.Fatal(e)
		}
		opts, e = OwnNativeSourceMatchOptions(s, actor)
		if e != nil {
			t.Fatal(e)
		}
	})
	var read ControllerFrontierRead
	combined := testing.AllocsPerRun(3, func() {
		read, e = ValidateAndReadControllerFrontier(s, actor)
		if e != nil {
			t.Fatal(e)
		}
	})
	if read.ReferenceError != nil || read.OptionsError != nil || read.Reference == nil || *read.Reference != ref || !reflect.DeepEqual(read.Options, opts) || opts.Task == nil || combined >= separate {
		t.Fatal("read parity/allocation", combined, separate, read.ReferenceError, read.OptionsError)
	}
	t.Logf("combined %.0f allocations vs %.0f", combined, separate)
	s.NativeSourceTurn.Scheduler.Slots[len(s.NativeSourceTurn.Scheduler.Slots)-1].Work.ExecCounts = nil
	if _, err := ValidateAndReadControllerFrontier(s, actor); err == nil {
		t.Fatal("did not re-admit all scheduler slots")
	}
}
