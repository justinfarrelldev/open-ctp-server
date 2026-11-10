package ai

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

// Event carries unrelated payload/receipt/observation headers. The fixture must
// still scan its COMPLETE retained journal, but need not copy every Event on
// every scan merely to check its sequence. This guard is about harness work,
// not about ordinary server admission or permission to truncate the history.
func TestPersistentHistoryFixtureReadsCompleteJournalWithoutWholeEventCopies(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "diplomatic_runtime_v2_command_test.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "DiplomaticObservationHistoryV2" || fn.Recv == nil {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			loop, ok := n.(*ast.RangeStmt)
			if !ok {
				return true
			}
			field, ok := loop.X.(*ast.SelectorExpr)
			if !ok || field.Sel.Name != "events" {
				return true
			}
			found = true
			if loop.Value != nil {
				t.Error("complete journal scan copies the entire Event per row")
			}
			return true
		})
	}
	if !found {
		t.Fatal("complete retained-journal scan disappeared")
	}
}
