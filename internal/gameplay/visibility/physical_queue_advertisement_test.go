package visibility

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func physicalQueueState(t *testing.T, enabled bool, mode string) engine.State {
	t.Helper()
	state := productionOptionsState(t)
	rt, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	if enabled {
		rt.PhysicalQueueAdvertisementVersion = rules.OriginalPhysicalQueueAdvertisementVersion
	}
	rt.ManagementTimingVersion = rules.OriginalManagementTimingVersion
	rt.Movement = rules.RuntimeMovement{Configured: true, OpenAccess: true, Terrains: []rules.RuntimeTerrain{{ID: engine.TerrainPlains, Cost: 1, Domains: []string{engine.DomainLand}}, {ID: engine.TerrainForest, Cost: 1, Domains: []string{engine.DomainLand}}}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(rt)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	state.Phase.Mode = mode
	science := 50
	state.Nations = []engine.Nation{{ID: "a", SciencePercent: &science}, {ID: "b"}}
	state.Units = nil
	state.Armies = nil
	for _, name := range []string{"A", "B", "C"} {
		army := engine.Army{ID: name, OwnerID: "a"}
		for n := 0; n < 2; n++ {
			id := fmt.Sprintf("%s%d", name, n)
			state.Units = append(state.Units, engine.Unit{ID: id, TypeID: "first", OwnerID: "a", TileID: state.Tiles[0].ID, ArmyID: name, Domain: engine.DomainLand, Movement: 1, MaxMovement: 1, Health: 1, MaxHealth: 1, VisibilityRange: 2})
			army.UnitIDs = append(army.UnitIDs, id)
		}
		state.Armies = append(state.Armies, army)
	}
	return state
}
func TestPhysicalQueueAdvertisementActualIndependentArmiesBothModesAndControllers(t *testing.T) {
	for _, mode := range []string{"simultaneous", "hybrid"} {
		for _, controller := range []string{engine.ControllerHuman, engine.ControllerAI} {
			for _, enabled := range []bool{false, true} {
				for _, order := range []string{"ABC", "ACB", "BAC", "BCA", "CAB", "CBA"} {
					t.Run(fmt.Sprintf("%s/%s/%t/%s", mode, controller, enabled, order), func(t *testing.T) {
						state := physicalQueueState(t, enabled, mode)
						state.Players[0].Controller = controller
						ids := &topologyIDs{}
						sources := engine.Sources{Clock: topologyClock{}, IDs: ids, RNG: topologyRNG{}}
						queued := map[byte]bool{}
						for i := 0; i < len(order); i++ {
							id := string(order[i]) + "0"
							body, _ := json.Marshal(map[string]string{"unit_id": id})
							next, _, _, err := engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "sleep-" + id, ActorPlayerID: "a", Type: engine.CommandSleep, Payload: body}, state.Rules, sources)
							if err != nil {
								t.Fatal(err)
							}
							state = next
							queued[order[i]] = true
							p, err := Project(state, "a")
							if err != nil {
								t.Fatal(err)
							}
							if p.Rules.PhysicalQueueAdvertisementVersion != rtQueueVersion(enabled) {
								t.Fatal("explicit public queue policy missing")
							}
							if !hasAction(p.LegalActions, engine.CommandSetScienceRate) && p.Diplomacy != nil && p.Diplomacy.SciencePercent != nil {
								t.Fatal("physical advertisement removed management")
							}
							for _, unit := range state.Units {
								if unit.Asleep {
									t.Fatal("queued body physically slept unit")
								}
								advertised := false
								for _, action := range p.LegalActions {
									if action.Command == engine.CommandSleep && action.EntityID == unit.ID {
										advertised = true
									}
								}
								if advertised != (enabled && !queued[unit.ID[0]]) {
									t.Fatal("wrong current independent cohort advertisement", unit.ID, advertised)
								}
							}
						}
					})
				}
			}
		}
	}
}
func rtQueueVersion(enabled bool) string {
	if enabled {
		return rules.OriginalPhysicalQueueAdvertisementVersion
	}
	return ""
}
func TestPhysicalQueueAdvertisementUnknownOwnedSchemaDoesNotSuppressKnownManagement(t *testing.T) {
	state := physicalQueueState(t, true, "simultaneous")
	science := 50
	state.Nations[0].SciencePercent = &science
	command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "unknown", ActorPlayerID: "a", Type: "future-order", Payload: []byte(`{"unit_id":"A0"}`)}
	raw, _ := json.Marshal(command)
	state.Policy.Queue = []engine.TurnPolicyCommand{{Kind: "action", ActorID: "a", CommandID: command.ID, IdempotencyKey: command.ID, Payload: raw}}
	p, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	if !hasAction(p.LegalActions, engine.CommandSetScienceRate) || hasAction(p.LegalActions, engine.CommandSleep) {
		t.Fatal("unknown owner queue either certified independent actors or hid known management")
	}
}
