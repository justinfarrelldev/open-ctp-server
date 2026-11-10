package engine

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"reflect"
	"testing"
)

func TestResearchOfferCopyFixedModelAndGuardPurityRemainReviewed(t *testing.T) {
	if !ownedResearchOfferCopyModelSupported || !researchOfferCopyModelSupported(reflect.TypeOf(NativeResearchOfferCache{})) {
		t.Fatal("fixed model shortcut disabled; renew review")
	}
	for _, typ := range []reflect.Type{reflect.TypeOf(struct{ Version string }{}), reflect.TypeOf((*NativeResearchOfferCache)(nil)), reflect.TypeOf([]NativeResearchOfferCache{}), reflect.TypeOf(map[string]any{}), reflect.TypeOf("")} {
		if researchOfferCopyModelSupported(typ) {
			t.Fatal("future/unknown type shape accepted", typ)
		}
	}
	// Full guard-only decoder and direct owned clone: no callbacks, source/world
	// mutation, authority, dynamic field codecs, or hidden transforms. A future
	// body/method/schema change must renew this proof rather than silently bypass
	// its new JSON behavior. Runtime metadata independently rejects new codecs.
	expected := map[string]string{"UnmarshalJSON": "ad03bbb6d6e86f100b5dbda806973e193240f2cbe065b51d5257fddbb08e6c52", "cloneNativeResearchOffers": "75eed22776716b199ac1640bd0bd293cd443cfc2aca8ba3cad9f5d332f3b7e5a"}
	fs := token.NewFileSet()
	file, err := parser.ParseFile(fs, "research_offers.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		if fn.Recv != nil {
			var receiver bytes.Buffer
			if err := printer.Fprint(&receiver, fs, fn.Recv.List[0].Type); err != nil {
				t.Fatal(err)
			}
			if receiver.String() != "*NativeResearchOfferCache" {
				continue
			}
			if fn.Name.Name != "UnmarshalJSON" {
				t.Fatal("new model method requires review", fn.Name.Name)
			}
		} else if fn.Name.Name != "cloneNativeResearchOffers" {
			continue
		}
		var body bytes.Buffer
		if err := printer.Fprint(&body, fs, fn.Body); err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprintf("%x", sha256.Sum256(body.Bytes())); got != expected[fn.Name.Name] {
			t.Fatal("guard/clone changed; renew typed-copy proof", fn.Name.Name, got)
		}
		found[fn.Name.Name] = true
	}
	if len(found) != len(expected) {
		t.Fatal("guard/clone missing")
	}
}
