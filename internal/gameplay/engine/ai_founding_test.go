package engine

import (
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestFoundingEvidenceIsActualPostBodyCommandAndConsumedUnit(t *testing.T) {
	state := aiCityObservationFixture()
	runtime := rules.RuntimeRules{CompatibilityVersion: rules.CTP2CompatibilityVersion, Starter: rules.RuntimeStarter{Domain: DomainLand, Movement: 1, Health: 10}, Units: []rules.RuntimeUnitDefinition{{ID: "settler", Domain: DomainLand, Movement: 1, Health: 10}}, Production: []rules.RuntimeProduction{{ID: "settler", Kind: ProductionUnit, Cost: 1}}}
	state.Units[0].TypeID = "settler"
	runtime.FoundingHistoryVersion = rules.OriginalFoundingHistoryVersion
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions, state.Rules.ContentHash = raw, hash
	state.AIControl.RulesHash = hash
	sources := fixtureSources()
	command := Command{SchemaVersion: CommandSchemaV1, ID: "actual-found-body", ActorPlayerID: "player-a", Type: CommandFoundCity, Payload: []byte(`{"unit_id":"settler","city_id":"actual-city","name":"Actual city"}`)}
	next, events, _, err := Apply(state, command, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, event := range events {
		if event.AIObservations == nil {
			continue
		}
		for _, fact := range event.AIObservations.Cities {
			if fact.Kind != AICityCreated {
				continue
			}
			if fact.Founding == nil || fact.Founding.Version != rules.OriginalFoundingHistoryVersion || fact.Founding.CommandID != command.ID || fact.Founding.UnitID != "settler" {
				t.Fatal("actual ordinary body lost exact consumption provenance", fact)
			}
			found = true
		}
	}
	if !reflect.DeepEqual(next.RNG, state.RNG) {
		t.Fatal("founding metadata consumed RNG")
	}
	if !found || len(next.Units) != 0 {
		t.Fatal("created evidence preceded actual settler consumption")
	}
	copied := cloneAICityObservations(events[0].AIObservations.Cities)
	copied[0].Founding.UnitID = "changed-copy"
	if events[0].AIObservations.Cities[0].Founding.UnitID != "settler" {
		t.Fatal("founding event metadata aliases clone")
	}
	human := state
	human.Players = append([]Player(nil), state.Players...)
	for i := range human.Players {
		if human.Players[i].ID == command.ActorPlayerID {
			human.Players[i].Controller = ControllerHuman
		}
	}
	humanNext, humanEvents, _, err := Apply(human, command, human.Rules, fixtureSources())
	if err != nil || !reflect.DeepEqual(humanNext.Units, next.Units) || !reflect.DeepEqual(humanNext.Cities, next.Cities) || !reflect.DeepEqual(humanNext.RNG, next.RNG) || humanEvents[0].AIObservations != nil {
		t.Fatal("private body journal changed shared human/AI mechanics", err)
	}
	// Legacy profile omits the NEW metadata; no saved rules/profile migration.
	runtime.FoundingHistoryVersion = ""
	raw, hash, err = rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions, state.Rules.ContentHash = raw, hash
	state.AIControl.RulesHash = hash
	_, legacy, _, err := Apply(state, command, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range legacy {
		if event.AIObservations != nil {
			for _, fact := range event.AIObservations.Cities {
				if fact.Founding != nil {
					t.Fatal("legacy event silently gained founding provenance")
				}
			}
		}
	}
	if _, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "bad-found", ActorPlayerID: "player-a", Type: CommandFoundCity, Payload: []byte(`{}`)}, state.Rules, sources); err == nil {
		t.Fatal("failed body accepted")
	}
}
