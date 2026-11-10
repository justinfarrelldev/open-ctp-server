package engine

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
)

// Frozen standalone behavior: prepared rules are a representation reuse, not a
// new RNG validator or a reason to change original errors on legacy inputs.
func validationRNGOriginal(state State) error {
	var pin struct {
		RandomPolicy string `json:"random_policy"`
	}
	if len(state.Rules.Definitions) > 0 {
		if err := json.Unmarshal(state.Rules.Definitions, &pin); err != nil {
			return err
		}
	}
	if state.RetailRNG == nil {
		if pin.RandomPolicy == ctp2rng.Version || state.Barbarians != nil {
			return errors.New("original shared RNG state is missing")
		}
		return nil
	}
	return state.RetailRNG.Validate()
}

func TestValidationRNGStaleUnloadedOrFailedPreparationUsesOriginalDecoder(t *testing.T) {
	s, p := validationRNGRuleModel(t)
	s.RetailRNG = nil
	for _, kind := range []string{"nil", "unloaded", "failed", "version", "hash", "bytes", "compiled-hash"} {
		t.Run(kind, func(t *testing.T) {
			copy := *p
			copy.runtime.RandomPolicy = ""
			candidate := &copy
			switch kind {
			case "nil":
				candidate = nil
			case "unloaded":
				copy.loaded = false
			case "failed":
				copy.err = errors.New("earlier compilation failed")
			case "version":
				copy.pin.Version = "different"
			case "hash":
				copy.pin.ContentHash = "different"
			case "bytes":
				copy.pin.Definitions = []byte(`{"random_policy":"different"}`)
			case "compiled-hash":
				copy.runtime.ContentHash = "different"
			}
			got := validateRetailRandomStatePrepared(s, candidate)
			want := validationRNGOriginal(s)
			if want == nil || !reflect.DeepEqual(got, want) {
				t.Fatal("stale preparation waived original decoder/generator check", got, want)
			}
		})
	}
}

func TestValidationRNGUnselectedStandaloneJSONCasesMatchOriginal(t *testing.T) {
	for _, raw := range []string{"", `null`, `{}`, `{"random_policy":null}`, `{"random_policy":"ctp2-subtractive-v1"}`, `{"Random_Policy":"ctp2-subtractive-v1"}`, `{"random_policy":7}`, `{"random_policy":"other"}`, `{"random_policy":"other","random_policy":"ctp2-subtractive-v1"}`, `{"random_policy":"ctp2-subtractive-v1","random_policy":"other"}`, `[]`, `{broken`} {
		for _, barbarian := range []bool{false, true} {
			s := State{Rules: RulesPin{Definitions: []byte(raw)}}
			if barbarian {
				s.Barbarians = &BarbarianState{}
			}
			got := validateRetailRandomStatePrepared(s, &stateValidationRules{pin: s.Rules})
			want := validationRNGOriginal(s)
			if !reflect.DeepEqual(got, want) {
				t.Fatal("standalone codec/error changed", raw, barbarian, got, want)
			}
		}
	}
}

var validationRNGError error

func BenchmarkValidationRNGSameInvocation(b *testing.B) {
	state, rules := validationRNGRuleModel(b)
	for _, prepared := range []bool{false, true} {
		name := "original-full-json"
		if prepared {
			name = "same-invocation-rules"
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if prepared {
					validationRNGError = validateRetailRandomStatePrepared(state, rules)
				} else {
					validationRNGError = validationRNGOriginal(state)
				}
				if validationRNGError != nil {
					b.Fatal(validationRNGError)
				}
			}
		})
	}
}
