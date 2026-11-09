package ai

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

// This pin requires renewed purity/ownership review when the one admitted
// non-stdlib custom codec changes. No callback/domain validation is memoized.
func TestDiplomaticDecodedEvidenceCodecAssumptionsRemainReviewed(t *testing.T) {
	typ := reflect.TypeOf(engine.DiplomaticEventEvidence{})
	for _, codec := range []reflect.Type{diplomaticCodecTypes[0], diplomaticCodecTypes[2], diplomaticCodecTypes[3]} {
		if typ.Implements(codec) || reflect.PointerTo(typ).Implements(codec) {
			t.Fatal("new evidence encoder/text codec requires renewed memo review")
		}
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filepath.Join("..", "engine", "diplomatic_history_v2.go"), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	// Renewed review: eight exact canonical boolean encodings assign ONLY the
	// three fields; no callbacks/global state. The strict fallback body retains
	// its ORIGINAL pin, and is now independently guarded against later edits.
	reviewed := map[string]string{"UnmarshalJSON": "c6243a26f48be211021ef3f44e6e0273db101b81414ced5e3a3a32a64433a97d", "decodeStrictDiplomaticEventEvidence": "147078289129d2c999d0fb8b21196a78ca1b6869d14b3bccd388a15fd576a96c"}
	found := map[string]bool{}
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		if fn.Recv != nil {
			var receiver bytes.Buffer
			if err := printer.Fprint(&receiver, fset, fn.Recv.List[0].Type); err != nil {
				t.Fatal(err)
			}
			if receiver.String() != "*DiplomaticEventEvidence" {
				continue
			}
			if fn.Name.Name != "UnmarshalJSON" {
				t.Fatal("new evidence method requires review", fn.Name.Name)
			}
		} else if fn.Name.Name != "decodeStrictDiplomaticEventEvidence" {
			continue
		}
		var body bytes.Buffer
		if err := printer.Fprint(&body, fset, fn.Body); err != nil {
			t.Fatal(err)
		}
		if fmt.Sprintf("%x", sha256.Sum256(body.Bytes())) != reviewed[fn.Name.Name] {
			t.Fatal("evidence raw codec changed; renew pure-decode proof", fn.Name.Name)
		}
		found[fn.Name.Name] = true
	}
	if len(found) != len(reviewed) {
		t.Fatal("reviewed evidence decoder/fallback missing")
	}
	for _, typ := range []reflect.Type{reflect.TypeOf(map[string]int{}), reflect.TypeOf((*any)(nil)).Elem(), reflect.TypeOf(make(chan int)), reflect.TypeOf(func() {})} {
		if diplomaticWeightPlan(typ).allowed {
			t.Fatal("unsupported future shape retained", typ)
		}
	}
	// Complete canonical records carrying actual nonnil pair evidence must still
	// copy the real closed codec, not erase nullable knownness on cache hits.
	for bits := 0; bits < 8; bits++ {
		record := diplomaticDecodeFixture()
		record.State.Peers[0].LastNegotiations[0].Response.Evidence = &engine.DiplomaticEventEvidence{War: bits&4 != 0, Peace: bits&2 != 0, Trade: bits&1 != 0}
		raw := diplomaticDecodeEnvelope(t, record)
		memo := newDiplomaticDecodedMemo(4, diplomaticDecodedLimit)
		want, err := originalDiplomaticRecordDecode(context.Background(), raw, maxPersistentDiplomaticCheckpointBytes)
		if err != nil {
			t.Fatal(err)
		}
		for n := 0; n < 3; n++ {
			got, err := memo.decode(context.Background(), raw, maxPersistentDiplomaticCheckpointBytes)
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatal("pair evidence decode/copy changed", bits, err)
			}
			got.State.Peers[0].LastNegotiations[0].Response.Evidence.War = !got.State.Peers[0].LastNegotiations[0].Response.Evidence.War
		}
		if len(memo.entries) != 1 {
			t.Fatal("reviewed evidence fixture not eligible for pure parse memo")
		}
	}
}

type diplomaticFinalCancelContext struct {
	context.Context
	calls int
}

func (c *diplomaticFinalCancelContext) Err() error {
	c.calls++
	if c.calls > 1 {
		return context.Canceled
	}
	return nil
}
func TestDiplomaticDecodedMemoRetainsFinalCancellationAndNoColdErrorEntry(t *testing.T) {
	raw := diplomaticDecodeEnvelope(t, diplomaticDecodeFixture())
	memo := newDiplomaticDecodedMemo(4, diplomaticDecodedLimit)
	for _, warm := range []bool{false, true} {
		if warm {
			if _, err := memo.decode(context.Background(), raw, maxPersistentDiplomaticCheckpointBytes); err != nil {
				t.Fatal(err)
			}
		}
		ctx := &diplomaticFinalCancelContext{Context: context.Background()}
		_, err := memo.decode(ctx, raw, maxPersistentDiplomaticCheckpointBytes)
		if err != context.Canceled || ctx.calls != 2 {
			t.Fatal("final cancellation moved or disappeared", err, ctx.calls)
		}
		if !warm && len(memo.entries) != 0 {
			t.Fatal("late-canceled cold parse retained")
		}
	}
}
