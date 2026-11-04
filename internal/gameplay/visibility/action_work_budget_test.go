package visibility

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

func TestAdjacentActionFamiliesDoNotEnumerateWholeProjectionPerEntity(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "visibility.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	expected := map[string]bool{"moveActions": false, "disembarkActions": false, "terrainActions": false, "createParkActions": false, "publicWorksTerrainActions": false}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		if _, wanted := expected[fn.Name.Name]; !wanted {
			continue
		}
		expected[fn.Name.Name] = true
		ast.Inspect(fn.Body, func(node ast.Node) bool {
			loop, ok := node.(*ast.RangeStmt)
			if !ok {
				return true
			}
			field, ok := loop.X.(*ast.SelectorExpr)
			if !ok || field.Sel.Name != "Tiles" {
				return true
			}
			object, ok := field.X.(*ast.Ident)
			if ok && object.Name == "projection" {
				t.Error(fn.Name.Name, "still enumerates every tile before adjacency")
			}
			return true
		})
	}
	for name, found := range expected {
		if !found {
			t.Fatal("uninspected adjacent action family", name)
		}
	}
}
