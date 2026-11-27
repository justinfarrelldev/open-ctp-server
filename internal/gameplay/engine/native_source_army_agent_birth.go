package engine

import (
	"context"
	"fmt"
	"slices"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const nativeSourceSquadBirthVersion = "ctp2-source-startup-squad-v1"
const nativeSourceLiveSquadBirthVersion = "ctp2-source-live-squad-v1"

// Birth data, not a callback reference, work grant or current-roster repair.
// Player::CreateArmy drains CreatedArmy before AddArmy/member insertion during
// world construction, before our captured first-Begin GEV frontier exists.
type NativeSourceSquadBirth struct {
	Callback           *NativeSourceCallbackReference `json:"callback,omitempty"`
	RuinMove           *NativeSourceCallbackReference `json:"ruin_move,omitempty"`
	Version            string                         `json:"version"`
	ArmyID             string                         `json:"army_id"`
	NativeIdentityHash string                         `json:"native_identity_hash"`
	Turn               int                            `json:"turn"`
	Revision           int64                          `json:"revision"`
	Sequence           int64                          `json:"sequence"`
	Used               bool                           `json:"used"`
	Detached           bool                           `json:"detached"`
	Committed          bool                           `json:"committed"`
	Changed            bool                           `json:"changed"`
}

func (p *NativeSourceSquadBirth) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceSquadBirth
	var next plain
	if len(raw) > 8<<10 {
		return fmt.Errorf("source squad birth exceeds bound")
	}
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	if err := validateNativeSourceSquadBirth(NativeSourceSquadBirth(next)); err != nil {
		return err
	}
	*p = NativeSourceSquadBirth(next)
	return nil
}

func validateNativeSourceSquadBirth(b NativeSourceSquadBirth) error {
	if b.Callback != nil {
		ref := b.Callback
		created := b.Version == nativeSourceLiveSquadBirthVersion && ref.EventKind == NativeSourceEventCreatedArmy && ref.Callback == NativeSourceCallbackCreatedArmyAI && ref.MatchCycle == 0
		unloaded := b.Version == nativeUnloadSquadBirthVersion && strategicCargoFrame(*ref) && b.RuinMove == nil
		if (!created && !unloaded) || !physicalBodyToken(b.ArmyID) || !aiHashValid(b.NativeIdentityHash) || b.Turn < 1 || b.Revision < 0 || b.Sequence < 0 || b.Used || b.Detached || b.Committed || !b.Changed || ref.CallbackOrdinal != 1 || ref.PlayerRound < 1 || ref.FrameTurn != b.Turn || ref.NativeIdentityHash != b.NativeIdentityHash || ref.Version != rules.NativeSourceEventsVersion || !aiHashValid(ref.RulesHash) || !aiHashValid(ref.ProgramHash) || !physicalBodyToken(ref.Actor) || ref.EventActor != ref.Actor || ref.SubjectID != "" || ref.FrameStage != NativeSourceStageCallback || ref.FrameGeneration == 0 || ref.EventSerial == 0 || ref.ParticipantInvocation == 0 {
			return ErrNativeSourceFrameUnavailable
		}
		if move := b.RuinMove; move != nil {
			expected := *ref
			expected.EventKind, expected.Callback, expected.CallbackOrdinal = NativeSourceEventMoveUnits, NativeSourceCallbackMoveUnits, 0
			expected.EventSerial, expected.FrameGeneration, expected.SubjectID = move.EventSerial, move.FrameGeneration, move.SubjectID
			if expected != *move || !physicalBodyToken(move.SubjectID) || move.SubjectID == b.ArmyID || move.EventSerial == 0 || move.EventSerial >= ref.EventSerial || move.FrameGeneration == 0 || move.FrameGeneration >= ref.FrameGeneration {
				return ErrNativeSourceFrameUnavailable
			}
		}
		return nil
	}
	if b.RuinMove != nil || b.Version != nativeSourceSquadBirthVersion || !physicalBodyToken(b.ArmyID) || !aiHashValid(b.NativeIdentityHash) || b.Turn != 1 || b.Revision != 0 || b.Sequence != 0 || b.Used || b.Detached || b.Committed || !b.Changed {
		return fmt.Errorf("unsupported source squad birth")
	}
	return nil
}

func registerNativeStartupArmyAgent(state *State, id string, runtime *rules.RuntimeRules) error {
	if runtime.NativeSourceSchedulerVersion != rules.NativeSourceSchedulerVersion || state.NativeSourceTurn == nil || state.NativeSourceTurn.Events != nil {
		return nil // Other/live creation still requires its actual queued callback.
	}
	if state.NativeSourcePreflight || state.Revision != 0 || state.EventSequence != 0 || state.Phase.Turn != 1 || state.AIObservationTrace != nil || state.AIControl == nil || len(state.AIControl.Players) != 0 || state.NativeSourceTurn.Generation != 1 || state.NativeSourceTurn.Stage != NativeSourceStagePlayerBegin || !nativeSourcePlayerScriptsExclude(runtime, "CreatedArmy") {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	army, known := armyByID(state, id)
	if !known || len(army.UnitIDs) != 0 {
		return fmt.Errorf("source CreatedArmy requires actual empty fresh army")
	}
	if err := physicalBirthAtCurrent(*state, army.OwnerID); err != nil {
		return err
	}
	cursor, err := nativeParticipantCursorFor(*state, army.OwnerID, runtime)
	if err != nil || cursor == nil || cursor.SourceRound == nil || *cursor.SourceRound != 0 {
		return ErrNativeSourceFrameUnavailable
	}
	player, known := playerByIDValue(*state, army.OwnerID)
	if !known || player.NativeIndex == nil || state.NativeSourceTurn.Scheduler == nil {
		return ErrNativeSourceFrameUnavailable
	}
	index := *player.NativeIndex
	if index < 0 || index >= len(state.NativeSourceTurn.Scheduler.Slots) {
		return ErrNativeSourceFrameUnavailable
	}
	work := state.NativeSourceTurn.Scheduler.Slots[index].Work
	if work == nil {
		return ErrNativeSourceTurnCallbacksUnavailable // Never restore unknown work.
	}
	program, err := runtime.NativeController.Program()
	if err != nil {
		return err
	}
	for _, goal := range program.Records("Goal") {
		targets, owners := goal.Record.Values("TargetType"), goal.Record.Values("TargetOwner")
		if (slices.Contains(targets, "AttackUnit") || slices.Contains(targets, "SpecialUnit")) && slices.Contains(owners, "Self") {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	for _, birth := range work.SquadBirths {
		if birth.ArmyID == id {
			return fmt.Errorf("source army agent already born")
		}
	}
	// Primary CreatedArmy is empty; POST sees an empty army, so CanSettle is
	// false. AddGoalsForArmy creates exactly one default, executable agent and
	// a changed, uncommitted new squad. Actual class/strength processing is
	// deferred, not inferred here from the member that will be inserted later.
	candidate := cloneNativeSourceTurn(state.NativeSourceTurn)
	work = candidate.Scheduler.Slots[index].Work
	work.NewSquads = append(work.NewSquads, retail.AllocationSquad{ID: id, Agents: []retail.AllocationAgent{{ID: id, Executable: true}}})
	birth := NativeSourceSquadBirth{Version: nativeSourceSquadBirthVersion, ArmyID: id, NativeIdentityHash: cursor.NativeIdentityHash, Turn: 1, Changed: true}
	work.SquadBirths = append(work.SquadBirths, birth)
	// This is the sole archive writer: actual eventless empty-army creation.
	// Missing old history is never recovered from current scheduler work.
	if archive := candidate.Scheduler.Slots[index].InitialSquadBirths; archive != nil {
		archive.Births = append(archive.Births, birth)
	}
	// Blind foreign AttackUnit/SpecialUnit goal creation is deliberately
	// excluded: only a future authorized observation producer may create those
	// goals. Never distribute hidden army identities to all32 foreign slots.
	state.NativeSourceTurn = candidate
	return nil
}

func nativeStartupArmyAgentRegistered(state State, actor, armyID string) bool {
	if state.NativeSourceTurn == nil || state.NativeSourceTurn.Events != nil || armyID == "" || state.NativeSourceTurn.Scheduler == nil {
		return false
	}
	player, known := playerByIDValue(state, actor)
	if !known || player.NativeIndex == nil || *player.NativeIndex < 0 || *player.NativeIndex >= len(state.NativeSourceTurn.Scheduler.Slots) {
		return false
	}
	work := state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex].Work
	if work == nil {
		return false
	}
	for _, birth := range work.SquadBirths {
		if birth.ArmyID == armyID {
			return true
		}
	}
	return false
}

func (v *nativeSchedulerReferenceValidator) validateArmyAgents(work *NativeSourceSchedulerWork) error {
	state, actor, runtime := v.state, v.actor, v.runtime
	// Existing processed squads retain their class receipt while genuine new
	// births wait in the separate source list. Add_New_Squad does not reset
	// m_total_agents or reclassify existing agents (scheduler.cpp934/364).
	deaths, err := v.validateAgentDeaths(work)
	if err != nil {
		return err
	}
	squads := append(append([]retail.AllocationSquad{}, work.Squads...), work.NewSquads...)
	if work.Classes == nil {
		if len(work.Squads) != 0 || work.TotalAgents != 0 {
			return fmt.Errorf("unprocessed source squad has live agents")
		}
	} else {
		if len(work.Classes.Armies) != len(work.Squads) || int64(work.TotalAgents) != int64(len(work.Squads)) {
			return fmt.Errorf("processed source squad class/count mismatch")
		}
		if err := v.validateSquadClassReference(work.Classes.Callback); err != nil {
			return err
		}
	}
	if len(squads) != len(work.SquadBirths) {
		return fmt.Errorf("source squad lost actual birth")
	}
	var cursor *NativeParticipantCursor
	if len(work.SquadBirths) > 0 {
		var err error
		cursor, err = v.readActorCursor()
		if err != nil || cursor == nil {
			return ErrNativeSourceFrameUnavailable
		}
	}
	armies := make(map[string]Army)
	if actor != "" {
		for _, army := range state.Armies {
			if army.OwnerID == actor {
				if _, duplicate := armies[army.ID]; duplicate {
					return fmt.Errorf("duplicate source owned army")
				}
				armies[army.ID] = army
			}
		}
	}
	strengths := map[string]retail.Strength{}
	// A failed contribution can still refresh a cached strength. No subsequent
	// empty allocation is allowed to erase the actual writer. Replay histories
	// in order only when such a retired writer exists.
	retiredCache := false
	for _, record := range work.MatchingHistory {
		old := record.borrow()
		if old == nil {
			return ErrNativeSourceFrameUnavailable
		}
		retiredCache = retiredCache || old.NoMatch || old.Batch != nil
	}
	if retiredCache {
		for _, record := range work.MatchingHistory {
			old := record.borrow()
			var writes []retail.AllocationStrengthWrite
			if old.Human {
				cp, err := decodeNativeSourceHumanMatching(context.Background(), old, nativeSourceMatchingIdentity(state, actor, old.Callback))
				if err != nil {
					return err
				}
				writes = cp.Allocation.StrengthWrites
			} else {
				sched, err := v.matchingSchedule(context.Background(), old)
				if err != nil {
					return err
				}
				writes = sched.StrengthWrites()
			}
			for _, write := range writes {
				strengths[write.AgentID] = write.After
			}
		}
	}
	executable := map[string]bool{}
	if work.Matching != nil {
		var inputSquads []retail.AllocationSquad
		var writes []retail.AllocationStrengthWrite
		if work.Matching.Human {
			if err := v.validateMatchingReference(work.Matching); err != nil {
				return err
			}
			player, known := playerByIDValue(state, actor)
			if !known || player.Controller != ControllerHuman {
				return ErrNativeSourceFrameUnavailable
			}
			cp, err := decodeNativeSourceHumanMatching(context.Background(), work.Matching, nativeSourceMatchingIdentity(state, actor, work.Matching.Callback))
			if err != nil {
				return err
			}
			inputSquads, writes = cp.Input.Squads, cp.Allocation.StrengthWrites
		} else {
			schedule, err := v.matchingSchedule(context.Background(), work.Matching)
			if err != nil {
				return err
			}
			inputSquads, writes = schedule.SquadInputs(), schedule.StrengthWrites()
		}
		// A later human Match consumes the cache from its already replayed
		// Sort input. An agent not bid on this round has no StrengthWrite;
		// the lack of a write does not reset its prior cache to birth zero.
		inherited := nativeSourceMatchingInheritedStrength(work)
		for _, squad := range inputSquads {
			for _, agent := range squad.Agents {
				executable[agent.ID] = agent.Executable
				if inherited {
					strengths[agent.ID] = agent.Strength
				}
			}
		}
		if batch := work.Matching.Batch; batch != nil {
			// A multi-army task remains pending until its last body. Its
			// earlier ordinary movements already consumed those agents.
			for _, offer := range batch.Offers {
				if offer.To != "" {
					executable[offer.ArmyID] = false
				}
			}
		}
		for _, write := range writes {
			strengths[write.AgentID] = write.After
		}
	}
	seen := make(map[string]bool, len(work.SquadBirths))
	for i, birth := range work.SquadBirths {
		if err := validateNativeSourceSquadBirth(birth); err != nil {
			return err
		}
		if birth.Version == nativeUnloadSquadBirthVersion {
			cycles, err := nativeSourceMatchingCycles(runtime)
			if err != nil || birth.Callback.MatchCycle != cycles-1 || birth.Callback.ProgramHash != runtime.NativeController.CatalogHash {
				return ErrNativeSourceFrameUnavailable
			}
		}
		if !nativeSourceRuinSquadBirthHasMove(work, birth) {
			return fmt.Errorf("source ruin squad lost its actual MoveUnits origin")
		}
		if actor == "" || seen[birth.ArmyID] {
			return fmt.Errorf("source squad actor/birth duplicated")
		}
		if birth.Revision > state.Revision || birth.Sequence > state.EventSequence || cursor.NativeIdentityHash != birth.NativeIdentityHash || (birth.Callback == nil && (cursor.Genesis.Turn != birth.Turn || cursor.Genesis.Revision != birth.Revision || cursor.Genesis.Sequence != birth.Sequence)) || (birth.Callback != nil && (birth.Callback.ParticipantInvocation > cursor.Invocation || birth.Callback.PlayerRound > *cursor.SourceRound || birth.Callback.RulesHash != state.Rules.ContentHash || birth.Callback.FrameGeneration > state.NativeSourceTurn.Generation || birth.Callback.EventSerial >= state.NativeSourceTurn.Events.NextSerial || birth.Callback.Actor != actor || birth.Callback.EventActor != actor)) {
			return fmt.Errorf("source squad birth identity rebound")
		}
		army, known := armies[birth.ArmyID]
		squad := squads[i]
		death, dead := deaths[birth.ArmyID]
		if dead && !sameNativeSourceAgentBirth(death.Birth, birth) {
			return fmt.Errorf("source dead agent lost birth identity")
		}
		if (!dead && (!known || army.OwnerID != actor)) || (dead && known) || squad.ID != birth.ArmyID || len(squad.Agents) != 1 {
			return fmt.Errorf("source new squad lost actual owned army")
		}
		agent := squad.Agents[0]
		expectedClass := retail.Class(0)
		processed := i < len(work.Squads)
		if processed {
			input := work.Classes.Armies[i]
			if input.ArmyID != birth.ArmyID {
				return fmt.Errorf("source class input rebound army")
			}
			var err error
			expectedClass, err = nativeSourceRecordedArmyClass(context.Background(), input, runtime)
			if err != nil {
				return err
			}
		}
		expectedExecutable := true
		if value, known := executable[agent.ID]; known {
			expectedExecutable = value
		}
		if work.Matching != nil {
			// Actual Reset_Squad_Execution runs within BeginScheduler BEFORE
			// ProcessGoalChanges. Classes records that callback during the body;
			// LastGoalChanges retains it after later class-only match cycles.
			resets := [2]*NativeSourceCallbackReference{work.LastGoalChanges, nil}
			if work.Classes != nil {
				resets[1] = &work.Classes.Callback
			}
			for _, reset := range resets {
				if reset != nil && reset.EventKind == NativeSourceEventBeginScheduler && reset.Callback == NativeSourceCallbackBeginScheduler && reset.FrameGeneration > work.Matching.Callback.FrameGeneration {
					expectedExecutable = true
				}
			}
		}
		if agent.ID != birth.ArmyID || agent.Class != expectedClass || agent.Strength != strengths[agent.ID] || agent.Executable != expectedExecutable || agent.Dead != dead || agent.NeedsOrders != processed {
			return fmt.Errorf("source agent constructor/class cache changed")
		}
		seen[birth.ArmyID] = true
	}
	for id, d := range deaths {
		if (d.Removed == nil) != seen[id] {
			return fmt.Errorf("source dead agent removed outside actual squad processing")
		}
	}
	if actor != "" {
		for _, army := range armies {
			if !seen[army.ID] && !nativePendingCreatedArmy(state, actor, army.ID) {
				return fmt.Errorf("source army-agent registration unavailable")
			}
		}
		for _, unit := range state.Units {
			if unit.OwnerID == actor && unit.TransportID == "" && !seen[unit.ArmyID] && !nativePendingCreatedArmy(state, actor, unit.ArmyID) {
				return fmt.Errorf("source owned unit lost registered army")
			}
		}
	}
	return nil
}

// A waiting Begin sort does not retroactively change the source of the prior
// Match's cache. Its consumed Sort may now be the last historical link.
func nativeSourceMatchingInheritedStrength(w *NativeSourceSchedulerWork) bool {
	if !w.Matching.Human {
		return w.Sort != nil && w.Sort.Callback.FrameGeneration < w.Matching.Callback.FrameGeneration
	}
	sorted := w.HumanSort
	if sorted != nil && sorted.Callback.FrameGeneration > w.Matching.Callback.FrameGeneration && len(w.HumanSortHistory) > 0 {
		last := w.HumanSortHistory[len(w.HumanSortHistory)-1]
		return last != nil && last.wire != nil && last.wire.generation < w.Matching.Callback.FrameGeneration
	}
	return sorted != nil && sorted.Callback.FrameGeneration < w.Matching.Callback.FrameGeneration
}
