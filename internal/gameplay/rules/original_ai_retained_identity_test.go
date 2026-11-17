package rules

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Frozen whole-call reference, not a replacement composer. The actual successful
// autonomous building profile attributes136.18s to AdvanceRetainedStrategy,
// including identity checks which clone complete unused Strategy records.
func advanceRetainedWholeRecords(p *OriginalAIProgram, previous OriginalAIRetainedStrategy, overlays []string) (OriginalAIRetainedStrategy, *OriginalAIEffectiveRecord, error) {
	var zero OriginalAIRetainedStrategy
	if p == nil || previous.CatalogHash != p.ContentHash() {
		return zero, nil, fmt.Errorf("foreign retained source strategy catalog")
	}
	if err := validateRetainedStrategy(previous); err != nil {
		return zero, nil, err
	}
	if len(overlays) > MaxRetainedStrategyRecords {
		return zero, nil, fmt.Errorf("retained source overlay batch exceeds bound")
	}
	base, known := p.Record("Strategy", previous.Base)
	if !known || base.Record.ID != previous.Base {
		return zero, nil, fmt.Errorf("noncanonical/unavailable retained source base")
	}
	combined := make([]string, 0, len(previous.Overlays)+len(overlays))
	for _, id := range previous.Overlays {
		record, known := p.Record("Strategy", id)
		if !known || record.Record.ID != id {
			return zero, nil, fmt.Errorf("noncanonical/unavailable retained source overlay")
		}
		combined = append(combined, id)
	}
	for _, id := range overlays {
		record, known := p.Record("Strategy", id)
		if !known {
			return zero, nil, fmt.Errorf("unavailable next source overlay")
		}
		combined = append(combined, record.Record.ID)
	}
	seen := make(map[string]bool, len(combined))
	retained := make([]string, 0, len(combined))
	for i := len(combined) - 1; i >= 0; i-- {
		if !seen[combined[i]] {
			seen[combined[i]] = true
			retained = append(retained, combined[i])
		}
	}
	for i, j := 0, len(retained)-1; i < j; i, j = i+1, j-1 {
		retained[i], retained[j] = retained[j], retained[i]
	}
	next := OriginalAIRetainedStrategy{Version: previous.Version, CatalogHash: previous.CatalogHash, Base: previous.Base, Overlays: retained}
	if _, err := EncodeRetainedStrategy(next); err != nil {
		return zero, nil, err
	}
	result, err := p.Strategy(next.Base, next.Overlays)
	if err != nil {
		return zero, nil, err
	}
	return next, result, nil
}

func TestRetainedStrategyIdentityWholeCallMatchesOriginalOutputsErrorsAndOwnership(t *testing.T) {
	for _, scenario := range []string{"empty", "merge", "lowercase-next", "repeat", "nil-program", "foreign", "invalid-version", "noncanonical-base", "missing-base", "noncanonical-old-overlay", "missing-next", "missing-ordinal"} {
		t.Run(scenario, func(t *testing.T) {
			p := retainedStrategyProgram(t)
			state, err := p.NewRetainedStrategy("BASE")
			if err != nil {
				t.Fatal(err)
			}
			var next []string
			switch scenario {
			case "merge":
				next = []string{"ATTACK", "RECOVER"}
			case "lowercase-next":
				next = []string{"attack", "recover"}
			case "repeat":
				state.Overlays = []string{"ATTACK", "RECOVER"}
				next = []string{"ATTACK", "RECOVER", "ATTACK"}
			case "nil-program":
				p = nil
			case "foreign":
				state.CatalogHash = "foreign"
			case "invalid-version":
				state.Version = "invalid"
			case "noncanonical-base":
				state.Base = "base"
			case "missing-base":
				state.Base = "ABSENT"
			case "noncanonical-old-overlay":
				state.Overlays = []string{"attack"}
			case "missing-next":
				next = []string{"ABSENT"}
			case "missing-ordinal":
				delete(p.ordinals["Strategy"], "base")
			}
			oldState := state
			oldState.Overlays = append([]string{}, state.Overlays...)
			oldNext := append([]string(nil), next...)
			want, effective, wantErr := advanceRetainedWholeRecords(p, state, next)
			got, actual, gotErr := p.AdvanceRetainedStrategy(state, next)
			if fmt.Sprint(gotErr) != fmt.Sprint(wantErr) || !reflect.DeepEqual(got, want) || !reflect.DeepEqual(actual, effective) {
				t.Fatal("whole retained composition changed", got, want, gotErr, wantErr)
			}
			if !reflect.DeepEqual(state, oldState) || !reflect.DeepEqual(next, oldNext) {
				t.Fatal("caller retained/overlay input mutated")
			}
			if gotErr == nil {
				got.Overlays = append(got.Overlays, "DETACHED")
				_, again, err := p.AdvanceRetainedStrategy(state, next)
				if err != nil || !reflect.DeepEqual(again, effective) {
					t.Fatal("result ownership contaminated program", err)
				}
			}
		})
	}
}

func TestRetainedStrategyIdentityWholeSelectedCatalog(t *testing.T) {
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
		t.Fatal("no actual selected strategies")
	}
	for i, record := range records {
		state, err := p.NewRetainedStrategy(record.Record.ID)
		if err != nil {
			t.Fatal(err)
		}
		other := records[(i+1)%len(records)].Record.ID
		for _, incoming := range [][]string{nil, {record.Record.ID}, {other, strings.ToLower(record.Record.ID), other}} {
			want, fields, wantErr := advanceRetainedWholeRecords(p, state, incoming)
			got, actual, gotErr := p.AdvanceRetainedStrategy(state, incoming)
			if fmt.Sprint(gotErr) != fmt.Sprint(wantErr) || !reflect.DeepEqual(got, want) || !reflect.DeepEqual(actual, fields) {
				t.Fatal("actual selected whole strategy composition changed", record.Record.ID, gotErr, wantErr)
			}
		}
	}
	t.Logf("whole retained composition compared for all %d selected strategies with empty/repeated/case-folded overlays", len(records))
}

func TestRetainedStrategyIdentityAvoidsUnusedWholeRecordClones(t *testing.T) {
	p := retainedStrategyProgram(t)
	state, err := p.NewRetainedStrategy("BASE")
	if err != nil {
		t.Fatal(err)
	}
	state.Overlays = []string{"ATTACK", "RECOVER"}
	incoming := []string{"ATTACK"}
	old := testing.AllocsPerRun(32, func() {
		if _, _, err := advanceRetainedWholeRecords(p, state, incoming); err != nil {
			panic(err)
		}
	})
	current := testing.AllocsPerRun(32, func() {
		if _, _, err := p.AdvanceRetainedStrategy(state, incoming); err != nil {
			panic(err)
		}
	})
	t.Logf("whole retained composition allocations reference=%g current=%g", old, current)
	if current >= old {
		t.Fatalf("identity-only validation still clones complete unused Strategy records: old=%g current=%g", old, current)
	}
}
