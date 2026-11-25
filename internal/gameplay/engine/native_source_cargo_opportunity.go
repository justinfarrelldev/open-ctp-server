package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const nativeUnloadSquadBirthVersion = "ctp2-opportunity-unload-squad-v1"

// Only the singleton army is retired here, never its member. Leave the dead agent
// in its processed squad until the ordinary Process_Squad_Changes pass.
func retireIdleSingletonAgent(w *NativeSourceSchedulerWork, army, unit string, ref NativeSourceCallbackReference) error {
	if w == nil || (w.Matching != nil && !w.Matching.NoMatch) || w.CommittedAgents != 0 || len(w.Matches) != 0 {
		return ErrNativeSourceFrameUnavailable
	}
	for i := range w.Squads {
		squad := &w.Squads[i]
		if squad.ID != army {
			continue
		}
		if len(squad.Agents) != 1 || squad.Agents[0].ID != army || squad.Agents[0].Dead || i >= len(w.SquadBirths) || w.SquadBirths[i].ArmyID != army {
			return ErrNativeSourceFrameUnavailable
		}
		squad.Agents[0].Dead = true
		w.AgentDeaths = append(w.AgentDeaths, NativeSourceAgentDeath{ArmyID: army, UnitID: unit, Birth: w.SquadBirths[i], Callback: ref})
		return nil
	}
	return ErrNativeSourceFrameUnavailable
}

// The ordinary cargo kernel owns all movement, fuel, group membership and
// physical roster writes. Reconcile just its actual singleton transition.
func applyStrategicCargoOpportunity(s *State, c Command, r *rules.RuntimeRules, sources Sources) (string, error) {
	a := sources.nativeParticipantProgress
	o := a.strategicOpportunity
	ref := *a.origin.scope.SourceCallback
	p, _ := playerByIDValue(*s, c.ActorPlayerID)
	index := *p.NativeIndex
	before, ok := unitByID(*s, o.UnitID)
	if !ok {
		return "", ErrNativeSourceFrameUnavailable
	}
	armyID := before.ArmyID
	work := cloneNativeSourceSchedulerWork(s.NativeSourceTurn.Scheduler.Slots[index].Work)
	if work == nil {
		return "", ErrNativeSourceFrameUnavailable
	}
	event, err := applyUnitCommandContext(sources.context, s, c, r)
	if err != nil {
		return "", err
	}
	if !o.applied(*s, event) {
		return "", ErrNativeSourceFrameUnavailable
	}
	switch o.Kind {
	case CommandEmbark:
		work.Coastal = cloneNativeSourceCoastalMission(a.coastalMission)
		if _, alive := armyByID(s, armyID); alive || armyID == "" {
			return "", ErrNativeSourceFrameUnavailable
		}
		if err := retireIdleSingletonAgent(work, armyID, o.UnitID, ref); err != nil {
			return "", err
		}
	case CommandDisembark:
		work.Coastal = nil
		u, _ := unitByID(*s, o.UnitID)
		army, exists := armyByID(s, u.ArmyID)
		if armyID != "" || !exists || !nativeSingletonMember(*u, army) || army.NativeOrders != nil || s.AIObservationTrace == nil || s.AIObservationTrace.nativeArmyMints[nativeArmyMintKey{u.ID, "unit-independent"}] != 1 {
			return "", ErrNativeSourceFrameUnavailable
		}
		army.NativeOrders = &NativeArmyOrders{Version: nativeArmyOrdersVersion, Empty: true}
		work.NewSquads = append(work.NewSquads, retail.AllocationSquad{ID: army.ID, Agents: []retail.AllocationAgent{{ID: army.ID, Executable: true}}})
		work.SquadBirths = append(work.SquadBirths, NativeSourceSquadBirth{Version: nativeUnloadSquadBirthVersion, ArmyID: army.ID, NativeIdentityHash: ref.NativeIdentityHash, Turn: ref.FrameTurn, Revision: s.Revision, Sequence: s.EventSequence, Changed: true, Callback: &ref})
	default:
		return "", ErrNativeSourceFrameUnavailable
	}
	s.NativeSourceTurn.Scheduler.Slots[index].Work = work
	return event, nil
}

func strategicCargoFrame(ref NativeSourceCallbackReference) bool {
	return ref.EventKind == NativeSourceEventProcessMatches && ref.Callback == NativeSourceCallbackMatchResources && ref.SubjectID == "" && ref.CallbackOrdinal == 1 && (ref.MatchCycle == 5 || ref.MatchCycle == 7)
}
