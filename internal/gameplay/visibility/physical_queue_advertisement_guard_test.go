package visibility

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func queuePhysical(t *testing.T, state engine.State, kind string, payload string, token string) engine.State {
	t.Helper()
	next, _, _, err := engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: token, ActorPlayerID: "a", Type: kind, Payload: []byte(payload)}, state.Rules, engine.Sources{Clock: topologyClock{}, IDs: &topologyIDs{}, RNG: topologyRNG{}})
	if err != nil {
		t.Fatal(err)
	}
	return next
}
func TestPhysicalQueueAdvertisementCurrentCargoTransportAndQueuedCreationAliases(t *testing.T) {
	for _, mode := range []string{"simultaneous", "hybrid"} {
		t.Run(mode, func(t *testing.T) {
			state := physicalQueueState(t, true, mode)
			state.Units[0].CargoCapacity = 4
			state.Units[0].CargoDomains = []string{engine.DomainLand}
			cargo := state.Units[0]
			cargo.ID = "cargo"
			cargo.ArmyID = ""
			cargo.TransportID = "A0"
			cargo.TileID = ""
			cargo.CargoCapacity = 0
			state.Units = append(state.Units, cargo)
			state = queuePhysical(t, state, engine.CommandSleep, `{"unit_id":"A0"}`, "sleep-carrier")
			p, err := Project(state, "a")
			if err != nil {
				t.Fatal(err)
			}
			for _, a := range p.LegalActions {
				if a.EntityID == "cargo" && (a.Command == engine.CommandDisembark || a.Command == engine.CommandSleep) {
					t.Fatal("current cargo borrowed pending transport cohort")
				}
			}
			if !physicalSleepFor(p, "B0") {
				t.Fatal("cargo reservation blocked unrelated current army")
			}
			state = physicalQueueState(t, true, mode)
			for i := range state.Units {
				if state.Units[i].ArmyID == "A" || state.Units[i].ArmyID == "B" {
					state.Units[i].ArmyID = ""
				}
			}
			state.Armies = state.Armies[2:]
			state = queuePhysical(t, state, engine.CommandArmyCreate, `{"army_id":"future-group","unit_ids":["A0","B0"]}`, "queued-create")
			p, err = Project(state, "a")
			if err != nil {
				t.Fatal(err)
			}
			if physicalSleepFor(p, "A0") || physicalSleepFor(p, "B0") || !physicalSleepFor(p, "C0") {
				t.Fatal("queued actual group alias borrowed a physical member or blocked unrelated cohort")
			}
		})
	}
}
func physicalSleepFor(p Projection, id string) bool {
	for _, a := range p.LegalActions {
		if a.Command == engine.CommandSleep && a.EntityID == id {
			return true
		}
	}
	return false
}
func TestPhysicalQueueAdvertisementFiltersForeignPayloadBeforeParsingAndIgnoredMetadata(t *testing.T) {
	state := physicalQueueState(t, true, "simultaneous")
	state = queuePhysical(t, state, engine.CommandSleep, `{"unit_id":"A0"}`, "own-sleep")
	before, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	rawBefore, _ := json.Marshal(before)
	state.Policy.Queue = append(state.Policy.Queue, engine.TurnPolicyCommand{Kind: "action", ActorID: "b", CommandID: "foreign-canary", IdempotencyKey: "foreign-canary", Payload: []byte(`{"HIDDEN_CENSUS_CANARY": ["unknown-owned-actor-schema"]}`)})
	after, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	rawAfter, _ := json.Marshal(after)
	if !bytes.Equal(rawBefore, rawAfter) || bytes.Contains(rawAfter, []byte("HIDDEN_CENSUS_CANARY")) {
		t.Fatal("foreign queued payload parsed/disclosed or changed independent eligibility")
	}
	// This ordinary nonphysical family's metadata unit_id is a sort key, not
	// controlled-body membership. Do not reserve/free physical agents from it.
	refs, known := CommandPhysicalSubjectKeys(engine.CommandSetResearch, []byte(`{"advance_id":"TECH","unit_id":"B0"}`))
	if !known || len(refs) != 0 {
		t.Fatal("ignored metadata became physical resource", refs)
	}
}
func TestPhysicalQueueAdvertisementAmbiguousSchemasAndCancelledContextFailClosed(t *testing.T) {
	for _, payload := range []string{`{"unit_id":"A0","unit_id":"B0"}`, `{"unit_id":"A0","UNIT_ID":"B0"}`, `{"unit_id":null}`, `{"unit_id":1}`, `{"unit_id":""}`} {
		if _, known := CommandPhysicalSubjectKeys(engine.CommandMoveUnit, []byte(payload)); known {
			t.Fatal("ambiguous/absent owned actor admitted", payload)
		}
	}
	state := physicalQueueState(t, true, "simultaneous")
	state = queuePhysical(t, state, engine.CommandSleep, `{"unit_id":"A0"}`, "own-sleep")
	p, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got := independentQueuedUnitActions(ctx, state, p, "a"); len(got) != 0 {
		t.Fatal("cancelled current queue observation advertised actors")
	}
	if _, err := ProjectContext(ctx, state, "a"); err != context.Canceled {
		t.Fatal("cancelled projection lost cancellation", err)
	}
}
func TestPhysicalQueueAdvertisementIsNotStaleMechanicalAuthority(t *testing.T) {
	state := physicalQueueState(t, true, "simultaneous")
	state = queuePhysical(t, state, engine.CommandSleep, `{"unit_id":"A0"}`, "own-sleep")
	p, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	var body *ActionProjection
	for i := range p.LegalActions {
		a := &p.LegalActions[i]
		if a.Command == engine.CommandMoveUnit && a.EntityID == "B0" {
			body = a
			break
		}
	}
	if body == nil {
		t.Fatal("independent current movement unavailable")
	}
	for i := range state.Units {
		if state.Units[i].ID == "B0" {
			state.Units[i].Movement = 0
			state.Units[i].FirstMove = nil
		}
	}
	before := mustStateJSON(t, state)
	_, _, _, err = engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "stale-move", ActorPlayerID: "a", Type: body.Command, Payload: body.Payload}, state.Rules, engine.Sources{Clock: topologyClock{}, IDs: &topologyIDs{}, RNG: topologyRNG{}})
	if err == nil {
		t.Fatal("stale advertisement granted movement")
	}
	if !bytes.Equal(before, mustStateJSON(t, state)) {
		t.Fatal("rejected stale action changed mechanics/RNG/queued body")
	}
}

func TestPhysicalQueueAdvertisementBindsBothEmbarkActorAndTargetCarrier(t *testing.T) {
	for _, mode := range []string{"simultaneous", "hybrid"} {
		t.Run(mode, func(t *testing.T) {
			state := physicalQueueState(t, true, mode)
			state.Units[0].CargoCapacity = 4
			state.Units[0].CargoDomains = []string{engine.DomainLand}
			for i := range state.Units {
				if state.Units[i].ArmyID == "B" {
					state.Units[i].ArmyID = ""
				}
			}
			state.Armies = append(state.Armies[:1], state.Armies[2:]...)
			queuedCarrier := queuePhysical(t, state, engine.CommandSleep, `{"unit_id":"A0"}`, "carrier-sleep")
			p, err := Project(queuedCarrier, "a")
			if err != nil {
				t.Fatal(err)
			}
			if !physicalSleepFor(p, "B0") {
				t.Fatal("unrelated passenger denied ordinary action")
			}
			for _, a := range p.LegalActions {
				if a.Command == engine.CommandEmbark && a.TargetID == "A0" {
					t.Fatal("free passenger borrowed another pending carrier")
				}
			}
			queuedEmbark := queuePhysical(t, state, engine.CommandEmbark, `{"unit_id":"B0","transport_id":"A0"}`, "both-subjects")
			p, err = Project(queuedEmbark, "a")
			if err != nil {
				t.Fatal(err)
			}
			if physicalSleepFor(p, "B0") || physicalSleepFor(p, "A0") || physicalSleepFor(p, "A1") || !physicalSleepFor(p, "C0") {
				t.Fatal("queued embark failed to retain BOTH actual physical cohorts")
			}
			for _, unit := range queuedEmbark.Units {
				if unit.ID == "B0" && unit.TransportID != "" {
					t.Fatal("queued transport was physical cargo evidence")
				}
			}
		})
	}
}
