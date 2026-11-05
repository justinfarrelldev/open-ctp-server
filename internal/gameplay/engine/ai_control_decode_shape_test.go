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

func TestAIControlSinglePassOriginalGuardTailRequiresReview(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "ai_work.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "UnmarshalJSON" {
			continue
		}
		first, ok := fn.Body.List[0].(*ast.IfStmt)
		if !ok {
			t.Fatal("missing bounded fast decoder")
		}
		init, ok := first.Init.(*ast.AssignStmt)
		if !ok || len(init.Rhs) != 1 {
			t.Fatal("unknown fast decoder prefix")
		}
		call, ok := init.Rhs[0].(*ast.CallExpr)
		if !ok {
			t.Fatal("unknown prefix call")
		}
		name, ok := call.Fun.(*ast.Ident)
		if !ok || name.Name != "decodeAIControlFields" {
			t.Fatal("unknown prefix callee")
		}
		var b bytes.Buffer
		if err := printer.Fprint(&b, token.NewFileSet(), &ast.BlockStmt{List: fn.Body.List[1:]}); err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprintf("%x", sha256.Sum256(b.Bytes())); got != "1edf9ae8830d2301a11f85c95b06a8c970a1a3ee3c5736c9d1f33918b18b13fd" {
			t.Fatal("original decoder changed: review fast-path semantics and first-error oracle", got)
		}
		return
	}
	t.Fatal("controller decoder not found")
}

type unknownControlCodec int

func (*unknownControlCodec) UnmarshalJSON([]byte) error {
	panic("must not call unknown codec in speculative fast path")
}
func TestAIControlSinglePassFieldPlansRejectUnknownShapes(t *testing.T) {
	for _, typ := range []reflect.Type{nil, reflect.TypeOf(1), reflect.TypeOf([]string{})} {
		if prepareAIControlFields(typ) != nil {
			t.Fatal("nonstruct plan admitted")
		}
	}
	for _, value := range []any{struct {
		Value unknownControlCodec `json:"value"`
	}{}, struct {
		Value map[string]string `json:"value"`
	}{}, struct {
		Value any `json:"value"`
	}{}, struct {
		Value string `json:"value,string"`
	}{}, struct {
		Value string `json:"-"`
	}{}, struct {
		A string `json:"same"`
		B string `json:"SAME"`
	}{}, struct {
		Value string `json:"invalid\\name"`
	}{}} {
		if plan := prepareAIControlFields(reflect.TypeOf(value)); plan != nil {
			t.Fatal("uncertain decoder field shape admitted", reflect.TypeOf(value))
		}
	}
	if len(aiControlFields) != reflect.TypeOf(AIControlState{}).NumField() {
		t.Fatal("current plain fields unexpectedly unprepared")
	}
	for _, f := range aiControlFields {
		if f.name == "" || f.index < 0 || f.index >= len(aiControlFields) {
			t.Fatal("invalid field-only metadata")
		}
	}
}
