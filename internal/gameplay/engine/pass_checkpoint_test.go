package engine

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

func BenchmarkEstablishedPassWholeCopy(b *testing.B) {
	s := capturedBatchState(b)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if _, err := copyOwnedStateFields(s); err != nil {
			b.Fatal(err)
		}
	}
}
func TestPassCheckpointWireAndOwnership(t *testing.T) {
	for _, src := range [][]byte{nil, {}, {0, 255, 128, '<', '&'}} {
		p := freezePassCheckpoint(src)
		want, _ := json.Marshal(src)
		raw, err := json.Marshal(p)
		if err != nil || !bytes.Equal(raw, want) {
			t.Fatal(string(raw), string(want), err)
		}
		var got passCheckpoint
		if err = json.Unmarshal(raw, &got); err != nil || got != p {
			t.Fatal(got, err)
		}
		if len(src) > 0 {
			src[0]++
			out := p.bytes()
			out[0]++
			if p.bytes()[0] != 0 {
				t.Fatal("mutable alias")
			}
		}
	}
}

func setPassByte(p *passCheckpoint, i int, value byte) {
	b := p.bytes()
	b[i] = value
	*p = freezePassCheckpoint(b)
}
func flipPassByte(p *passCheckpoint, i int) func() {
	original := *p
	setPassByte(p, i, p.raw[i]^1)
	return func() { *p = original }
}

func TestPassCheckpointDecodeMatchesByteField(t *testing.T) {
	for _, in := range []string{`"/+4="`, `"\u002f+4="`, `""`, `null`, `[255,0]`, `[256]`, `false`, `{}`, `"!"`, `"/\n+4="`, "\"\xff\""} {
		var want []byte
		var got passCheckpoint
		a := json.Unmarshal([]byte(in), &want)
		b := json.Unmarshal([]byte(in), &got)
		if (a != nil) != (b != nil) || a != nil && a.Error() != b.Error() || a == nil && (!bytes.Equal(want, got.bytes()) || (want == nil) != (!got.present)) {
			t.Errorf("%q: got %#v, %v; want %v, %v", in, got, b, want, a)
		}
	}
}

func TestArchivedPassMutationRestoreWireOracle(t *testing.T) {
	s := nativeSourceCallbackCopyFixture()
	s.NativeSourceTurn.Version = "fidelity"
	w := s.NativeSourceTurn.Scheduler.Slots[0].Work
	blob := freezePassCheckpoint([]byte{255, 0, 1})
	w.MatchingHistory = fixtureMatchingHistory(&NativeSourceMatchingPass{Checkpoint: blob, Move: &NativeSourceMatchedMove{BeforeCheckpoint: blob, Steps: []NativeSourceCallbackReference{}}})
	w.HumanSortHistory = []*ArchivedHumanSort{mustArchiveSort(t, &NativeSourceHumanSort{Checkpoint: blob})}
	g, err := captureGuardedWorld(s, nil)
	if err != nil {
		t.Fatal(err)
	}
	wire := func(s State) []byte {
		b, e := nativeWorldRuntimeSnapshot(s, nil)
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	before := wire(s)
	clone, err := copyOwnedStateFields(s)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, wire(clone)) {
		t.Fatal("copy changed canonical bytes")
	}
	cw := clone.NativeSourceTurn.Scheduler.Slots[0].Work
	original := cw.MatchingHistory[0]
	read, err := original.Read()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []*passCheckpoint{&read.Checkpoint, &read.Move.BeforeCheckpoint} {
		restore := flipPassByte(p, 0)
		cw.MatchingHistory[0] = archiveMatchingWriter(read)
		for _, edited := range []bool{true, false} {
			if !edited {
				restore()
				cw.MatchingHistory[0] = original
			}
			equal := bytes.Equal(before, wire(clone))
			matches, err := g.matches(clone, nil)
			if err != nil || matches != equal || equal == edited || !bytes.Equal(before, wire(s)) {
				t.Fatalf("edited=%v wire=%v guard=%v err=%v", edited, equal, matches, err)
			}
		}
	}
}

// The rev97 observation, not an assumption used by copying or validation.
func TestEstablishedPassCheckpointSharing(t *testing.T) {
	path := os.Getenv("CTP_ESTABLISHED_MOVE_CAPTURE")
	if path == "" {
		t.Skip("set CTP_ESTABLISHED_MOVE_CAPTURE to state97.json")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var s State
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	cloned, err := copyOwnedStateFields(s)
	if err != nil {
		t.Fatal(err)
	}
	var passes, sorts, moves, size int
	share := func(a, b passCheckpoint) {
		t.Helper()
		if !a.present || a != b || reflect.ValueOf(a.raw).Pointer() != reflect.ValueOf(b.raw).Pointer() {
			t.Fatal("copied archive payload")
		}
		size += len(a.raw)
	}
	for i, slot := range s.NativeSourceTurn.Scheduler.Slots {
		w := slot.Work
		if w == nil {
			continue
		}
		cw := cloned.NativeSourceTurn.Scheduler.Slots[i].Work
		for j, p := range w.MatchingHistory.rows() {
			passes++
			q := cw.MatchingHistory[j].borrow()
			if w.MatchingHistory[j] == cw.MatchingHistory[j] {
				t.Fatal("shared replaceable handle")
			}
			share(p.Checkpoint, q.Checkpoint)
			if p.Move != nil {
				moves++
				share(p.Move.BeforeCheckpoint, q.Move.BeforeCheckpoint)
			}
		}
		for j, p := range w.HumanSortHistory {
			sorts++
			if p == cw.HumanSortHistory[j] || p.wire != cw.HumanSortHistory[j].wire {
				t.Fatal("archive not transferred")
			}
			h, err := p.Read()
			if err != nil {
				t.Fatal(err)
			}
			size += len(h.Checkpoint.raw)
		}
	}
	if passes != 49 || sorts != 1 || moves != 6 || size != 3041059 {
		t.Fatalf("matching=%d sort=%d move=%d bytes=%d", passes, sorts, moves, size)
	}
}

func TestPassCheckpointDecoderErrorPrecedence(t *testing.T) {
	// encoding/json saves a bad scalar field but returns a later nested decoder
	// error immediately. Keep both the first error and its outer field context.
	type plain struct {
		Callback   NativeSourceCallbackReference `json:"callback"`
		Checkpoint []byte                        `json:"checkpoint"`
		Digest     string                        `json:"digest"`
	}
	cb, _ := json.Marshal(NativeSourceCallbackReference{})
	for _, input := range []string{`{"digest":1,"checkpoint":false,"callback":` + string(cb) + `}`, `{"checkpoint":[256],"digest":"d","callback":{}}`, `{"checkpoint":false,"digest":"d","callback":` + string(cb) + `}`} {
		var old plain
		var next NativeSourceMatchingPass
		want := decodeNativeGenesisObject([]byte(input), &old)
		got := json.Unmarshal([]byte(input), &next)
		if got == nil || want == nil || got.Error() != want.Error() {
			t.Errorf("got %v; want %v", got, want)
		}
	}
}

func TestArchivedPassCheckpointAtWorkLimit(t *testing.T) {
	w := newNativeSourceSchedulerWork()
	p := &NativeSourceMatchingPass{Checkpoint: freezePassCheckpoint([]byte{})}
	w.MatchingHistory = fixtureMatchingHistory(p)
	blank, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	spare := maxNativeSchedulerWorkBytes - len(blank)
	p.Checkpoint = freezePassCheckpoint(bytes.Repeat([]byte{255}, 3*(spare/4)))
	p.Digest = strings.Repeat("d", spare%4)
	turn := nativeSourceCallbackCopyFixture().NativeSourceTurn
	turn.Scheduler.Slots[0].Work = w
	for excess := 0; excess <= 1; excess++ {
		over := excess > 0
		if over {
			p.Digest += "d"
		}
		w.MatchingHistory[0] = archiveMatchingWriter(p)
		wire, err := json.Marshal(w)
		if err != nil {
			t.Fatal(err)
		}
		if len(wire) != maxNativeSchedulerWorkBytes+excess {
			t.Fatalf("unexpected work size: %d", len(wire))
		}
		var oracle NativeSourceSchedulerWork
		want := json.Unmarshal(wire, &oracle)
		_, err = copyJSONValue(reflect.ValueOf(turn))
		if (want != nil) != over || (err != nil) != over || over && err.Error() != want.Error() {
			t.Fatalf("over=%v: got %v, codec %v", over, err, want)
		}
	}
}
