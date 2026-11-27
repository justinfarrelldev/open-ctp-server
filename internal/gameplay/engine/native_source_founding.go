package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Retained arguments/results of a genuine ordinary Settle body. This record is
// data, not a factory, callback grant, or a way to authorize another command.
type NativeSourceFounding struct {
	Actor         string                         `json:"actor"`
	RulesHash     string                         `json:"rules_hash"`
	CommandID     string                         `json:"command_id"`
	Generation    uint64                         `json:"generation"`
	Turn          int                            `json:"turn"`
	PlayerRound   int32                          `json:"player_round"`
	Payload       FoundCityPayload               `json:"payload"`
	FounderTypeID string                         `json:"founder_type_id"`
	ArmyID        string                         `json:"army_id"`
	TileID        string                         `json:"tile_id"`
	SettleSerial  uint64                         `json:"settle_serial"`
	CreateSerial  uint64                         `json:"create_serial"`
	KillSerial    uint64                         `json:"kill_serial"`
	Created       *NativeSourceCallbackReference `json:"created,omitempty"`
	Killed        bool                           `json:"killed"`
}

func (p *NativeSourceFounding) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceFounding
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeSourceFounding(next)
	return nil
}

func cloneNativeSourceFounding(p *NativeSourceFounding) *NativeSourceFounding {
	if p == nil {
		return nil
	}
	out := *p
	out.Created = copyMapValue(p.Created)
	return &out
}

func queueNativeSourceFounding(ctx context.Context, state *State, actor string, payload FoundCityPayload, r *rules.RuntimeRules, sources *Sources) error {
	if sources == nil || sources.nativeSourceSession == nil || state.NativeSourceTurn.Events.Current != nil {
		return ErrNativeSourceFrameUnavailable
	}
	origin := sources.nativeSourceSession
	if origin.processing || origin.purpose != nativeParticipantExecute || origin.command == nil || origin.actor != actor || origin.command.ActorPlayerID != actor || origin.command.Type != CommandFoundCity || state.NativeSourceTurn.Stage != NativeSourceStagePhysicalResolution || len(state.NativeSourceTurn.Events.Queue) != 0 {
		return ErrNativeSourceFrameUnavailable
	}
	var actual FoundCityPayload
	if err := json.Unmarshal(origin.command.Payload, &actual); err != nil || actual.UnitID != payload.UnitID || actual.CityID != payload.CityID {
		return ErrNativeSourceFrameUnavailable
	}
	if old := state.NativeSourceTurn.Events.Founding; old != nil && !old.Killed {
		return ErrNativeSourceFrameUnavailable
	}
	unit, known := unitByID(*state, payload.UnitID)
	if !known || unit.OwnerID != actor {
		return ErrNativeSourceFrameUnavailable
	}
	cursor, err := nativeParticipantCursorFor(*state, actor, r)
	if err != nil || cursor == nil || cursor.SourceRound == nil {
		return ErrNativeSourceFrameUnavailable
	}
	bound := *origin
	bound.state, bound.runtime, bound.ctx, bound.sources = state, r, ctx, *sources
	if !nativeSourceScriptsExcludeEvent(r, "Settle") || !nativeSourceScriptsExcludeEvent(r, "CreateCity") || !nativeSourceScriptsExcludeEvent(r, "KillUnit") {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	p := &NativeSourceFounding{Actor: actor, RulesHash: state.Rules.ContentHash, CommandID: origin.command.ID, Generation: state.NativeSourceTurn.Generation, Turn: state.Phase.Turn, PlayerRound: *cursor.SourceRound, Payload: payload, FounderTypeID: unit.TypeID, ArmyID: unit.ArmyID, TileID: unit.TileID, SettleSerial: state.NativeSourceTurn.Events.NextSerial}
	state.NativeSourceTurn.Events.Founding = p
	return bound.insert(nativeSourceAfterCurrent, NativeSourceEvent{Kind: NativeSourceEventSettle, Actor: actor, SubjectID: unit.ArmyID})
}

func validateNativeSourceFounding(state State, r *rules.RuntimeRules) error {
	read := participantValidationRead{state: &state, runtime: r}
	return read.validateNativeSourceFounding()
}

func (read *participantValidationRead) validateNativeSourceFounding() error {
	state, r := *read.state, read.runtime
	h := state.NativeSourceTurn
	if h == nil || h.Events == nil {
		return nil
	}
	if h.Events.Founding == nil {
		for _, e := range append(append([]NativeSourceEvent{}, h.Events.Queue...), nativeCurrentEventSlice(h.Events.Current)...) {
			if e.Kind == NativeSourceEventSettle || e.Kind == NativeSourceEventCreateCity || e.Kind == NativeSourceEventKillFounder {
				return ErrNativeSourceFrameUnavailable
			}
		}
		return nil
	}
	p := h.Events.Founding
	if p.RulesHash != state.Rules.ContentHash || !physicalBodyToken(p.CommandID) || !physicalBodyToken(p.Actor) || !physicalBodyToken(p.Payload.UnitID) || !physicalBodyToken(p.Payload.CityID) || !physicalBodyToken(p.TileID) || !physicalBodyToken(p.ArmyID) || p.Generation == 0 || p.Generation > h.Generation || p.Turn < 1 || p.Turn > state.Phase.Turn || p.PlayerRound < 1 || p.SettleSerial == 0 || p.SettleSerial >= h.Events.NextSerial {
		return ErrNativeSourceFrameUnavailable
	}
	if d, known := r.Unit(p.FounderTypeID); !known || d.NativeSettlement == nil || d.SourceIndex < 1 {
		return ErrNativeSourceFrameUnavailable
	}
	if name, err := normalizedCityName(p.Payload.Name); err != nil || name != p.Payload.Name {
		return ErrNativeSourceFrameUnavailable
	}
	cursor, err := read.cursor(p.Actor)
	if err != nil || cursor == nil || cursor.SourceRound == nil || p.PlayerRound > *cursor.SourceRound {
		return ErrNativeSourceFrameUnavailable
	}
	if (p.CreateSerial == 0) != (p.KillSerial == 0) || p.CreateSerial != 0 && (p.KillSerial <= p.SettleSerial || p.CreateSerial <= p.KillSerial || p.CreateSerial >= h.Events.NextSerial) {
		return ErrNativeSourceFrameUnavailable
	}
	if p.Created != nil {
		ref := p.Created
		ordinal, _ := nativeSourceCallbackOrdinal(NativeSourceEventCreateCity, NativeSourceCallbackCreateCityGoals)
		if ref.EventKind != NativeSourceEventCreateCity || ref.Callback != NativeSourceCallbackCreateCityGoals || ref.CallbackOrdinal != ordinal || ref.EventSerial != p.CreateSerial || ref.SubjectID != p.Payload.CityID || ref.Actor != p.Actor || ref.EventActor != p.Actor || ref.RulesHash != p.RulesHash || ref.Version != rules.NativeSourceEventsVersion || ref.FrameStage != NativeSourceStageCallback || ref.FrameTurn != p.Turn || ref.PlayerRound != p.PlayerRound || ref.FrameGeneration <= p.Generation || ref.FrameGeneration > h.Generation || ref.NativeIdentityHash != cursor.NativeIdentityHash || ref.ParticipantInvocation == 0 || ref.ParticipantInvocation > cursor.Invocation || ref.ProgramHash != r.NativeController.CatalogHash {
			return ErrNativeSourceFrameUnavailable
		}
	}
	if p.Killed && p.Created == nil {
		return ErrNativeSourceFrameUnavailable
	}
	pending := map[NativeSourceEventKind]int{}
	for _, e := range append(append([]NativeSourceEvent{}, h.Events.Queue...), nativeCurrentEventSlice(h.Events.Current)...) {
		serial := uint64(0)
		subject := ""
		switch e.Kind {
		case NativeSourceEventSettle:
			serial, subject = p.SettleSerial, p.ArmyID
		case NativeSourceEventCreateCity:
			serial, subject = p.CreateSerial, p.Payload.CityID
		case NativeSourceEventKillFounder:
			serial, subject = p.KillSerial, p.Payload.UnitID
		default:
			continue
		}
		if serial == 0 || e.Serial != serial || e.SubjectID != subject || e.Actor != p.Actor || e.Turn != p.Turn || e.PlayerRound != p.PlayerRound {
			return ErrNativeSourceFrameUnavailable
		}
		pending[e.Kind]++
		if pending[e.Kind] > 1 {
			return ErrNativeSourceFrameUnavailable
		}
		if p.Killed && (h.Events.Current == nil || e.Serial != h.Events.Current.Serial || e.Kind != NativeSourceEventKillFounder) {
			return ErrNativeSourceFrameUnavailable
		}
	}
	if p.CreateSerial == 0 && pending[NativeSourceEventSettle] != 1 || p.CreateSerial != 0 && p.Created == nil && (pending[NativeSourceEventCreateCity] != 1 || pending[NativeSourceEventKillFounder] != 1) || p.Created != nil && !p.Killed && pending[NativeSourceEventKillFounder] != 1 {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}

func nativeSourceFoundingEventInputs(state State, e NativeSourceEvent, r *rules.RuntimeRules) error {
	if err := validateNativeSourceFounding(state, r); err != nil {
		return err
	}
	p := state.NativeSourceTurn.Events.Founding
	if p == nil || e.Actor != p.Actor || e.Turn != p.Turn || e.PlayerRound != p.PlayerRound || p.Killed {
		return ErrNativeSourceFrameUnavailable
	}
	u, known := unitByID(state, p.Payload.UnitID)
	if !known || u.OwnerID != p.Actor || u.TileID != p.TileID || u.ArmyID != p.ArmyID || u.TypeID != p.FounderTypeID {
		return ErrNativeSourceFrameUnavailable
	}
	switch e.Kind {
	case NativeSourceEventSettle:
		if e.Serial != p.SettleSerial || e.SubjectID != p.ArmyID || p.CreateSerial != 0 || p.Created != nil {
			return ErrNativeSourceFrameUnavailable
		}
	case NativeSourceEventCreateCity:
		if e.Serial != p.CreateSerial || e.SubjectID != p.Payload.CityID || p.Created != nil {
			return ErrNativeSourceFrameUnavailable
		}
		if _, exists := cityByID(state, p.Payload.CityID); exists {
			return ErrNativeSourceFrameUnavailable
		}
	case NativeSourceEventKillFounder:
		if e.Serial != p.KillSerial || e.SubjectID != u.ID || p.Created == nil {
			return ErrNativeSourceFrameUnavailable
		}
	default:
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}

func (s *nativeSourceResolutionSession) runNativeSourceFoundingEvent() error {
	trial, check, err := s.ownedCallbackTrial()
	if err != nil {
		return err
	}
	if !s.processing || trial.state.NativeSourceTurn.Events.Current == nil {
		return ErrNativeSourceFrameUnavailable
	}
	e := *trial.state.NativeSourceTurn.Events.Current
	if err = nativeSourceFoundingEventInputs(*trial.state, e, trial.runtime); err != nil {
		return err
	}
	p := trial.state.NativeSourceTurn.Events.Founding
	switch e.Kind {
	case NativeSourceEventSettle:
		if _, err = CurrentNativeSourceCallbackReference(*trial.state, s.actor, NativeSourceCallbackSettle); err != nil {
			return err
		}
		p.KillSerial = trial.state.NativeSourceTurn.Events.NextSerial
		p.CreateSerial = p.KillSerial + 1
		// UnitData::Settle inserts Kill, then Create AFTER_CURRENT: Create runs first.
		if err = trial.insertBatch(nativeSourceAfterCurrent, []NativeSourceEvent{{Kind: NativeSourceEventKillFounder, Actor: s.actor, SubjectID: p.Payload.UnitID}, {Kind: NativeSourceEventCreateCity, Actor: s.actor, SubjectID: p.Payload.CityID}}); err != nil {
			return err
		}
	case NativeSourceEventCreateCity:
		if _, err = CurrentNativeSourceCallbackReference(*trial.state, s.actor, NativeSourceCallbackCreateCity); err != nil {
			return err
		}
		trial.cityCtorID = p.Payload.CityID
		sources := trial.sources
		sources.nativeSourceSession = trial
		err = foundCityWithSourcesContext(trial.ctx, trial.state, s.actor, p.Payload, &sources, trial.runtime)
		trial.cityCtorID = ""
		if err != nil {
			return err
		}
		if err = enterNativeSourceCallback(trial.state, NativeSourceCallbackCreateCityGoals); err != nil {
			return err
		}
		ref, err := CurrentNativeSourceCallbackReference(*trial.state, s.actor, NativeSourceCallbackCreateCityGoals)
		if err != nil {
			return err
		}
		// insertBatch replaces the owned source header. Resolve the actual retained
		// record again; a pointer to the prior header is not the published writer.
		p = trial.state.NativeSourceTurn.Events.Founding
		p.Created = &ref
		if err = trial.appendNativeOwnerCityGoals(ref, p.Payload.CityID); err != nil {
			return err
		}
	case NativeSourceEventKillFounder:
		if _, err = CurrentNativeSourceCallbackReference(*trial.state, s.actor, NativeSourceCallbackKillFounder); err != nil {
			return err
		}
		retireAgent, err := nativeSourceFounderAgentRetirement(trial)
		if err != nil {
			return err
		}
		retireVision, err := nativeSourceFounderVisionRetirement(trial)
		if err != nil {
			return err
		}
		if err = removeUnitAndCargoContext(trial.ctx, trial.state, p.Payload.UnitID, NativeUnitDeathSettle, "", trial.runtime); err != nil {
			return err
		}
		if err = retireVision(); err != nil {
			return err
		}
		if err = retireAgent(); err != nil {
			return err
		}
		trial.state.NativeSourceTurn.Events.Founding.Killed = true
	}
	if err = trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err = check(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}

func nativeOwnerCityGoalDefinition(program *rules.OriginalAIProgram, id string) (rules.OriginalAIRecordView, bool) {
	row, known := program.RecordView("Goal", id)
	if !known {
		return row, false
	}
	self := false
	for _, owner := range row.Values("TargetOwner") {
		self = self || owner == "Self"
	}
	target := false
	for _, kind := range row.Values("TargetType") {
		target = target || kind == "City" || kind == "TradeRoute" || kind == "Improvement"
	}
	return row, self && target
}

func (s *nativeSourceResolutionSession) appendNativeOwnerCityGoals(ref NativeSourceCallbackReference, cityID string) error {
	if !s.processing || s.cityCtorID != "" {
		return ErrNativeSourceFrameUnavailable
	}
	if err := ValidateNativeSourceCallbackReference(*s.state, ref, NativeSourceCallbackCreateCityGoals, s.actor); err != nil {
		return err
	}
	city, known := cityByID(*s.state, cityID)
	if !known || city.OwnerID != s.actor || ref.SubjectID != cityID {
		return ErrNativeSourceFrameUnavailable
	}
	tile, known := tileByID(*s.state, city.TileID)
	if !known {
		return ErrNativeSourceFrameUnavailable
	}
	player, _ := playerByIDValue(*s.state, s.actor)
	if player.NativeIndex == nil {
		return ErrNativeSourceFrameUnavailable
	}
	program, err := s.runtime.NativeController.Program()
	if err != nil {
		return err
	}
	slot := &s.state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex]
	for _, row := range program.Records("Goal") {
		if _, eligible := nativeOwnerCityGoalDefinition(program, row.Record.ID); !eligible {
			continue
		}
		for _, group := range [][]NativeSourceGoal{slot.Goals, slot.NewGoals} {
			for _, goal := range group {
				if goal.TargetCityID == cityID && goal.TypeID == row.Record.ID {
					return fmt.Errorf("duplicate source owner city goal")
				}
			}
		}
		registry := s.state.NativeSourceTurn.Scheduler
		if registry.NextGoalSequence == math.MaxUint64 || len(slot.Goals)+len(slot.NewGoals) >= maxNativeSourceGoals {
			return ErrNativeSourceFrameUnavailable
		}
		slot.NewGoals = append(slot.NewGoals, NativeSourceGoal{Sequence: registry.NextGoalSequence, TypeID: row.Record.ID, TypeIndex: row.Ordinal, X: tile.X, Y: tile.Y, TargetCityID: cityID, Created: ref})
		registry.NextGoalSequence++
	}
	return nil
}

// The constructor capability is private to the actual currently executing
// CreateCity PRIMARY, not processing=true or a shaped persisted receipt alone.
func nativeSourceCityCtorBound(state *State, actor, cityID string, r *rules.RuntimeRules, sources *Sources) bool {
	if state == nil || r == nil || sources == nil || sources.nativeSourceSession == nil {
		return false
	}
	s := sources.nativeSourceSession
	if s.state != state || !s.processing || s.cityCtorID != cityID || s.actor != actor || s.runtime != r || state.NativeSourceTurn == nil || state.NativeSourceTurn.Events == nil || state.NativeSourcePreflight {
		return false
	}
	e := state.NativeSourceTurn.Events.Current
	p := state.NativeSourceTurn.Events.Founding
	return p != nil && p.Created == nil && !p.Killed && p.Actor == actor && p.Payload.CityID == cityID && p.RulesHash == r.ContentHash && e != nil && e.Kind == NativeSourceEventCreateCity && e.Callback == NativeSourceCallbackCreateCity && e.Actor == actor && e.SubjectID == cityID && e.Serial == p.CreateSerial && e.PlayerRound == p.PlayerRound && e.Turn == p.Turn
}
