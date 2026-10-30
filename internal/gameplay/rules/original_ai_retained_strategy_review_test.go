package rules

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
)

func TestRetainedStrategyCompactionEqualsUncompactedGeneratedWritesIncludingInheritedMasksArraysAndGovernmentTails(t *testing.T) {
	p := originalAIProgramFixture(t)
	alphabet := []string{"STRATEGY_CHILD", "STRATEGY_OVERLAY", "STRATEGY_GOVERNMENTS"}
	var walk func([]string, int)
	walk = func(history []string, depth int) {
		compact, err := p.NewRetainedStrategy("STRATEGY_ROOT")
		if err != nil {
			t.Fatal(err)
		}
		compact, effective, err := p.AdvanceRetainedStrategy(compact, history)
		if err != nil {
			t.Fatal(err)
		}
		direct, err := p.Strategy("STRATEGY_ROOT", history)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(effective.values, direct.values) || !reflect.DeepEqual(effective.present, direct.present) {
			t.Fatal("last-occurrence compaction changed generated overwrite/prefix/keyed/base-mask semantics", history, compact.Overlays)
		}
		if depth == 0 {
			return
		}
		for _, id := range alphabet {
			walk(append(append([]string(nil), history...), id), depth-1)
		}
	}
	walk(nil, 6)
}
func TestRetainedStrategyClosedCanonicalCodecPinOwnershipAndNoInputMutation(t *testing.T) {
	p := retainedStrategyProgram(t)
	state, err := p.NewRetainedStrategy("base")
	if err != nil {
		t.Fatal(err)
	}
	state, _, err = p.AdvanceRetainedStrategy(state, []string{"attack"})
	if err != nil {
		t.Fatal(err)
	}
	before, _ := EncodeRetainedStrategy(state)
	next, _, err := p.AdvanceRetainedStrategy(state, []string{"recover", "attack"})
	if err != nil {
		t.Fatal(err)
	}
	next.Overlays[0] = "mutated"
	after, _ := EncodeRetainedStrategy(state)
	if !bytes.Equal(before, after) {
		t.Fatal("new retained composition aliases previous input")
	}
	for _, kind := range []string{"version", "catalog", "base", "overlay", "duplicate", "null", "unknown-field", "duplicate-field", "space"} {
		t.Run(kind, func(t *testing.T) {
			raw := append([]byte(nil), before...)
			var changed OriginalAIRetainedStrategy
			if err := json.Unmarshal(raw, &changed); err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "version":
				changed.Version = "future"
			case "catalog":
				changed.CatalogHash = "foreign"
			case "base":
				changed.Base = "missing"
			case "overlay":
				changed.Overlays = []string{"missing"}
			case "duplicate":
				changed.Overlays = []string{"ATTACK", "attack"}
			case "null":
				changed.Overlays = nil
			case "unknown-field":
				raw = append(raw[:len(raw)-1], []byte(`,"future":0}`)...)
			case "duplicate-field":
				raw = append(raw[:len(raw)-1], []byte(`,"base":"BASE"}`)...)
			case "space":
				raw = append([]byte(" "), raw...)
			}
			if kind == "base" || kind == "overlay" {
				if _, _, err := p.AdvanceRetainedStrategy(changed, nil); err == nil {
					t.Fatal("retained named record not rebound to pinned catalog")
				}
				return
			}
			if kind != "unknown-field" && kind != "duplicate-field" && kind != "space" {
				raw, _ = json.Marshal(changed)
			}
			if _, err := DecodeRetainedStrategy(raw); err == nil {
				t.Fatal("malformed/foreign/noncanonical retained state admitted", kind)
			}
		})
	}
}
