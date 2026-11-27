package engine

import (
	"bytes"
	"reflect"
	"testing"
)

func TestOwnedNoActionTailUsesDecoderStorage(t *testing.T) {
	for _, n := range []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 13, 128, 8192} {
		a := bytes.Repeat([]byte{0xff}, n+5)
		b := bytes.Repeat([]byte{0xdb}, n+6)
		p := &NativeSourceMatchingNoActionTail{BeforeCheckpoint: a[:n], PhysicalCheckpoint: b[:n+1], BeforeDigest: "<x>\xff\xff", TaskIDs: []string{"a", "\xff"}}
		v := reflect.ValueOf(p)
		want, e := jsonCodecCopy(v)
		if e != nil {
			t.Fatal(e)
		}
		got, used, e := copyOwnedWorkValue(v)
		if !used || e != nil || !sameActorStorage(want, got) {
			t.Fatalf("len %d: used=%t err=%v", n, used, e)
		}
		q := got.Interface().(*NativeSourceMatchingNoActionTail)
		q.PhysicalCheckpoint[0] = 0
		q.TaskIDs[0] = "new"
		if b[0] != 0xdb || p.TaskIDs[0] != "a" {
			t.Fatal("copy lent receipt storage")
		}
	}
	for _, p := range []*NativeSourceMatchingNoActionTail{{PhysicalCheckpoint: []byte{}, TaskIDs: []string{}}, {BeforeCheckpoint: []byte{}, TaskIDs: []string{}}, {BeforeCheckpoint: []byte{}, PhysicalCheckpoint: []byte{}}} {
		v := reflect.ValueOf(p)
		_, err := jsonCodecCopy(v)
		if err == nil {
			t.Fatal("expected native decoder refusal")
		}
		_, err2 := ownedMatchingRowCopier.CopyReflect(v)
		if err2 == nil || err2.Error() != err.Error() || reflect.TypeOf(err) != reflect.TypeOf(err2) {
			t.Fatalf("error changed: %v vs %v", err, err2)
		}
	}
}

func BenchmarkOwnedNoActionTail(b *testing.B) {
	p := reflect.ValueOf(&NativeSourceMatchingNoActionTail{BeforeCheckpoint: make([]byte, 1<<17), PhysicalCheckpoint: make([]byte, 1<<16), TaskIDs: []string{"native-goal"}})
	for _, mode := range []string{"codec", "work"} {
		b.Run(mode, func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				var err error
				if mode == "codec" {
					_, err = jsonCodecCopy(p)
				} else {
					_, err = ownedMatchingRowCopier.CopyReflect(p)
				}
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
