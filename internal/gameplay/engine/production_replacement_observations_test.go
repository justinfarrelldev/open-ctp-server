package engine

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func aiProductionReplacementFixture(t *testing.T) State {
	t.Helper()
	state := aiQueueObservationFixture()
	runtime := rules.RuntimeRules{CompatibilityVersion: rules.CTP2CompatibilityVersion, Starter: rules.RuntimeStarter{Domain: DomainLand, Movement: 1, Health: 1}, Units: []rules.RuntimeUnitDefinition{{ID: "warrior", Domain: DomainLand, Movement: 1, Health: 1, ProductionCost: 7}}, Production: []rules.RuntimeProduction{{ID: "warrior", Kind: ProductionUnit, Cost: 7}, {ID: "building", Kind: ProductionBuilding, Cost: 9}}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules = RulesPin{Version: rules.CTP2CompatibilityVersion, Definitions: raw, ContentHash: hash}
	state.AIControl.RulesHash = hash
	state.Cities[0].Population = 3
	return state
}
func TestSharedReplacementEligibilityUsesEmptyCandidateQueueWithoutAppendInference(t *testing.T) {
	for _, kind := range []string{"duplicate-building", "full", "obsolete-old-entry"} {
		t.Run(kind, func(t *testing.T) {
			state := aiProductionReplacementFixture(t)
			switch kind {
			case "duplicate-building":
				state.Cities[0].Queue = []ProductionItem{{ID: "building", Kind: ProductionBuilding, Cost: 9}}
			case "full":
				for i := 0; i < MaxProductionQueueEntries; i++ {
					state.Cities[0].Queue = append(state.Cities[0].Queue, ProductionItem{ID: "warrior", Kind: ProductionUnit, Cost: 7})
				}
			case "obsolete-old-entry":
				state.Cities[0].Queue = []ProductionItem{{ID: "unknown-old", Kind: ProductionUnit, Cost: 7}}
			}
			before, err := CanonicalStateJSON(state)
			if err != nil {
				t.Fatal(err)
			}
			inspector, err := NewInspector(state)
			if err != nil {
				t.Fatal(err)
			}
			appendOptions := inspector.ProductionOptions("own-city", "player-a", true)
			replacement := inspector.ProductionReplacementOptions("own-city", "player-a", true)
			if replacement == nil || replacement.Operation != "replace" || replacement.Status != "complete" || replacement.Revision != state.Revision || replacement.ContentHash != state.Rules.ContentHash || replacement.CityID != "own-city" {
				t.Fatal("replacement query lost exact owned operation/snapshot binding")
			}
			found := false
			for _, item := range replacement.Items {
				if item.ID == "warrior" && item.Kind == ProductionUnit && item.Cost == 7 {
					found = true
				}
				if kind == "duplicate-building" && item.ID == "building" {
					if containsProductionID(appendOptions.Items, "building") {
						t.Fatal("append and cleared replacement constraints were conflated")
					}
				}
			}
			if !found {
				t.Fatal("valid replacement hidden by old queue/full capacity")
			}
			if kind == "duplicate-building" && !containsProductionID(replacement.Items, "building") {
				t.Fatal("cleared replacement inherited old own building duplicate")
			}
			if kind == "obsolete-old-entry" && appendOptions.Status != "unavailable" {
				t.Fatal("fixture did not distinguish invalid retained prefix")
			}
			if kind == "full" && len(appendOptions.Items) != 0 {
				t.Fatal("fixture did not distinguish append capacity")
			}
			after, _ := CanonicalStateJSON(state)
			if !bytes.Equal(before, after) {
				t.Fatal("read-only replacement forecast allocated identities/changed queue/resources")
			}
			if inspector.ProductionReplacementOptions("own-city", "player-b", true) != nil {
				t.Fatal("foreign replacement catalog escaped owner boundary")
			}
			locked := inspector.ProductionReplacementOptions("own-city", "player-a", false)
			if locked.Status != "unavailable" || len(locked.Items) != 0 {
				t.Fatal("unauthorized phase got complete replacement eligibility")
			}
		})
	}
}
func containsProductionID(items []ProductionItem, id string) bool {
	for _, item := range items {
		if item.ID == id {
			return true
		}
	}
	return false
}

// Actual edit insertions, not retained/reordered entries, debit a typed native
// role. Same ordinary head replacement rules must apply to humans and AI.
func TestAcceptedAIProductionEditRecordsOnlyActualNewRowsAfterAtomicValidation(t *testing.T) {
	state := aiProductionReplacementFixture(t)
	state.Cities[0].Queue = []ProductionItem{{ID: "warrior", Kind: ProductionUnit, Cost: 7}, {ID: "building", Kind: ProductionBuilding, Cost: 9}}
	state.Cities[0].StoredProduction = 6
	identified, err := WithQueueIdentities(state)
	if err != nil {
		t.Fatal(err)
	}
	old0, old1 := identified.Cities[0].Queue[0].EntryID, identified.Cities[0].Queue[1].EntryID
	payload, _ := json.Marshal(EditProductionPayload{CityID: "own-city", Entries: []QueueSelection{{EntryID: old1}, {ItemID: "warrior"}, {EntryID: old0}, {ItemID: "warrior"}}})
	command := aiObservedQueueCommand()
	command.ID = "native-edit"
	command.Type = CommandEditProduction
	command.Payload = payload
	next, events, _, err := Apply(state, command, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	batch := events[0].AIObservations
	if batch == nil || len(batch.Production) != 2 {
		t.Fatal("accepted edit did not distinguish inserted from retained rows")
	}
	for i, position := range []int{1, 3} {
		fact := batch.Production[i]
		item := next.Cities[0].Queue[position]
		if fact.Operation != "edit" || fact.Position != position || fact.Ordinal != i || fact.CommandID != command.ID || fact.EntryID != item.EntryID || fact.ItemID != "warrior" || fact.Cost != 7 {
			t.Fatal("edit evidence differs from actual new row", fact)
		}
		if item.EntryID == old0 || item.EntryID == old1 {
			t.Fatal("edit reused retained identity for new row")
		}
	}
	if next.Cities[0].StoredProduction != 0 || len(state.Cities[0].Queue) != 2 || state.Cities[0].StoredProduction != 6 {
		t.Fatal("AI edit bypassed shared head-change loss or mutated caller")
	}
	bad := command
	bad.Payload = []byte(`{"city_id":"own-city","entries":[{"item_id":"warrior"},{"item_id":"unknown"}]}`)
	if _, events, _, err := Apply(state, bad, state.Rules, fixtureSources()); err == nil || events != nil {
		t.Fatal("partially rejected edit journaled an inserted prefix")
	}
	for _, entries := range [][]QueueSelection{{{EntryID: old1}, {EntryID: old0}}, {}} {
		payload, _ := json.Marshal(EditProductionPayload{CityID: "own-city", Entries: entries})
		command.Payload = payload
		_, events, _, err := Apply(state, command, state.Rules, fixtureSources())
		if err != nil {
			t.Fatal(err)
		}
		if events[0].AIObservations != nil {
			t.Fatal("retained/reordered/cleared-only edit fabricated new insertion debit")
		}
	}
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		human := state
		human.Players = append([]Player(nil), state.Players...)
		for i := range human.Players {
			if human.Players[i].ID == "player-a" {
				human.Players[i].Controller = controller
			}
		}
		command.Payload = []byte(`{"city_id":"own-city","entries":[{"item_id":"warrior"}]}`)
		next, events, _, err := Apply(human, command, human.Rules, fixtureSources())
		if err == nil && controller == ControllerHuman && events[0].AIObservations != nil {
			t.Fatal("human edit acquired private native insertion evidence")
		}
		if err != nil || next.Cities[0].StoredProduction != 0 {
			t.Fatal("shared replacement authority differs by controller", controller, err)
		}
	}
}
