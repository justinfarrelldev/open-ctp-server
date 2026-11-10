package engine

import (
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func validationRNGRuleModel(t testing.TB) (State, *stateValidationRules) {
	t.Helper()
	set, err := rules.ServerOwnedSyntheticRuleset()
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := rules.CompileRuntime(set.CanonicalJSON, set.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	runtime.RandomPolicy = ctp2rng.Version
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	rng := ctp2rng.New(7)
	s := State{Rules: RulesPin{Version: runtime.CompatibilityVersion, Definitions: raw, ContentHash: hash}, RetailRNG: &rng}
	prepared := &stateValidationRules{pin: s.Rules}
	if _, err := validationRuntime(s, prepared, false); err != nil {
		t.Fatal(err)
	}
	return s, prepared
}

func TestValidationRNGUsesOnlySameInvocationAdmittedRulesWithoutFullJSONReparse(t *testing.T) {
	s, p := validationRNGRuleModel(t)
	before := *s.RetailRNG
	allocations := testing.AllocsPerRun(20, func() {
		if err := validateRetailRandomStatePrepared(s, p); err != nil {
			t.Fatal(err)
		}
	})
	if allocations > 1 {
		t.Fatalf("RNG validation reparsed already-admitted full rules: %.0f allocations >1", allocations)
	}
	if !reflect.DeepEqual(before, *s.RetailRNG) {
		t.Fatal("validation drew/mutated shared generator")
	}
	s.RetailRNG = nil
	if err := validateRetailRandomStatePrepared(s, p); err == nil {
		t.Fatal("same prepared rules waived missing selected source RNG")
	}
}

func TestValidationRNGPreparedAndStandaloneKeepExactGeneratorErrors(t *testing.T) {
	s, p := validationRNGRuleModel(t)
	for _, kind := range []string{"valid", "missing", "version", "indices", "buffer", "barbarian-missing"} {
		t.Run(kind, func(t *testing.T) {
			state := s
			copy := *s.RetailRNG
			state.RetailRNG = &copy
			switch kind {
			case "missing":
				state.RetailRNG = nil
			case "version":
				state.RetailRNG.Version = "future"
			case "indices":
				state.RetailRNG.First = 100
			case "buffer":
				state.RetailRNG.Buffer[1] = -1
			case "barbarian-missing":
				state.RetailRNG = nil
				state.Barbarians = &BarbarianState{}
			}
			got := validateRetailRandomStatePrepared(state, p)
			want := validateRetailRandomState(state)
			if !reflect.DeepEqual(got, want) {
				t.Fatal("same-state RNG error changed", got, want)
			}
		})
	}
}
