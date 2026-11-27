package engine

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeCombatDeathRemovesOnlyDeadSquadsNoncontributingPlans(t *testing.T) {
	w := newNativeSourceSchedulerWork()
	w.Matching = &NativeSourceMatchingPass{NoMatch: true}
	w.Classes = &NativeSourceSquadClassPass{}
	for _, id := range []string{"casualty", "survivor"} {
		w.Squads = append(w.Squads, retail.AllocationSquad{ID: id, Agents: []retail.AllocationAgent{{ID: id, Dead: id == "casualty"}}})
		w.SquadBirths = append(w.SquadBirths, NativeSourceSquadBirth{ArmyID: id})
		w.Classes.Armies = append(w.Classes.Armies, NativeSourceArmyClassInput{ArmyID: id})
		w.Matches = append(w.Matches, retail.AllocationPlan{SquadID: id})
	}
	death := NativeSourceAgentDeath{ArmyID: "casualty", Birth: w.SquadBirths[0], Callback: NativeSourceCallbackReference{Callback: NativeSourceCallbackCombatKill, Actor: "attacker"}}
	w.AgentDeaths = []NativeSourceAgentDeath{death}
	ref := NativeSourceCallbackReference{Callback: NativeSourceCallbackProcessSquadChanges, Actor: "defender"}
	if err := removeNativeSourceDeadSquadsData(w, ref, map[string]NativeSourceAgentDeath{death.ArmyID: death}); err != nil {
		t.Fatal(err)
	}
	if w.TotalAgents != 1 || w.CommittedAgents != 0 || len(w.Matches) != 1 || w.Matches[0].SquadID != "survivor" || len(w.AgentDeaths) != 1 || w.AgentDeaths[0].Removed == nil || *w.AgentDeaths[0].Removed != ref || w.AgentDeaths[0].Callback != death.Callback {
		t.Fatal("lost casualty history or changed surviving plans")
	}
}

func TestNativeCombatRetirementReplaysCasualtyOwnersAllocation(t *testing.T) {
	state := nativeSourcePlanningFixture(t, []string{"planner"}, true)
	runtime := mustNativeBirthRuntime(t, state)
	owner, _ := playerByIDValue(state, "neutral")
	cursor := nationForID(&state, owner.NationID).NativeParticipant
	*cursor.SourceRound = 1
	matched := NativeSourceCallbackReference{Actor: owner.ID, EventActor: owner.ID, Version: rules.NativeSourceEventsVersion, EventKind: NativeSourceEventProcessMatches, Callback: NativeSourceCallbackMatchResources, CallbackOrdinal: 1, RulesHash: state.Rules.ContentHash, ProgramHash: state.AIControl.CatalogHash, NativeIdentityHash: cursor.NativeIdentityHash, FrameStage: NativeSourceStageCallback, FrameGeneration: 1, EventSerial: 1, FrameTurn: 1, PlayerRound: 1, ParticipantInvocation: cursor.Invocation}
	ctx := context.Background()
	input := retail.AllocationInput{
		Budgets: []rules.OriginalAIGoalElement{{GoalID: "GOAL_EXPLORE", MaxEval: 1}},
		Goals:   []retail.AllocationGoal{{ID: "g", TypeID: "GOAL_EXPLORE", Sequence: 1, Priority: 100, RequiredClass: retail.ClassExplore, Needed: retail.Strength{Agents: 1}}},
		Squads:  []retail.AllocationSquad{{ID: "casualty", Agents: []retail.AllocationAgent{{ID: "casualty", Class: retail.ClassExplore, Executable: true}}}},
		Bids:    []retail.AllocationBid{{GoalID: "g", AgentID: "casualty", Value: 100}},
	}
	first, err := retail.NewSchedule(ctx, nativeSourceMatchingIdentity(state, owner.ID, matched), input)
	if err != nil {
		t.Fatal(err)
	}
	done, task, err := first.Next(ctx)
	if err != nil || task != nil || len(done.Checkpoint().Allocation.Plans) != 1 {
		t.Fatalf("expected retained unsuccessful bid: %v %v", task, err)
	}
	raw, digest, err := retail.EncodeSchedule(done)
	if err != nil {
		t.Fatal(err)
	}
	w := newNativeSourceSchedulerWork()
	w.Matches = done.Checkpoint().Allocation.Plans
	w.Matching = &NativeSourceMatchingPass{Callback: matched, Checkpoint: freezePassCheckpoint(raw), Digest: digest, NoMatch: true}
	s := nativeSourceResolutionSession{actor: "planner", state: &state, runtime: runtime}
	kill := NativeSourceCallbackReference{Actor: s.actor, FrameGeneration: 2, EventSerial: 2}
	if err := s.validateCombatRetirementWork(owner, w, kill); err != nil {
		t.Fatal(err)
	}
	t.Run("reload before and after squad removal", func(t *testing.T) {
		work := cloneNativeSourceSchedulerWork(w)
		birth := NativeSourceSquadBirth{ArmyID: "casualty", Version: nativeSourceSquadBirthVersion, Turn: 1, NativeIdentityHash: cursor.NativeIdentityHash, Changed: true}
		attacker := nationForID(&state, nationForPlayer(state, s.actor)).NativeParticipant
		deathRef := matched
		deathRef.Actor, deathRef.EventActor, deathRef.SubjectID = s.actor, s.actor, "unit"
		deathRef.Callback, deathRef.EventKind, deathRef.CallbackOrdinal = NativeSourceCallbackCombatKill, NativeSourceEventCombatKill, 0
		deathRef.NativeIdentityHash, deathRef.ParticipantInvocation = attacker.NativeIdentityHash, attacker.Invocation
		deathRef.FrameGeneration, deathRef.EventSerial = 2, 2
		work.Squads = input.Squads
		work.Squads[0].Agents[0].Dead = true
		work.TotalAgents = 1
		work.Classes = &NativeSourceSquadClassPass{Armies: []NativeSourceArmyClassInput{{ArmyID: "casualty", TypeIDs: []string{"unit"}}}}
		work.SquadBirths = []NativeSourceSquadBirth{birth}
		work.AgentDeaths = []NativeSourceAgentDeath{{ArmyID: birth.ArmyID, UnitID: deathRef.SubjectID, Callback: deathRef, Birth: birth, OwnerInvocation: &cursor.Invocation, OwnerRound: cursor.SourceRound}}
		removed := matched
		removed.Callback, removed.CallbackOrdinal, removed.EventSerial, removed.FrameGeneration = NativeSourceCallbackProcessSquadChanges, 0, 3, 3
		state.NativeSourceTurn.Events.NextSerial = 4
		state.NativeSourceTurn.Generation = 3
		for pass := 0; pass < 2; pass++ {
			raw, err := json.Marshal(work)
			if err != nil {
				t.Fatal(err)
			}
			work = new(NativeSourceSchedulerWork)
			if err := json.Unmarshal(raw, work); err != nil {
				t.Fatal(err)
			}
			deaths, err := validateNativeSourceAgentDeaths(state, owner.ID, work, runtime)
			if err != nil {
				t.Fatal(err)
			}
			if err := validateNativeSourceMatchingWork(state, owner.ID, work, runtime); err != nil {
				t.Fatal(err)
			}
			if pass == 0 {
				if err := removeNativeSourceDeadSquadsData(work, removed, deaths); err != nil {
					t.Fatal(err)
				}
			} else if d := deaths[birth.ArmyID]; d.Removed == nil || *d.Removed != removed || d.Callback != deathRef {
				t.Fatal("lost death history after reload")
			}
		}
	})
	w.Matching.Callback.Actor = s.actor
	if err := s.validateCombatRetirementWork(owner, w, kill); err == nil {
		t.Fatal("accepted attacker callback as defender matching proof")
	}
	w.Matching.Callback = matched
	s.actor = owner.ID
	s.strategicComplete = true
	s.command = &Command{ID: NativeStrategicOpportunityCommandID(matched)}
	kill.Actor = owner.ID
	if err := s.validateCombatRetirementWork(owner, w, kill); err != nil {
		t.Fatal(err)
	}
	w.CommittedAgents = 1
	if err := s.validateCombatRetirementWork(owner, w, kill); err == nil {
		t.Fatal("accepted commitment")
	}
	w.CommittedAgents = 0
	encoded, digest, err := retail.EncodeSchedule(first)
	w.Matching.Checkpoint, w.Matching.Digest = freezePassCheckpoint(encoded), digest
	if err != nil {
		t.Fatal(err)
	}
	if err := s.validateCombatRetirementWork(owner, w, kill); err == nil {
		t.Fatal("accepted unexhausted pass with forged NoMatch")
	}
}
