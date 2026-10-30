package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeBarbarianBirthFixture(t *testing.T) State {
	t.Helper()
	state := nativeParticipantConstructorFixture(t)
	empire, err := ConstructNativeParticipant(context.Background(), state, NativeParticipantSetup{PlayerID: "human", NationID: "nation-human", CivilizationID: "CIV", NativeIndex: 1, Controller: ControllerHuman})
	if err != nil {
		t.Fatal(err)
	}
	empire.Phase.Turn = 9
	empire.Revision = 42
	empire.EventSequence = 71
	empire.Barbarians = &BarbarianState{PlayerID: "actual-managed-neutral"}
	return empire
}

func TestNativeBarbarianBirthUsesActualFrontierAndDoesNotCopyLiveTemplateHistory(t *testing.T) {
	state := nativeBarbarianBirthFixture(t)
	template := state.Nations[0]
	template.ID = "nation-barbarian"
	template.CivilizationID = "BARBARIAN"
	// A live template's source assignment and raw casualty history are NOT the
	// actual late actor's past. Its legitimate starting discoveries may persist.
	rawHistory := *template.NativeEconomy
	rawHistory.RawHomeDefeat = 25
	template.NativeEconomy = &rawHistory
	state.Barbarians.NationTemplate = &template
	if err := ensureBarbarianActor(&state, mustNativeBirthRuntime(t, state)); err != nil {
		t.Fatal(err)
	}
	identity, err := OwnNativePlayerIdentity(state, "actual-managed-neutral")
	if err != nil || identity == nil || identity.CreatedTurn != 9 || identity.NativeIndex != 0 || identity.PlayerID != "actual-managed-neutral" || identity.Gender != rules.NativeGenderMale {
		t.Fatal("late actual identity", identity, err)
	}
	nation := nationForID(&state, "nation-barbarian")
	if nation.NativeEconomy == nil || nation.NativeEconomy.CreatedTurn != 9 || nation.NativeEconomy.Turn != 9 || nation.NativeEconomy.RawHomeDefeat != 0 || nation.NativeEconomy.Evaluated || nation.NativeEconomy.OwnerID != "actual-managed-neutral" {
		t.Fatal("late raw history backfilled", nation.NativeEconomy)
	}
	if nation.NativeEconomy == template.NativeEconomy || nation.NativeIdentity == template.NativeIdentity {
		t.Fatal("late canonical metadata aliases dormant/live template")
	}
	if state.Revision != 42 || state.EventSequence != 71 {
		t.Fatal("birth fabricated an event frontier")
	}
}

func TestNativeBarbarianBirthPropagatesMissingActualSourceAuthority(t *testing.T) {
	state := nativeBarbarianBirthFixture(t)
	runtime := mustNativeBirthRuntime(t, state)
	state.AIControl = nil
	players, nations, rng := len(state.Players), len(state.Nations), *state.RetailRNG
	if err := ensureBarbarianActor(&state, runtime); err == nil {
		t.Fatal("late native actor accepted without actual source control identity/pins")
	}
	if len(state.Players) != players || len(state.Nations) != nations || *state.RetailRNG != rng {
		t.Fatal("failed late birth published a partial actor/nation or RNG")
	}
}

func TestNativeBarbarianBirthErrorsReachOrdinaryRuinAndAnnualTransactions(t *testing.T) {
	for _, annual := range []bool{false, true} {
		state := nativeBarbarianBirthFixture(t)
		state = nativeConstructorRepin(t, state, func(runtime *rules.RuntimeRules) {
			profiles, err := rules.RetailRiskProfiles()
			if err != nil {
				t.Fatal(err)
			}
			risk := profiles[1]
			risk.FirstTurn, risk.LastTurn, risk.BarbarianChanceBPS = 0, 350, 10000
			risk.MaxHutBarbarians, risk.MaxSpontaneousBarbarians, risk.RankMin, risk.RankMax = 2, 2, 1, 0
			runtime.Risk = &risk
			runtime.Units = []rules.RuntimeUnitDefinition{{ID: "warrior", Domain: DomainLand, Attack: 10, Defense: 10, Strength: 1, Armor: 1, Firepower: 1, Health: 10, Movement: 100}}
		})
		state.Nations[0].NativeEconomy.RulesHash = state.Rules.ContentHash
		state.Nations[0].NativeEconomy.Turn = state.Phase.Turn
		state.Nations[0].NativeEconomy.Evaluated = true
		// This valid absent-identity snapshot is an authority-negative canary:
		// the late constructor must report its missing canonical control pins.
		state.Nations[0].NativeIdentity = nil
		state.AIControl = nil
		state.Tiles = nil
		for y := 0; y < 12; y++ {
			for x := 0; x < 12; x++ {
				state.Tiles = append(state.Tiles, Tile{ID: fmtTile(x, y), X: x, Y: y, Terrain: TerrainPlains, Open: true})
			}
		}
		state.Units = []Unit{{ID: "traveller", TypeID: "warrior", OwnerID: "human", TileID: fmtTile(5, 6), Domain: DomainLand, Movement: 100, MaxMovement: 100, Health: 10, MaxHealth: 10}}
		body, _ := json.Marshal(map[string]any{"unit_id": "traveller", "path": []string{fmtTile(6, 6)}})
		command := Command{SchemaVersion: CommandSchemaV1, ID: "late-neutral-canary", ActorPlayerID: "human", Type: CommandMoveUnit, Payload: body}
		if annual {
			state.Players[0].Controller = ControllerAI // source annual no-human bounded search.
			command.Type = CommandRoundComplete
			command.Payload = nil
		} else {
			for i := range state.Tiles {
				if state.Tiles[i].ID == fmtTile(6, 6) {
					state.Tiles[i].Ruin = &Ruin{Profile: VillageRuinProfile, TypeRoll: 0, ValueRoll: 0}
				}
			}
		}
		before, err := CanonicalStateJSON(state)
		if err != nil {
			t.Fatal(err)
		}
		sources := fixtureSources()
		_, events, _, err := Apply(state, command, state.Rules, sources)
		if err == nil || !strings.Contains(err.Error(), "native participant construction source pins unavailable") {
			t.Fatalf("annual=%v late error not propagated: %v", annual, err)
		}
		after, _ := CanonicalStateJSON(state)
		if !bytes.Equal(before, after) || len(events) != 0 || sources.IDs.(*sequenceIDs).next != 0 {
			t.Fatal("failed ordinary late birth committed state/RNG/IDs/events")
		}
	}
}

func mustNativeBirthRuntime(t *testing.T, state State) *rules.RuntimeRules {
	t.Helper()
	runtime, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	return &runtime
}
