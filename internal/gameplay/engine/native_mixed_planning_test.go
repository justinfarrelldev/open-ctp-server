package engine

import (
	"errors"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
)

func TestNativeMixedPlanningReplaysHumanBodiesBeforeNextSourceBegin(t *testing.T) {
	for _, mode := range []string{turns.ModeSimultaneous, turns.ModeHybrid} {
		t.Run(mode, func(t *testing.T) {
			state := nativeSourcePlanningFixture(t, []string{"planner", "robot"}, true)
			state.Phase.Mode = mode
			for i := range state.Players {
				if state.Players[i].ID == "robot" {
					state.Players[i].Controller = ControllerAI
				}
			}
			sources := fixtureSources()
			apply := func(id, kind string, payload []byte) []Event {
				t.Helper()
				next, events, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: id, ActorPlayerID: "planner", Type: kind, Payload: payload}, state.Rules, sources)
				if err != nil {
					t.Fatal(err)
				}
				state = next
				return events
			}
			move := []byte(`{"unit_id":"mover","path":["t1"]}`)
			apply("move", CommandMoveUnit, move)
			apply("invalidated", CommandMoveUnit, move)
			if state.Units[0].TileID != "t0" || len(state.Policy.Queue) != 2 {
				t.Fatal("human orders ran before quorum closure")
			}
			events := apply("human-close", CommandRoundComplete, nil)
			if len(events) != 1 || events[0].Type != "turn.resolved" || events[0].CommandID != "human-close" || state.Units[0].TileID != "t1" {
				t.Fatalf("expected the original human receipt to resolve the queued bodies, got %+v", events)
			}
			if len(state.Notifications) != 1 || state.Notifications[0].PlayerID != "planner" || state.Notifications[0].CommandID != "invalidated" || state.Notifications[0].Turn != 1 {
				t.Fatalf("missing old-year actor-owned rejection: %+v", state.Notifications)
			}
			state = reloadNativeSourceConflictFixture(t, state)
			h := state.NativeSourceTurn.Events
			if state.Policy.Stage != turns.StageSourceReplay || state.Phase.Turn != 1 || !state.Phase.ResolutionLocked || len(state.Policy.Queue) != 0 || h.SelectedActor != "robot" || len(h.Queue) != 1 || h.Queue[0].Kind != NativeSourceEventBeginTurn || h.Queue[0].Actor != "robot" {
				t.Fatalf("did not retain the actual robot Begin and locked old year: %+v %+v", state.Phase, h)
			}
			for _, command := range []Command{
				{ActorPlayerID: "planner", Type: CommandMoveUnit, Payload: move},
				{ActorPlayerID: "robot", Type: CommandPass},
			} {
				command.SchemaVersion, command.ID = CommandSchemaV1, "must-not-cross-replay"
				_, events, _, err := Apply(state, command, state.Rules, sources)
				if !errors.Is(err, ErrNativeSourceTurnCallbacksUnavailable) || len(events) != 0 {
					t.Fatalf("fresh human order or fake AI PASS crossed the lock: %v %v", err, events)
				}
			}
		})
	}
}

func TestNativeMixedPlanningRetainsLaterHumansOrdersDuringSourceAI(t *testing.T) {
	state := nativeSourcePlanningFixture(t, []string{"planner", "robot", "peer"}, true)
	for i := range state.Players {
		if state.Players[i].ID == "robot" {
			state.Players[i].Controller = ControllerAI
		}
	}
	unit := Unit{ID: "peer-unit", OwnerID: "peer", TileID: "t1"}
	runtime := mustNativeBirthRuntime(t, state)
	if err := applyUnitDefinition(&unit, runtime.Units[0]); err != nil {
		t.Fatal(err)
	}
	unit.Movement = unit.MaxMovement
	state.Units = append(state.Units, unit)
	if err := NativePhysicalUnitAppended(&state, unit.ID); err != nil {
		t.Fatal(err)
	}
	if err := InitializeNativeLifecycleJournal(&state, unit.OwnerID); err != nil {
		t.Fatal(err)
	}
	sources := fixtureSources()
	apply := func(actor, id, kind, payload string) {
		t.Helper()
		next, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ActorPlayerID: actor, ID: id, Type: kind, Payload: []byte(payload)}, state.Rules, sources)
		if err != nil {
			t.Fatal(err)
		}
		state = next
	}
	apply("peer", "peer-order", CommandSleep, `{"unit_id":"peer-unit"}`)
	apply("planner", "planner-close", CommandRoundComplete, `{}`)
	if state.Phase.ResolutionLocked {
		t.Fatal("closed before the second human submitted their intent")
	}
	apply("peer", "peer-close", CommandRoundComplete, `{}`)
	state = reloadNativeSourceConflictFixture(t, state)
	if actor, handled := NativePlanningAIWorkerActor(state); !handled || actor != "robot" {
		t.Fatalf("scheduled %q instead of real next source AI", actor)
	}
	if len(state.Policy.Queue) != 1 || state.Policy.Queue[0].ActorID != "peer" || state.Policy.Queue[0].CommandID != "peer-order" || state.Units[1].Asleep {
		t.Fatal("an unselected human's order did not remain queued behind the actual next actor")
	}
	state.Policy.Queue[0].UnitOrArmyID = "different-unit"
	if _, err := CanonicalStateJSON(state); err == nil {
		t.Fatal("restore allowed replacing a retained order's sorting subject")
	}
	state.Policy.Queue[0].UnitOrArmyID = "peer-unit"
	state.Policy.Queue[0].IdempotencyKey = "different-submission"
	if _, err := CanonicalStateJSON(state); err == nil {
		t.Fatal("restore accepted a retained order from a different receipt")
	}

}

func TestNativeMixedHybridConflictPausesAtSelectedHuman(t *testing.T) {
	s := nativeSourcePlanningFixture(t, []string{"planner", "robot"}, true)
	s.Phase.Mode = turns.ModeHybrid
	for i := range s.Players {
		if s.Players[i].ID == "robot" {
			s.Players[i].Controller = ControllerAI
		}
	}
	s.Policy.Wars = []TurnPolicyWar{{A: "planner", B: "robot"}}
	apply := func(id, kind string) {
		t.Helper()
		next, _, _, err := Apply(s, Command{SchemaVersion: CommandSchemaV1, ID: id, ActorPlayerID: "planner", Type: kind}, s.Rules, fixtureSources())
		if err != nil {
			t.Fatal(err)
		}
		s = reloadNativeSourceConflictFixture(t, next)
	}
	apply("close", "round-complete")
	if s.Policy.Stage != turns.StageSourceReplay || len(s.Policy.Components) != 1 || s.NativeSourceTurn.Events.SelectedActor != "planner" {
		t.Fatalf("did not open conflict after replay: %+v", s.Policy)
	}
	apply("end-conflict", CommandPass)
	if s.NativeSourceTurn.Events.SelectedActor != "robot" {
		t.Fatal("PASS did not run human End")
	}
}

func TestNativeMixedPlanningDeadlinePersistsUntilHumanQuorum(t *testing.T) {
	s := nativeSourcePlanningFixture(t, []string{"planner", "robot", "peer"}, true)
	for i := range s.Players {
		if s.Players[i].ID == "robot" {
			s.Players[i].Controller = ControllerAI
		}
	}
	sources := fixtureSources()
	apply := func(kind, id string, payload []byte) {
		t.Helper()
		n, _, _, err := Apply(s, Command{SchemaVersion: CommandSchemaV1, ID: id, ActorPlayerID: "planner", Type: kind, Payload: payload}, s.Rules, sources)
		if err != nil {
			t.Fatal(err)
		}
		s = reloadNativeSourceConflictFixture(t, n)
	}
	apply(CommandMoveUnit, "order", []byte(`{"unit_id":"mover","path":["t1"]}`))
	d := s.Policy.Deadline
	if d == nil || d.AtUnix != sources.Clock.Now().Unix()+86400 || d.PlayerID != "planner" {
		t.Fatalf("incorrect initial deadline: %+v", d)
	}
	apply(CommandRoundComplete, "close", nil)
	if s.Policy.Deadline.AtUnix != d.AtUnix || s.Policy.Deadline.PlayerID != "peer" {
		t.Fatal("deadline did not retain epoch and advance to next open human")
	}
}

func TestNativeMixedPlanningCountryBodyAtomicWithOriginalWork(t *testing.T) {
	s := nativeSourcePlanningFixture(t, []string{"planner", "robot"}, true)
	for i := range s.Players {
		if s.Players[i].ID == "robot" {
			s.Players[i].Controller = ControllerAI
		}
	}
	sources := fixtureSources()
	s, _, _, err := Apply(s, Command{SchemaVersion: 1, ID: "close", ActorPlayerID: "planner", Type: CommandRoundComplete}, s.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	if err := beginNativeSourceEvent(&s); err != nil {
		t.Fatal(err)
	}
	n := nationForID(&s, "nation-robot")
	n.NativeParticipant.Phase = NativeParticipantPhasePublicWorks
	if err := enterNativeSourceCallback(&s, NativeSourceCallbackPublicWorks); err != nil {
		t.Fatal(err)
	}
	s = reloadNativeSourceConflictFixture(t, s)
	cmd := nativeProgressCommand(t, s)
	calls := 0
	sources.PrepareNativeParticipantProgress = func(_ State, r NativeParticipantProgressRequest) (*NativeParticipantProgressAdmission, error) {
		calls++
		return NewNativeParticipantPolicyAdmission(r, NativeParticipantPolicyProposeBody, &NativeParticipantPolicyBody{Type: cmd.Type, CommandID: cmd.ID, Payload: cmd.Payload, Work: cmd.AI})
	}
	cmd.AI.ExpectedSequence = 1
	if _, _, _, err := Apply(s, cmd, s.Rules, sources); err == nil || calls != 0 {
		t.Fatal("stale CAS reached factory")
	}
	cmd.AI.ExpectedSequence = 0
	good := cmd.Payload
	cmd.Payload = []byte(`{"public_works_percent":101}`)
	if _, events, _, err := Apply(s, cmd, s.Rules, sources); err == nil || len(events) != 0 || calls != 1 {
		t.Fatalf("invalid ordinary body not atomically rejected: %v %d", err, calls)
	}
	cmd.Payload = good
	next, events, _, err := Apply(s, cmd, s.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	next = reloadNativeSourceConflictFixture(t, next)
	w, ok := findAIPlayerWork(next.AIControl, "robot")
	n = nationForID(&next, "nation-robot")
	if !ok || w.ContentHash != cmd.AI.Next.ContentHash || len(events) != 1 || events[0].CommandID != cmd.ID || n.NativeParticipant.Phase != NativeParticipantPhaseScience || *n.PublicWorksPercent != 58 || next.NativeSourceTurn.Events.Current.Callback != NativeSourceCallbackScience {
		t.Fatal("ordinary effect, callback and work not committed on one receipt")
	}
}

func TestNativeMixedPlanningDirectorReceiptsWrapAndReopen(t *testing.T) {
	for _, mode := range []string{turns.ModeHybrid, turns.ModeSimultaneous} {
		t.Run(mode, func(t *testing.T) {
			s := nativeSourcePlanningFixture(t, []string{"planner", "robot"}, true)
			s.Phase.Mode = mode
			for i := range s.Players {
				if s.Players[i].ID == "robot" {
					s.Players[i].Controller = ControllerAI
				}
			}
			sources := fixtureSources()
			s, _, _, err := Apply(s, Command{SchemaVersion: 1, ID: "close", ActorPlayerID: "planner", Type: CommandRoundComplete}, s.Rules, sources)
			if err != nil {
				t.Fatal(err)
			}
			nationForID(&s, "nation-planner").NativeParticipant.Phase = NativeParticipantPhaseMap
			for _, actor := range []string{"robot", "neutral"} {
				s = reloadNativeSourceConflictFixture(t, s)
				cmd, _ := positionNativePlanningDirectorSubmission(t, &s, actor, &sources)
				s, _, _, err = Apply(s, cmd, s.Rules, sources)
				if err != nil {
					t.Fatalf("%s: %v", actor, err)
				}
			}
			s = reloadNativeSourceConflictFixture(t, s)
			if s.Phase.Turn != 2 || s.Policy.Stage != turns.StagePlanning || s.Policy.Deadline == nil || s.Policy.Deadline.PlanningTurn != 2 || s.Phase.ResolutionLocked || s.NativeSourceTurn.Events.Queue[0].Actor != "planner" {
				t.Fatal("neutral End did not restore next human window")
			}
		})
	}
}

func TestNativeMixedPlanningBombardTargetUsesOrdinaryOwner(t *testing.T) {
	s := nativeSourcePlanningFixture(t, []string{"planner", "robot"}, true)
	for i := range s.Players {
		if s.Players[i].ID == "robot" {
			s.Players[i].Controller = ControllerAI
		}
	}
	s.Cities = append(s.Cities, City{ID: "target", TileID: "t1", OwnerID: "robot"})
	cmd := Command{ID: "bombard", ActorPlayerID: "planner", Type: CommandBombard, Payload: []byte(`{"unit_id":"mover","target_tile_id":"t1","target_player_id":"neutral"}`)}
	entry, err := ordinaryPolicyEnvelope(s, cmd, mustNativeBirthRuntime(t, s), fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	if !entry.Hostile || entry.TargetPlayerID != "robot" {
		t.Fatalf("wrong policy bombard target: %+v", entry)
	}
	s.Policy.Components = [][]string{{"planner", "neutral"}}
	if validateNativePlanningTarget(s, entry) == nil {
		t.Fatal("cross-component bombard admitted")
	}
}

func TestNativeMixedPlanningTerminalRetiresDueWindow(t *testing.T) {
	state := State{Policy: TurnPolicyState{Deadline: &TurnPolicyDeadline{PlanningTurn: 1}}}
	setTerminal(&state, "winner", "reason")
	if state.Policy.Deadline != nil {
		t.Fatal("terminal state kept a live mixed planning deadline")
	}
}
