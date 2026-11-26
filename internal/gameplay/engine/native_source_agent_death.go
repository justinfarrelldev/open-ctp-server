package engine

import (
	"fmt"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Actual army-pool retirement, not a census-derived empty scheduler. The agent
// remains in its old squad until real Process_Squad_Changes removes it.
type NativeSourceAgentDeath struct {
	// Combat callbacks belong to the real attacking event actor. These capture
	// the actual army owner's independent clock, including pre-first-Begin round0.
	OwnerRound      *int32                         `json:"owner_round,omitempty"`
	OwnerInvocation *uint64                        `json:"owner_invocation,omitempty"`
	ArmyID          string                         `json:"army_id"`
	UnitID          string                         `json:"unit_id"`
	Callback        NativeSourceCallbackReference  `json:"callback"`
	Birth           NativeSourceSquadBirth         `json:"birth"`
	Removed         *NativeSourceCallbackReference `json:"removed,omitempty"`
}

func (p *NativeSourceAgentDeath) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceAgentDeath
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeSourceAgentDeath(next)
	return nil
}
func validateNativeSourceAgentDeaths(state State, actor string, w *NativeSourceSchedulerWork, r *rules.RuntimeRules) (map[string]NativeSourceAgentDeath, error) {
	return newNativeSchedulerReferenceValidator(state, actor, r).validateAgentDeaths(w)
}

func (v *nativeSchedulerReferenceValidator) validateAgentDeaths(w *NativeSourceSchedulerWork) (map[string]NativeSourceAgentDeath, error) {
	state, actor, r := v.state, v.actor, v.runtime
	if len(w.AgentDeaths) == 0 {
		return nil, nil
	}
	deaths := map[string]NativeSourceAgentDeath{}
	if len(w.AgentDeaths) > maxNativeSourceGoals {
		return nil, ErrNativeSourceFrameUnavailable
	}
	cursor, err := v.readActorCursor()
	if err != nil || cursor == nil || cursor.SourceRound == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	for _, d := range w.AgentDeaths {
		ref := d.Callback
		birth := d.Birth
		if birth.Revision > state.Revision || birth.Sequence > state.EventSequence || (birth.Callback == nil && (cursor.Genesis.Turn != birth.Turn || cursor.Genesis.Revision != birth.Revision || cursor.Genesis.Sequence != birth.Sequence)) || (birth.Callback != nil && (birth.Callback.Actor != actor || birth.Callback.EventActor != actor || birth.Callback.RulesHash != state.Rules.ContentHash || birth.Callback.EventSerial >= ref.EventSerial || birth.Callback.FrameGeneration >= ref.FrameGeneration || birth.Callback.ParticipantInvocation > cursor.Invocation || birth.Callback.PlayerRound > *cursor.SourceRound)) {
			return nil, ErrNativeSourceFrameUnavailable
		}
		if !physicalBodyToken(d.ArmyID) || !physicalBodyToken(d.UnitID) || d.Birth.ArmyID != d.ArmyID || validateNativeSourceSquadBirth(d.Birth) != nil || d.Birth.NativeIdentityHash != cursor.NativeIdentityHash || !nativeSourceAgentDeathReferenceValid(state, actor, d, cursor, r) {
			return nil, ErrNativeSourceFrameUnavailable
		}
		if _, duplicate := deaths[d.ArmyID]; duplicate {
			return nil, fmt.Errorf("duplicate actual source agent death")
		}
		if _, alive := armyByID(&state, d.ArmyID); alive {
			return nil, fmt.Errorf("source dead agent still has live army")
		}
		if _, alive := unitByID(state, d.UnitID); alive && !strategicCargoFrame(ref) {
			return nil, fmt.Errorf("source agent death has live founding member")
		}
		if d.Removed != nil {
			if err := v.validateSquadClassReference(*d.Removed); err != nil || d.Removed.FrameGeneration <= ref.FrameGeneration {
				return nil, ErrNativeSourceFrameUnavailable
			}
		}
		deaths[d.ArmyID] = d
	}
	return deaths, nil
}

func nativeSourceAgentDeathReferenceValid(state State, owner string, d NativeSourceAgentDeath, ownerCursor *NativeParticipantCursor, r *rules.RuntimeRules) bool {
	ref := d.Callback
	subject := d.UnitID
	if ref.Callback == NativeSourceCallbackBeginArmy {
		subject = d.ArmyID
	}
	if (!strategicCargoFrame(ref) && (ref.SubjectID != subject || ref.CallbackOrdinal != 0)) || ref.Version != rules.NativeSourceEventsVersion || ref.RulesHash != state.Rules.ContentHash || ref.ProgramHash != r.NativeController.CatalogHash || ref.FrameStage != NativeSourceStageCallback || ref.FrameTurn < d.Birth.Turn || ref.FrameTurn > state.Phase.Turn || ref.EventSerial == 0 || ref.EventSerial >= state.NativeSourceTurn.Events.NextSerial || ref.FrameGeneration == 0 || ref.FrameGeneration > state.NativeSourceTurn.Generation {
		return false
	}
	eventCursor := ownerCursor
	switch ref.Callback {
	case NativeSourceCallbackMatchResources:
		cycles, err := nativeSourceMatchingCycles(r)
		if err != nil || !strategicCargoFrame(ref) || ref.MatchCycle != cycles-1 || ref.Actor != owner || d.OwnerRound != nil || d.OwnerInvocation != nil {
			return false
		}
	case NativeSourceCallbackBeginArmy:
		if ref.EventKind != NativeSourceEventBeginArmy || ref.Actor != owner || d.OwnerRound != nil || d.OwnerInvocation != nil || ref.MatchCycle != 0 {
			return false
		}
	case NativeSourceCallbackKillFounder:
		if ref.EventKind != NativeSourceEventKillFounder || ref.Actor != owner || d.OwnerRound != nil || d.OwnerInvocation != nil {
			return false
		}
	case NativeSourceCallbackCombatKill:
		if ref.EventKind != NativeSourceEventCombatKill || d.OwnerRound == nil || d.OwnerInvocation == nil || *d.OwnerRound < 0 || *d.OwnerRound > *ownerCursor.SourceRound || *d.OwnerInvocation > ownerCursor.Invocation || (*d.OwnerRound > 0 && *d.OwnerInvocation == 0) {
			return false
		}
		var err error
		eventCursor, err = nativeParticipantCursorFor(state, ref.Actor, r)
		if err != nil || eventCursor == nil || eventCursor.SourceRound == nil {
			return false
		}
	default:
		return false
	}
	return ref.EventActor == ref.Actor && ref.NativeIdentityHash == eventCursor.NativeIdentityHash && ref.PlayerRound >= 1 && ref.PlayerRound <= *eventCursor.SourceRound && ref.ParticipantInvocation > 0 && ref.ParticipantInvocation <= eventCursor.Invocation
}

func nativeSourceFounderAgentRetirement(s *nativeSourceResolutionSession) (func() error, error) {
	ref, err := CurrentNativeSourceCallbackReference(*s.state, s.actor, NativeSourceCallbackKillFounder)
	if err != nil {
		return nil, err
	}
	p := s.state.NativeSourceTurn.Events.Founding
	player, known := playerByIDValue(*s.state, s.actor)
	if !known || player.NativeIndex == nil || p == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	index := *player.NativeIndex
	w := cloneNativeSourceSchedulerWork(s.state.NativeSourceTurn.Scheduler.Slots[index].Work)
	if w == nil || w.Classes == nil {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	if len(w.Matches) != 0 || w.CommittedAgents != 0 {
		// Human Match_Resources(false) commits real agents without executing
		// them. A later independently accepted MANUAL founding may retire that
		// agent too; allocation data does not authorize the physical body.
		humanManual := player.Controller == ControllerHuman && s.purpose == nativeParticipantExecute && s.command != nil && s.command.Type == CommandFoundCity && s.command.ActorPlayerID == s.actor && s.command.ID == p.CommandID && w.Matching != nil && w.Matching.Human
		if humanManual {
			before := w.Matching.Callback
			if before.Actor != ref.Actor || before.PlayerRound != ref.PlayerRound || before.ParticipantInvocation != ref.ParticipantInvocation || before.FrameTurn != ref.FrameTurn || before.EventSerial >= ref.EventSerial || before.FrameGeneration >= ref.FrameGeneration {
				return nil, ErrNativeSourceFrameUnavailable
			}
			if err := validateNativeSourceMatchingWork(*s.state, s.actor, w, s.runtime); err != nil {
				return nil, err
			}
		} else if s.matchedFoundingCommandID() != p.CommandID || w.Matching == nil || w.Matching.Founding == nil || w.Matching.Founding.CommandID != p.CommandID || w.Matching.Founding.ArmyID != p.ArmyID || w.Matching.Founding.Payload != p.Payload || !w.Matching.Founding.OrderConsumed {
			return nil, ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	found := -1
	for i, squad := range w.Squads {
		if squad.ID == p.ArmyID {
			found = i
		}
	}
	if found < 0 || found >= len(w.SquadBirths) || len(w.Squads[found].Agents) != 1 || w.Squads[found].Agents[0].Dead {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	death := NativeSourceAgentDeath{ArmyID: p.ArmyID, UnitID: p.Payload.UnitID, Callback: ref, Birth: w.SquadBirths[found]}
	death.Birth.Callback = copyMapValue(death.Birth.Callback)
	for _, old := range w.AgentDeaths {
		if old.ArmyID == death.ArmyID {
			return nil, ErrNativeSourceFrameUnavailable
		}
	}
	return func() error {
		if _, alive := armyByID(s.state, death.ArmyID); alive {
			return ErrNativeSourceFrameUnavailable
		}
		if _, alive := unitByID(*s.state, death.UnitID); alive {
			return ErrNativeSourceFrameUnavailable
		}
		w.Squads[found].Agents[0].Dead = true
		w.AgentDeaths = append(w.AgentDeaths, death)
		s.state.NativeSourceTurn.Scheduler.Slots[index].Work = w
		return nil
	}, nil
}

func sameNativeSourceAgentBirth(a, b NativeSourceSquadBirth) bool { return reflect.DeepEqual(a, b) }

func (s *nativeSourceResolutionSession) removeNativeSourceDeadSquads(ref NativeSourceCallbackReference, w *NativeSourceSchedulerWork) error {
	deaths, err := validateNativeSourceAgentDeaths(*s.state, s.actor, w, s.runtime)
	if err != nil {
		return err
	}
	if !s.processing {
		return ErrNativeSourceFrameUnavailable
	}
	if err = ValidateNativeSourceCallbackReference(*s.state, ref, ref.Callback, s.actor); err != nil {
		return err
	}
	if len(deaths) == 0 {
		return nil
	}
	return removeNativeSourceDeadSquadsData(w, ref, deaths)
}

// Data transition only, below the live callback check above. A supplied ref is
// recorded as history here; it cannot authorize this transition or a body.
func removeNativeSourceDeadSquadsData(w *NativeSourceSchedulerWork, ref NativeSourceCallbackReference, deaths map[string]NativeSourceAgentDeath) error {
	kept := w.Squads[:0]
	births := make([]NativeSourceSquadBirth, 0, len(w.SquadBirths))
	inputs := []NativeSourceArmyClassInput{}
	for i, squad := range w.Squads {
		if len(squad.Agents) != 1 || i >= len(w.SquadBirths) || w.Classes == nil || i >= len(w.Classes.Armies) {
			return ErrNativeSourceFrameUnavailable
		}
		if squad.Agents[0].Dead {
			d, known := deaths[squad.ID]
			if !known || d.Removed != nil {
				return ErrNativeSourceFrameUnavailable
			}
			for _, plan := range w.Matches {
				if plan.SquadID == squad.ID {
					// The owner checkpoint has already replayed. These bids never
					// committed an agent, so only their plan rows are removed.
					if d.Callback.Callback == NativeSourceCallbackCombatKill && w.Matching != nil && w.Matching.NoMatch && w.CommittedAgents == 0 {
						break
					}
					if w.Matching == nil || w.Matching.Founding == nil || w.Matching.Founding.ArmyID != squad.ID || w.CommittedAgents < 1 {
						return ErrNativeSourceFrameUnavailable
					}
					w.CommittedAgents-- // one CTPAgent, not its unit-count strength
					break
				}
			}
			plans := w.Matches[:0]
			for _, plan := range w.Matches {
				if plan.SquadID != squad.ID {
					plans = append(plans, plan)
				}
			}
			w.Matches = plans
			for j := range w.AgentDeaths {
				if w.AgentDeaths[j].ArmyID == squad.ID {
					copy := ref
					w.AgentDeaths[j].Removed = &copy
				}
			}
			continue
		}
		kept = append(kept, squad)
		births = append(births, w.SquadBirths[i])
		inputs = append(inputs, w.Classes.Armies[i])
	}
	// A CreatedArmy agent can die BEFORE its owner's first Begin. Its genuine
	// new-squad entry is retained dead until this same real squad-change pass.
	newborn := w.NewSquads[:0]
	for i, squad := range w.NewSquads {
		birthIndex := len(w.Squads) + i
		if len(squad.Agents) != 1 || birthIndex >= len(w.SquadBirths) {
			return ErrNativeSourceFrameUnavailable
		}
		if squad.Agents[0].Dead {
			d, known := deaths[squad.ID]
			if !known || d.Removed != nil {
				return ErrNativeSourceFrameUnavailable
			}
			for _, plan := range w.Matches {
				if plan.SquadID == squad.ID {
					return ErrNativeSourceFrameUnavailable
				}
			}
			for j := range w.AgentDeaths {
				if w.AgentDeaths[j].ArmyID == squad.ID {
					copy := ref
					w.AgentDeaths[j].Removed = &copy
				}
			}
			continue
		}
		newborn = append(newborn, squad)
		births = append(births, w.SquadBirths[birthIndex])
	}
	w.NewSquads = newborn
	w.Squads = kept
	w.SquadBirths = births
	if w.Classes != nil {
		w.Classes.Armies = inputs
	}
	w.TotalAgents = int32(len(kept))
	return nil
}
