package rules

import "testing"

func TestPinnedControllerVersionsReadExactVerifiedBytes(t *testing.T) {
	r, err := ServerOwnedSyntheticRuleset()
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := CompileRuntime(r.CanonicalJSON, r.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	if n := testing.AllocsPerRun(10, func() {
		v, e := PinnedControllerVersions(r.CanonicalJSON, r.ContentHash)
		if e != nil || v.SourceEvents != runtime.NativeSourceEventsVersion || v.Controller != "" {
			t.Fatal(v, e)
		}
	}); n != 0 {
		t.Fatalf("warm selectors allocated %v", n)
	}
	r.CanonicalJSON[0] = '!'
	if _, err := PinnedControllerVersions(r.CanonicalJSON, r.ContentHash); err == nil {
		t.Fatal("changed definitions authorized by hash")
	}
}
