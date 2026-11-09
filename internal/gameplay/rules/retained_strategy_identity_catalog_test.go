package rules

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestRetainedStrategyIdentityPreparationSelectedCatalog(t *testing.T) {
	root := os.Getenv("CTP_ORIGINAL_AI_INSTALLATION")
	if root == "" {
		t.Skip("select read-only original AI installation")
	}
	refs, err := LoadOriginalAIReferences(filepath.Join(root, "ctp2_data/default/gamedata"))
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := LoadOriginalAI(filepath.Join(root, "ctp2_data/default/aidata"), refs)
	if err != nil {
		t.Fatal(err)
	}
	p, err := NewOriginalAIProgram(catalog)
	if err != nil {
		t.Fatal(err)
	}
	records := p.Records("Strategy")
	if len(records) == 0 {
		t.Fatal("empty selected strategy coverage")
	}
	for _, r := range records {
		for _, id := range []string{r.Record.ID, strings.ToLower(r.Record.ID)} {
			got, err := p.NewRetainedStrategy(id)
			want, refErr := originalRetainedStrategyIdentityReference(p, id)
			if err != nil || refErr != nil || !reflect.DeepEqual(got, want) {
				t.Fatal("selected source identity differs", id, got, want, err, refErr)
			}
			a, e := EncodeRetainedStrategy(got)
			b, f := EncodeRetainedStrategy(want)
			if e != nil || f != nil || string(a) != string(b) {
				t.Fatal("selected serialized identity differs", id, e, f)
			}
		}
	}
	t.Logf("compared %d actual selected strategies in both cases", len(records))
}

func FuzzRetainedStrategyIdentityPreparation(f *testing.F) {
	input := originalAIInputFixture()
	input.Files["strategies.txt"] = append(input.Files["strategies.txt"], []byte("\nSTRATEGY_CHILD { Inherit STRATEGY_ROOT SciencePercent 20 }\n")...)
	catalog, err := CompileOriginalAI(input)
	if err != nil {
		f.Fatal(err)
	}
	p, err := NewOriginalAIProgram(catalog)
	if err != nil {
		f.Fatal(err)
	}
	for _, id := range []string{"STRATEGY_ROOT", "strategy_child", "StRaTeGy_ChIlD", "", " ", "missing", "STRATEGY_ROOT\x00", "\xff"} {
		f.Add(id)
	}
	f.Fuzz(func(t *testing.T, id string) {
		if len(id) > 4096 {
			return
		}
		got, err := p.NewRetainedStrategy(id)
		want, refErr := originalRetainedStrategyIdentityReference(p, id)
		if !reflect.DeepEqual(got, want) || fmt.Sprint(err) != fmt.Sprint(refErr) {
			t.Fatal("retained identity/state/error differs", id, got, want, err, refErr)
		}
	})
}
