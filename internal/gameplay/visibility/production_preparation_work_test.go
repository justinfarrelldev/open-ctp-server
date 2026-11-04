package visibility

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

func TestLegalActionsReuseExistingProductionInspector(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "visibility.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "legalActions" {
			continue
		}
		found = true
		ast.Inspect(fn.Body, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			if id, ok := call.Fun.(*ast.Ident); ok && id.Name == "productionActions" {
				t.Error("full legal action pass rebuilds Inspector instead of using preparedProductionActions")
			}
			return true
		})
	}
	if !found {
		t.Fatal("legalActions entry not inspected")
	}
}
