package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func TestRepeatedScriptExclusionUsesExactClosure(t *testing.T) {
	p, err := rules.CompileCombatModifierAbsence("script.slc", func(string) ([]byte, error) {
		return []byte("// HandleEvent(Missing)\nHandleEvent(Present) pre {}\nMessage();"), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	r := &rules.RuntimeRules{CombatModifierAbsence: p}
	check := func() {
		if !nativeSourcePlayerScriptsExclude(r, "missing") || nativeSourcePlayerScriptsExclude(r, "message") || !nativeSourceScriptsExcludeEvent(r, "Message") || nativeSourceScriptsExcludeEvent(r, "present") {
			t.Fatal("changed script exclusion semantics")
		}
	}
	check()
	if n := testing.AllocsPerRun(20, check); n > 1 {
		t.Fatalf("unchanged script queries allocated %.0f times", n)
	}
	p.Files[0].Source = "HandleEvent(Missing) post {}"
	if nativeSourcePlayerScriptsExclude(r, "missing") || nativeSourceScriptsExcludeEvent(r, "Message") {
		t.Fatal("changed file reused verified closure")
	}
}
