package ctp2rng

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
)

func TestOriginalGeneratorMatchesCompiledCTP2Oracle(t *testing.T) {
	r := New(123)
	want := []int{543254104, 552583698, 347644876} // independently compiled RandGen.cpp, seed 123
	got := []int{r.Next(1000000000), r.Next(1000000000), r.Next(1000000000)}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("source RNG=%v", got)
	}
}

func TestOriginalGeneratorMatches4096SourceDrawsIncludingNegativeSeeds(t *testing.T) {
	for seed, want := range map[int32]string{
		1:           "138ac0ca3ab7661fa1288f6733e65aad93153bcfb4365386d494a1f298f13544",
		123:         "1bd3ece7d92d4ce9f70f812560cb83aff49a8045e35779177b9d2ab029ff7aa6",
		-1:          "47c1440bc0ee586e7611f963e0ce5a18b3426c6364627adabbcbad208bb5e528",
		42:          "bd49aa7c4d985c06aea64f37e1bd5820ee15c63823c047319b1613f54c1aa082",
		-2147483648: "dbd6c4dbff276f3c2b335c8873059f3c852bf268ad96d9275f53b4a1dcf5f717",
	} {
		rng := New(seed)
		digest := sha256.New()
		for i := 0; i < 4096; i++ {
			fmt.Fprintln(digest, rng.Raw())
		}
		if got := fmt.Sprintf("%x", digest.Sum(nil)); got != want {
			t.Fatalf("seed %d source hash=%s want %s", seed, got, want)
		}
	}
}

func TestRejectCorruptSerializedIndices(t *testing.T) {
	r := New(1)
	r.First = 1
	if r.Validate() == nil {
		t.Fatal("accepted index/call-count disagreement")
	}
}

func TestRangeOneConsumesDrawAndStateRoundTrips(t *testing.T) {
	r := New(42)
	copy := r
	if r.Next(1) != 0 || r.Calls != 1 {
		t.Fatal("Next(1) must consume a source RNG draw")
	}
	_ = copy.Next(1000000000)
	if !reflect.DeepEqual(r, copy) {
		t.Fatal("bounded draw changes sequence differently from Next() modulo range")
	}
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var restored State
	if err := json.Unmarshal(raw, &restored); err != nil {
		t.Fatal(err)
	}
	if err := restored.Validate(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 200; i++ {
		if r.Next(10000) != restored.Next(10000) {
			t.Fatal("RNG state lost on reload")
		}
	}
}
