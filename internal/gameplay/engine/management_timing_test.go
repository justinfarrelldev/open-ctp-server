package engine

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// CtpAi::BeginTurn1380-1545 uses country setters in the current management
// invocation, not a future planning turn. Explicit shared pin, turn1, no RNG
// draws: both controllers must store58 then37 now and preserve queued orders.
func managementTimingState(t *testing.T, mode, controller string, enabled bool) State {
	t.Helper()
	s := runtimeStartedState(t)
	r, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	if enabled {
		r.ManagementTimingVersion = rules.OriginalManagementTimingVersion
	}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(*r)
	if err != nil {
		t.Fatal(err)
	}
	s.Rules = RulesPin{Version: r.CompatibilityVersion, ContentHash: hash, Definitions: raw}
	s.Phase.Mode = mode
	s.Players[0].Controller = controller
	encoded, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	s, err = DecodeCanonicalStateJSON(encoded)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func TestManagementTimingCurrentBodiesPreservePolicyAllModesAndControllers(t *testing.T) {
	for _, mode := range []string{"sequential", "long_turn", "simultaneous", "hybrid"} {
		for _, controller := range []string{ControllerHuman, ControllerAI} {
			t.Run(mode+"/"+controller, func(t *testing.T) {
				s := managementTimingState(t, mode, controller, true)
				// An unrelated real queued command must not suppress management. Its
				// acceptance is NOT used as any scalar body result.
				if mode == "simultaneous" || mode == "hybrid" {
					s.Units = []Unit{{ID: "queued-unit", TypeID: "UNIT_SYNTHETIC", OwnerID: "player-a", TileID: "tile-a", Domain: DomainLand, Movement: 100, MaxMovement: 100, Health: 1, MaxHealth: 1}}
					var err error
					s, _, _, err = Apply(s, Command{SchemaVersion: CommandSchemaV1, ID: "unrelated-planning", ActorPlayerID: "player-a", Type: CommandFortify, Payload: []byte(`{"unit_id":"queued-unit"}`)}, s.Rules, fixtureSources())
					if err != nil {
						t.Fatal(err)
					}
					raw, _ := CanonicalStateJSON(s)
					s, err = DecodeCanonicalStateJSON(raw)
					if err != nil {
						t.Fatal(err)
					}
				}
				policy, phase, rng := s.Policy, s.Phase, append([]RNGDomainState(nil), s.RNG...)
				for n, percent := range []int{58, 37} {
					body, _ := json.Marshal(map[string]int{"public_works_percent": percent})
					next, events, _, err := Apply(s, Command{SchemaVersion: CommandSchemaV1, ID: []string{"management-first", "management-second"}[n], ActorPlayerID: "player-a", Type: CommandSetPublicWorksRate, Payload: body}, s.Rules, fixtureSources())
					if err != nil {
						t.Fatal(err)
					}
					if len(events) != 1 || events[0].Type != EventPublicWorksRateChanged || next.Nations[0].PublicWorksPercent == nil || *next.Nations[0].PublicWorksPercent != percent {
						t.Fatalf("management was deferred: %+v %+v", events, next.Nations)
					}
					if !reflect.DeepEqual(next.Policy, policy) || !reflect.DeepEqual(next.Phase, phase) || !reflect.DeepEqual(next.RNG, rng) {
						t.Fatal("management mutated turn/deadline/queue/earlyend/RNG")
					}
					raw, err := CanonicalStateJSON(next)
					if err != nil {
						t.Fatal(err)
					}
					s, err = DecodeCanonicalStateJSON(raw)
					if err != nil {
						t.Fatal(err)
					}
				}
			})
		}
	}
}
func TestManagementTimingLegacyPlanningStillQueuesAndStrictGatesHold(t *testing.T) {
	for _, mode := range []string{"simultaneous", "hybrid"} {
		s := managementTimingState(t, mode, ControllerAI, false)
		next, events, _, err := Apply(s, Command{SchemaVersion: CommandSchemaV1, ID: "legacy", ActorPlayerID: "player-a", Type: CommandSetPublicWorksRate, Payload: []byte(`{"public_works_percent":58}`)}, s.Rules, fixtureSources())
		if err != nil || events[0].Type != "command.queued" || next.Nations[0].PublicWorksPercent != nil {
			t.Fatal("legacy timing changed", err)
		}
	}
	for _, kind := range []string{"closed", "locked", "inactive", "component-external"} {
		t.Run(kind, func(t *testing.T) {
			s := managementTimingState(t, "hybrid", ControllerAI, true)
			switch kind {
			case "closed":
				s.Policy.EarlyEnds = []string{"player-a"}
			case "locked":
				s.Phase.ResolutionLocked = true
			case "inactive":
				s.Players[0].Lifecycle = PlayerLeft
			case "component-external":
				s.Policy.Stage = "conflict"
				s.Policy.Components = [][]string{{"player-b"}}
				s.Phase.ActivePlayerIndex = 1
			}
			if _, _, _, err := Apply(s, Command{SchemaVersion: CommandSchemaV1, ID: "forbidden", ActorPlayerID: "player-a", Type: CommandSetPublicWorksRate, Payload: []byte(`{"public_works_percent":58}`)}, s.Rules, fixtureSources()); err == nil {
				t.Fatal("management gained phase authority")
			}
		})
	}
}
