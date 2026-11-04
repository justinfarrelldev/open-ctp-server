package engine

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

// Work invariant, not wall-clock threshold: these functions already own their
// Tile values; calling the ID wrapper reintroduces whole-map rescans per step.
func TestRoutePreparationUsesLocatedTilesInsteadOfWholeMapIDRescans(t *testing.T) {
	for _, target := range []struct{ file, entry string }{{"movement_route.go", "nextMovementStep"}, {"movement_route.go", "search"}, {"retained_movement.go", "advanceMovementOrder"}} {
		t.Run(target.entry, func(t *testing.T) {
			file, err := parser.ParseFile(token.NewFileSet(), target.file, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Name.Name != target.entry {
					continue
				}
				found = true
				ast.Inspect(fn.Body, func(node ast.Node) bool {
					call, ok := node.(*ast.CallExpr)
					if !ok {
						return true
					}
					name, ok := call.Fun.(*ast.Ident)
					if ok && name.Name == "terrainCost" {
						t.Error("prepared tile converted back to ID and rescanned whole map")
					}
					return true
				})
			}
			if !found {
				t.Fatal("movement work entry not inspected", target.entry)
			}
		})
	}
}
