package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeResearchOffersActualOrdinaryRuinAcquisitionOnlyResetsCurrentTarget(t *testing.T) {
	for _, current := range []bool{false, true} {
		t.Run(map[bool]string{false: "unrelated-offered-gift", true: "current-target-gift"}[current], func(t *testing.T) {
			state := nativeResearchOfferFixture(t)
			none := ""
			state, err := InitializePlayerResearchOffers(context.Background(), state, "player-a", &none)
			if err != nil {
				t.Fatal(err)
			}
			actor := nationForID(&state, "nation-a")
			runtime, _ := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
			order, _ := rules.OriginalResearchAdvanceOrder(runtime)
			chosen := -1
			for i, bit := range actor.ResearchOffers.Offered {
				if bit && ((order[i].ID == actor.ResearchTargetID) == current) {
					chosen = i
					break
				}
			}
			if chosen < 0 {
				t.Fatal("fixture lacks selected offered acquisition")
			}
			id := order[chosen].ID
			prior := cloneNativeResearchOffers(actor.ResearchOffers)
			calls := state.RetailRNG.Calls
			state.Units = []Unit{{ID: "traveller", TypeID: "candidate", OwnerID: "player-a", TileID: "a", Domain: DomainLand, Movement: 1, Health: 1, MaxHealth: 1}}
			state.Tiles[1].Terrain = TerrainPlains
			state.Tiles[1].Ruin = &Ruin{Profile: VillageRuinProfile, TypeRoll: 35, ValueRoll: (chosen*10000 + 5) / 6}
			next, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "actual-ruin-advance", ActorPlayerID: "player-a", Type: CommandMoveUnit, Payload: json.RawMessage(`{"unit_id":"traveller","path":["b"]}`)}, state.Rules, fixtureSources())
			if err != nil {
				t.Fatal(err)
			}
			owned := nationForID(&next, "nation-a")
			if !containsString(owned.Advances, id) || owned.ResearchOffers.Offered[chosen] {
				t.Fatal("actual ordinary acquisition did not clear source SetHasAdvance bit")
			}
			if current {
				if owned.ResearchOffers.ResetCount != 2 || *owned.ResearchOffers.LastAdvanceID != id {
					t.Fatal("current research acquired externally did not reset")
				}
			} else {
				expected := cloneNativeResearchOffers(prior)
				expected.Offered[chosen] = false
				a, _ := json.Marshal(expected)
				b, _ := json.Marshal(owned.ResearchOffers)
				if !bytes.Equal(a, b) || next.RetailRNG.Calls != calls {
					t.Fatal("unrelated grant aged/repruned or drew global RNG")
				}
			}
			if err := ValidateState(next); err != nil {
				t.Fatal(err)
			}
		})
	}
}
func TestNativeResearchOffersActualStealUsesSameAcquisitionCallback(t *testing.T) {
	for _, current := range []bool{false, true} {
		t.Run(map[bool]string{false: "unrelated", true: "current"}[current], func(t *testing.T) {
			state := nativeResearchOfferFixture(t)
			none := ""
			state, err := InitializePlayerResearchOffers(context.Background(), state, "player-a", &none)
			if err != nil {
				t.Fatal(err)
			}
			actor := nationForID(&state, "nation-a")
			r, _ := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
			order, _ := rules.OriginalResearchAdvanceOrder(r)
			id := ""
			for i, offered := range actor.ResearchOffers.Offered {
				if offered && ((order[i].ID == actor.ResearchTargetID) == current) {
					id = order[i].ID
					break
				}
			}
			nationForID(&state, "nation-b").Advances = []string{id}
			spy := task11State()
			state.Units = spy.Units
			state.Cities = spy.Cities
			state.Tiles[1].OwnerID = "player-b"
			calls := state.RetailRNG.Calls
			next, events, err := task11Apply(t, state, CommandStealTechnology, SpecialActionPayload{UnitID: "agent", CityID: "target-city"})
			if err != nil {
				t.Fatal(err)
			}
			actor = nationForID(&next, "nation-a")
			if len(events) != 1 || events[0].Type != EventTechnologyStolen || !containsString(actor.Advances, id) || nativeResearchOffered(*actor, r, id) {
				t.Fatal("actual steal omitted source SetHasAdvance cache transition")
			}
			expected := int64(1)
			if current {
				expected = 2
			}
			if actor.ResearchOffers.ResetCount != expected || next.RetailRNG.Calls != calls+2 {
				t.Fatal("steal callback reset/draw chronology differs", actor.ResearchOffers.ResetCount, next.RetailRNG.Calls, calls)
			}
		})
	}
}

func TestNativeResearchOffersRejectedResetRollsBackOrdinaryBodyAndRNG(t *testing.T) {
	state := nativeResearchOfferFixture(t)
	none := ""
	state, err := InitializePlayerResearchOffers(context.Background(), state, "player-a", &none)
	if err != nil {
		t.Fatal(err)
	}
	owner := nationForID(&state, "nation-a")
	owner.ResearchOffers.ResetCount = math.MaxInt32
	runtime, _ := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	order, _ := rules.OriginalResearchAdvanceOrder(runtime)
	for i, offered := range owner.ResearchOffers.Offered {
		if !offered {
			id := order[i].ID
			owner.Advances = []string{id}
			owner.ResearchOffers.LastAdvanceID = &id
			break
		}
	}
	owner.ResearchProgress = 4
	if err := ValidateState(state); err != nil {
		t.Fatal("rollback fixture must start admitted before actual reset attempt", err)
	}
	before, _ := CanonicalStateJSON(state)
	if _, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "overflow-reset", ActorPlayerID: "player-a", Type: CommandRoundComplete}, state.Rules, fixtureSources()); err == nil {
		t.Fatal("overflowing native reset counter accepted")
	}
	after, _ := CanonicalStateJSON(state)
	if !bytes.Equal(before, after) {
		t.Fatal("failed ordinary research reset committed resource/cache/RNG prefix")
	}
}

func TestNativeResearchOffersActualOrdinaryCompletionResetsCacheAndSharedRNG(t *testing.T) {
	state := nativeResearchOfferFixture(t)
	none := ""
	state, err := InitializePlayerResearchOffers(context.Background(), state, "player-a", &none)
	if err != nil {
		t.Fatal(err)
	}
	actor := nationForID(&state, "nation-a")
	completed := actor.ResearchTargetID
	actor.ResearchProgress = 4
	calls := state.RetailRNG.Calls
	next, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "source-research-completion", ActorPlayerID: "player-a", Type: CommandRoundComplete}, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	actor = nationForID(&next, "nation-a")
	if !containsString(actor.Advances, completed) || actor.ResearchOffers.ResetCount != 2 || actor.ResearchOffers.LastAdvanceID == nil || *actor.ResearchOffers.LastAdvanceID != completed || next.RetailRNG.Calls != calls {
		t.Fatal("actual ordinary earned research omitted native cache reset/draws", actor, next.RetailRNG.Calls, calls)
	}
	runtime, _ := rules.CompileRuntime(next.Rules.Definitions, next.Rules.ContentHash)
	order, _ := rules.OriginalResearchAdvanceOrder(runtime)
	first := ""
	for i, offered := range actor.ResearchOffers.Offered {
		if offered {
			if order[i].ID == completed {
				t.Fatal("source SetHasAdvance did not clear researched bit")
			}
			if first == "" {
				first = order[i].ID
			}
		}
	}
	if actor.ResearchTargetID != first {
		t.Fatal("research continuation substituted canonical ID order", actor.ResearchTargetID, first)
	}
	raw, _ := CanonicalStateJSON(next)
	if _, err := DecodeCanonicalStateJSON(raw); err != nil {
		t.Fatal("accepted actual cache/RNG could not reload", err)
	}
}
