package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func publicPollutionFixture(t *testing.T, disabled bool, first int64, configure ...func(*rules.RuntimeRules)) (State, *rules.RuntimeRules) {
	return nativeWorldHistoryState(t, func(r *rules.RuntimeRules) {
		r.PollutionDisabled = disabled
		r.PollutionTriggers = []rules.RuntimePollutionTriggerDefinition{{ID: "POLLUTION_TRIGGER_LIST_SMALL_MAP", TriggerLevels: []int64{first, 1000000}, DisasterTypes: []string{"POLLUTION_WARNING_DISASTER", "POLLUTION_WARNING_DISASTER"}}}
		for _, apply := range configure {
			apply(r)
		}
	})
}
func readPublicPollution(t *testing.T, state State) *GlobalPollutionObservation {
	t.Helper()
	inspector, err := NewInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	result, err := inspector.GlobalPollution(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestGlobalPollutionKnownZeroRetainedNonzeroActualCallbacksAndRestart(t *testing.T) {
	s, _ := publicPollutionFixture(t, false, 100000)
	zero := readPublicPollution(t, s)
	if zero.Status != "available" || zero.Level == nil || *zero.Level != 0 || zero.NextTrigger == nil || *zero.NextTrigger != 100000 {
		t.Fatal("fresh source zero became unavailable/fabricated", zero)
	}
	s.Pollution.History[0] = 7
	s.Nations[0].NativeEconomy.Ecology.PollutionHistory[0] = 3
	s.Pollution.LastPollutionLevel = 99999
	before, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	value := readPublicPollution(t, s)
	if value.Level == nil || *value.Level != 10 || value.Revision != s.Revision || value.RulesHash != s.Rules.ContentHash {
		t.Fatal("meter used stale callback/incorrect snapshot instead of source getter", value)
	}
	after, _ := CanonicalStateJSON(s)
	if !bytes.Equal(before, after) {
		t.Fatal("reading public meter mutated state")
	}
	if err := BeginNativeEconomyWorldEcology(context.Background(), &s, s.Players[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := EndNativeEconomyWorldEcology(context.Background(), &s); err != nil {
		t.Fatal(err)
	}
	updated := readPublicPollution(t, s)
	if updated.Level == nil || *updated.Level != 13 {
		t.Fatal("actual world end history not reflected", updated)
	}
	raw, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(updated, readPublicPollution(t, restored)) {
		t.Fatal("JSON/restart changed public pollution")
	}
	*updated.Level = 999
	if *readPublicPollution(t, s).Level != 13 {
		t.Fatal("caller poisoned pollution scalar")
	}
}
func TestGlobalPollutionNextTriggerFollowsActualPhaseNotLastTrigger(t *testing.T) {
	s, _ := publicPollutionFixture(t, false, 1)
	s.Nations[0].NativeEconomy.Ecology.PollutionHistory[0] = 2
	if err := BeginNativeEconomyWorldEcology(context.Background(), &s, s.Players[0].ID); err != nil {
		t.Fatal(err)
	}
	value := readPublicPollution(t, s)
	if s.Pollution.Phase != 1 || value.NextTrigger == nil || *value.NextTrigger != 1000000 || s.Pollution.LastTriggerLevel != 1 {
		t.Fatal("meter repeated last triggered threshold instead of next source phase", value, s.Pollution)
	}
}
func TestGlobalPollutionDisabledUnknownAndHiddenTerrainNoninterference(t *testing.T) {
	disabled, _ := publicPollutionFixture(t, true, 100000)
	value := readPublicPollution(t, disabled)
	if value.Status != "disabled" || value.Level != nil || value.NextTrigger != nil {
		t.Fatal("disabled meter fabricated numbers", value)
	}
	s, _ := publicPollutionFixture(t, false, 100000)
	baseline := readPublicPollution(t, s)
	for n := range s.Tiles {
		s.Tiles[n].Pollution = 99999
	}
	if !reflect.DeepEqual(baseline, readPublicPollution(t, s)) {
		t.Fatal("hidden terrain aggregate entered public meter")
	}
	s.Nations[0].NativeEconomy.Ecology = nil
	value = readPublicPollution(t, s)
	if value.Status != "unavailable" || value.Level != nil || value.NextTrigger != nil {
		t.Fatal("missing player history became zero", value)
	}
	legacy := task10State()
	legacy.Pollution = &PollutionState{LastPollutionLevel: 123, History: []int64{456}}
	value = readPublicPollution(t, legacy)
	if value.Status != "unavailable" || value.Level != nil {
		t.Fatal("legacy hidden-tile climate proxy relabeled as original global pollution", value)
	}
}
func TestGlobalPollutionSignedLevelRetainsActiveSourceReduction(t *testing.T) {
	s, _ := publicPollutionFixture(t, false, 100000, func(r *rules.RuntimeRules) {
		r.Production = append(r.Production, rules.RuntimeProduction{ID: "R_GLOBAL", Kind: ProductionWonder, Cost: 1})
		r.NativeEconomy.Wonders = append(r.NativeEconomy.Wonders, rules.NativeEconomyAsset{ID: "R_GLOBAL", Cost: 1, ObsoleteBy: []string{}, RawFields: []byte(`[{"key":"ReduceWorldPollution","values":["10"]}]`)})
	})
	s.Wonders = []Wonder{{ID: "R_GLOBAL", OwnerID: s.Cities[0].OwnerID, CityID: s.Cities[0].ID}}
	if _, err := CanonicalStateJSON(s); err != nil {
		t.Fatal("invalid fixture world with active reduction", err)
	}
	observation := readPublicPollution(t, s)
	if observation.Status != "available" || observation.Level == nil || *observation.Level != -10 {
		t.Fatal("source signed reduction was clamped", observation)
	}
}

func TestGlobalPollutionCancellationAndSignedOverflowCannotAcknowledgeNumbers(t *testing.T) {
	s, _ := publicPollutionFixture(t, false, 100000)
	inspector, err := NewInspector(s)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if result, err := inspector.GlobalPollution(ctx); err == nil || result != nil {
		t.Fatal("cancelled observation published")
	}
	s.Pollution.History[0] = math.MaxInt32
	s.Nations[0].NativeEconomy.Ecology.PollutionHistory[0] = 1
	if value := readPublicPollution(t, s); value.Status != "unavailable" || value.Level != nil {
		raw, _ := json.Marshal(value)
		t.Fatal("source signed overflow exposed", string(raw))
	}
}
