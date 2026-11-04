package engine

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strconv"
	"strings"
	"testing"
)

func TestEveryEngineCommandHasAuditedInfluenceWorkClass(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), entry.Name(), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			group, ok := decl.(*ast.GenDecl)
			if !ok || group.Tok != token.CONST {
				continue
			}
			for _, spec := range group.Specs {
				value := spec.(*ast.ValueSpec)
				for i, name := range value.Names {
					if !strings.HasPrefix(name.Name, "Command") || i >= len(value.Values) {
						continue
					}
					literal, ok := value.Values[i].(*ast.BasicLit)
					if !ok || literal.Kind != token.STRING {
						continue
					}
					kind, err := strconv.Unquote(literal.Value)
					if err != nil {
						t.Fatal(err)
					}
					if _, known := CommandCityInfluenceWork(kind); !known {
						t.Errorf("engine command %s (%s) lacks audited influence dependencies", name.Name, kind)
					}
					count++
				}
			}
		}
	}
	if count < 80 {
		t.Fatal("engine inventory did not enumerate the full command family", count)
	}
	if work, known := CommandCityInfluenceWork("unknown-future-command"); known || work != CityInfluenceConservativeWorld {
		t.Fatal("unknown command skipped conservative work", work, known)
	}
}
