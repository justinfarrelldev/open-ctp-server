package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const (
	NativeSourceEventBattle                   NativeSourceEventKind    = "battle"
	NativeSourceEventStartCombat              NativeSourceEventKind    = "start-combat"
	NativeSourceEventRunCombat                NativeSourceEventKind    = "run-combat"
	NativeSourceEventCombatKill               NativeSourceEventKind    = "combat-kill-unit"
	NativeSourceEventBattleAftermath          NativeSourceEventKind    = "battle-aftermath"
	NativeSourceEventVictoryMove              NativeSourceEventKind    = "victory-move-order"
	NativeSourceEventCombatMoveArmy           NativeSourceEventKind    = "combat-move-army"
	NativeSourceEventCombatMoveUnits          NativeSourceEventKind    = "combat-move-units"
	NativeSourceCallbackBattle                NativeSourceCallbackKind = "battle"
	NativeSourceCallbackStartCombat           NativeSourceCallbackKind = "start-combat"
	NativeSourceCallbackRunCombat             NativeSourceCallbackKind = "run-combat"
	NativeSourceCallbackCombatKill            NativeSourceCallbackKind = "combat-kill-unit"
	NativeSourceCallbackBattleAftermathRegard NativeSourceCallbackKind = "battle-aftermath-regard"
	NativeSourceCallbackBattleAftermath       NativeSourceCallbackKind = "battle-aftermath"
	NativeSourceCallbackVictoryMove           NativeSourceCallbackKind = "victory-move-order"
	NativeSourceCallbackCombatMoveArmy        NativeSourceCallbackKind = "combat-move-army"
	NativeSourceCallbackCombatMoveUnits       NativeSourceCallbackKind = "combat-move-units"
	NativeSourceCallbackCombatCheckOrders     NativeSourceCallbackKind = "combat-check-orders"
)

// Audit data, never an execution seal. A decoded pending record cannot recreate
// the private accepted-command execution or its owned tactical field.
type NativeSourceCellCombat struct {
	CommandID  string                          `json:"command_id"`
	Actor      string                          `json:"actor"`
	Defender   string                          `json:"defender"`
	ArmyID     string                          `json:"army_id"`
	TileID     string                          `json:"tile_id"`
	RulesHash  string                          `json:"rules_hash"`
	Generation uint64                          `json:"generation"`
	Stage      string                          `json:"stage"`
	Steps      []NativeSourceCallbackReference `json:"steps"`
	Rounds     int                             `json:"rounds"`
	Overrun    bool                            `json:"overrun"`
}

func (p *NativeSourceCellCombat) UnmarshalJSON(raw []byte) error {
	var next NativeSourceCellCombat
	if err := decodePhysicalOrderObject(raw, map[string]any{"command_id": &next.CommandID, "actor": &next.Actor, "defender": &next.Defender, "army_id": &next.ArmyID, "tile_id": &next.TileID, "rules_hash": &next.RulesHash, "generation": &next.Generation, "stage": &next.Stage, "steps": &next.Steps, "rounds": &next.Rounds, "overrun": &next.Overrun}); err != nil {
		return err
	}
	*p = next
	return nil
}
func cloneNativeSourceCellCombat(p *NativeSourceCellCombat) *NativeSourceCellCombat {
	if p == nil {
		return nil
	}
	next := *p
	next.Steps = append([]NativeSourceCallbackReference{}, p.Steps...)
	return &next
}
func nativeCombatPendingCount(p *NativeSourceCellCombat) int32 {
	if p != nil && (p.Stage == "start" || p.Stage == "running" || p.Stage == "victory") {
		return 1
	}
	return 0
}

// A real accepted combat body owns its order transitions; don't conservatively
// erase all of this actor's prior queues before that private producer runs.
// This exemption is not callback/body permission and is never read from JSON.
func nativeSourceCellCombatOwnsOrders(command Command, r *rules.RuntimeRules, sources Sources) bool {
	s := sources.nativeSourceSession
	if r == nil || r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || s == nil || s.command == nil || s.purpose != nativeParticipantExecute || command.Type != CommandCombat || s.command.Type != command.Type || s.command.ID != command.ID || s.command.ActorPlayerID != command.ActorPlayerID || !bytes.Equal(s.command.Payload, command.Payload) {
		return false
	}
	var p combatPayload
	return json.Unmarshal(command.Payload, &p) == nil && p.Version == CellCombatVersion
}

// Shared read-only admission for quote/body. It grants no source execution.
func nativeCellCombatBodyInputs(state State, target *preparedArmyCombatTarget, r *rules.RuntimeRules) error {
	if r == nil || r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion {
		return nil
	}
	if target == nil || target.attackers == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	actor, known := playerByIDValue(state, target.attackers.OwnerID)
	if !known || actor.Controller != ControllerHuman {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	return nativeFieldCombatBodyInputs(state, target, r)
}

func nativeFieldCombatTypeEligible(d rules.RuntimeUnitDefinition) bool {
	return d.MaxFuel == 0 && d.TransportCapacity == 0 && !slices.ContainsFunc(d.Effects, func(e rules.RuntimeStarterEffect) bool { return e.Kind == EffectSingleUse })
}

func nativeFieldCombatBodyInputs(state State, target *preparedArmyCombatTarget, r *rules.RuntimeRules) error {
	if state.NativeSourceTurn == nil || state.NativeSourceTurn.Events == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if _, city := cityByTile(state, target.tileID); city {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	tile, known := tileByID(state, target.tileID)
	if !known || tile.Ruin != nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	// Local contact and movement are the only overlay-sensitive branches
	// here. An unseen facility elsewhere cannot suppress an offer.
	for _, o := range state.Overlays {
		if o.TileID == target.tileID && !nativeSourceSimpleWork(o, r) {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	actor, known := playerByIDValue(state, target.attackers.OwnerID)
	foe, other := playerByIDValue(state, target.defenderOwner)
	if !known || !other || actor.NativeIndex == nil || foe.NativeIndex == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if *actor.NativeIndex != 0 && *foe.NativeIndex != 0 {
		if err := nativeFieldBattleNormalWar(state, actor.ID, foe.ID, r); err != nil {
			return err
		}
	}
	for _, side := range [][]*Unit{target.attackerUnits, target.defenderUnits} {
		for _, u := range side {
			d, known := r.Unit(u.TypeID)
			if !known || !nativeFieldCombatTypeEligible(d) || hasEffect(u.Effects, EffectSingleUse) {
				return ErrNativeSourceTurnCallbacksUnavailable
			}
		}
	}
	if state.NativeSourceTurn.Events.LegacyTriggerLinkVersion != NativeLegacySlicLinkVersion {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	for _, event := range []string{"Battle", "StartCombat", "RunCombat", "KillUnit", "BattleAftermath", "VictoryMoveOrder", "MoveArmy", "MoveUnits"} {
		if !nativeSourceScriptsExcludeEvent(r, event) {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	return nil
}

func nativeCombatCallback(event NativeSourceEventKind) NativeSourceCallbackKind {
	switch event {
	case NativeSourceEventBattle:
		return NativeSourceCallbackBattle
	case NativeSourceEventStartCombat:
		return NativeSourceCallbackStartCombat
	case NativeSourceEventRunCombat:
		return NativeSourceCallbackRunCombat
	case NativeSourceEventCombatKill:
		return NativeSourceCallbackCombatKill
	case NativeSourceEventBattleAftermath:
		return NativeSourceCallbackBattleAftermathRegard
	case NativeSourceEventVictoryMove:
		return NativeSourceCallbackVictoryMove
	case NativeSourceEventCombatMoveArmy:
		return NativeSourceCallbackCombatMoveArmy
	case NativeSourceEventCombatMoveUnits:
		return NativeSourceCallbackCombatMoveUnits
	}
	return ""
}
func validateNativeSourceCellCombat(state State, r *rules.RuntimeRules) error {
	p := state.NativeSourceTurn.Events.Combat
	if p == nil {
		return nil
	}
	if !physicalBodyToken(p.CommandID) || !physicalBodyToken(p.ArmyID) || !physicalBodyToken(p.TileID) || p.RulesHash != state.Rules.ContentHash || p.Generation == 0 || p.Generation > state.NativeSourceTurn.Generation || p.Steps == nil || len(p.Steps) > MaxNativeSourceEvents {
		return ErrNativeSourceFrameUnavailable
	}
	actor, ok := playerByIDValue(state, p.Actor)
	defender, other := playerByIDValue(state, p.Defender)
	if !ok || !other || actor.NativeIndex == nil || defender.NativeIndex == nil || p.Actor == p.Defender {
		return ErrNativeSourceFrameUnavailable
	}
	switch p.Stage {
	case "battle", "start", "running", "killing", "aftermath", "victory", "move-army", "move-units", "check-orders", "complete":
	default:
		return ErrNativeSourceFrameUnavailable
	}
	nation := nationForID(&state, actor.NationID)
	if nation == nil || nation.NativeParticipant == nil || nation.NativeParticipant.SourceRound == nil {
		return ErrNativeSourceFrameUnavailable
	}
	cursor := nation.NativeParticipant
	if p.Rounds < 0 || p.Rounds > MaxNativeSourceEvents {
		return ErrNativeSourceFrameUnavailable
	}
	var generation uint64 = p.Generation
	var previous NativeSourceCallbackReference
	rounds := 0
	seen := map[uint64]bool{}
	for index, ref := range p.Steps {
		ordinal, known := nativeSourceCallbackOrdinal(ref.EventKind, ref.Callback)
		if !known || ordinal != ref.CallbackOrdinal || nativeCombatCallback(ref.EventKind) == "" || ref.Actor != p.Actor || ref.EventActor != p.Actor || ref.RulesHash != p.RulesHash || ref.Version != rules.NativeSourceEventsVersion || ref.ProgramHash != r.NativeController.CatalogHash || ref.FrameStage != NativeSourceStageCallback || ref.FrameGeneration <= generation || ref.FrameGeneration > state.NativeSourceTurn.Generation || ref.EventSerial == 0 || ref.EventSerial >= state.NativeSourceTurn.Events.NextSerial {
			return ErrNativeSourceFrameUnavailable
		}
		if ref.NativeIdentityHash != cursor.NativeIdentityHash || ref.PlayerRound < 1 || ref.PlayerRound > *cursor.SourceRound || ref.ParticipantInvocation == 0 || ref.ParticipantInvocation > cursor.Invocation || ref.FrameTurn < 1 || ref.FrameTurn > state.Phase.Turn {
			return ErrNativeSourceFrameUnavailable
		}
		if index > 0 && (ref.PlayerRound != previous.PlayerRound || ref.ParticipantInvocation != previous.ParticipantInvocation || ref.FrameTurn != previous.FrameTurn) {
			return ErrNativeSourceFrameUnavailable
		}
		if ref.EventKind != NativeSourceEventCombatKill && ref.SubjectID != p.ArmyID || ref.EventKind == NativeSourceEventCombatKill && !physicalBodyToken(ref.SubjectID) {
			return ErrNativeSourceFrameUnavailable
		}
		if seen[ref.EventSerial] && !(ref.Callback == NativeSourceCallbackBattleAftermath && previous.Callback == NativeSourceCallbackBattleAftermathRegard && previous.EventSerial == ref.EventSerial) && !(ref.Callback == NativeSourceCallbackCombatCheckOrders && previous.Callback == NativeSourceCallbackCombatMoveUnits && previous.EventSerial == ref.EventSerial) {
			return ErrNativeSourceFrameUnavailable
		}
		switch ref.Callback {
		case NativeSourceCallbackBattle:
			if index != 0 {
				return ErrNativeSourceFrameUnavailable
			}
		case NativeSourceCallbackStartCombat:
			if p.Overrun {
				return ErrNativeSourceFrameUnavailable
			}
			if previous.Callback != NativeSourceCallbackBattle {
				return ErrNativeSourceFrameUnavailable
			}
		case NativeSourceCallbackRunCombat:
			if p.Overrun {
				return ErrNativeSourceFrameUnavailable
			}
			if previous.Callback != NativeSourceCallbackStartCombat && previous.Callback != NativeSourceCallbackRunCombat {
				return ErrNativeSourceFrameUnavailable
			}
			rounds++
		case NativeSourceCallbackCombatKill, NativeSourceCallbackBattleAftermathRegard:
			if previous.Callback != NativeSourceCallbackRunCombat && previous.Callback != NativeSourceCallbackCombatKill && !(p.Overrun && previous.Callback == NativeSourceCallbackBattle) {
				return ErrNativeSourceFrameUnavailable
			}
		case NativeSourceCallbackBattleAftermath:
			if previous.Callback != NativeSourceCallbackBattleAftermathRegard {
				return ErrNativeSourceFrameUnavailable
			}
		case NativeSourceCallbackVictoryMove:
			if previous.Callback != NativeSourceCallbackBattleAftermath {
				return ErrNativeSourceFrameUnavailable
			}
		case NativeSourceCallbackCombatMoveArmy:
			if previous.Callback != NativeSourceCallbackVictoryMove {
				return ErrNativeSourceFrameUnavailable
			}
		case NativeSourceCallbackCombatMoveUnits:
			if previous.Callback != NativeSourceCallbackCombatMoveArmy {
				return ErrNativeSourceFrameUnavailable
			}
		case NativeSourceCallbackCombatCheckOrders:
			if previous.Callback != NativeSourceCallbackCombatMoveUnits || previous.EventSerial != ref.EventSerial {
				return ErrNativeSourceFrameUnavailable
			}
		default:
			return ErrNativeSourceFrameUnavailable
		}
		seen[ref.EventSerial] = true
		generation, previous = ref.FrameGeneration, ref
	}
	if rounds != p.Rounds {
		return ErrNativeSourceFrameUnavailable
	}
	switch p.Stage {
	case "battle":
		if len(p.Steps) != 0 {
			return ErrNativeSourceFrameUnavailable
		}
	case "start":
		if previous.Callback != NativeSourceCallbackBattle {
			return ErrNativeSourceFrameUnavailable
		}
	case "running":
		if previous.Callback != NativeSourceCallbackStartCombat && previous.Callback != NativeSourceCallbackRunCombat {
			return ErrNativeSourceFrameUnavailable
		}
	case "killing":
		if previous.Callback != NativeSourceCallbackRunCombat && previous.Callback != NativeSourceCallbackCombatKill && !(p.Overrun && previous.Callback == NativeSourceCallbackBattle) {
			return ErrNativeSourceFrameUnavailable
		}
	case "aftermath":
		if previous.Callback != NativeSourceCallbackBattleAftermathRegard {
			return ErrNativeSourceFrameUnavailable
		}
	case "victory":
		if previous.Callback != NativeSourceCallbackBattleAftermath {
			return ErrNativeSourceFrameUnavailable
		}
	case "move-army":
		if previous.Callback != NativeSourceCallbackVictoryMove {
			return ErrNativeSourceFrameUnavailable
		}
	case "move-units":
		if previous.Callback != NativeSourceCallbackCombatMoveArmy {
			return ErrNativeSourceFrameUnavailable
		}
	case "check-orders":
		if previous.Callback != NativeSourceCallbackCombatMoveUnits {
			return ErrNativeSourceFrameUnavailable
		}
	case "complete":
		if previous.Callback != NativeSourceCallbackBattleAftermath && previous.Callback != NativeSourceCallbackCombatCheckOrders {
			return ErrNativeSourceFrameUnavailable
		}
	}
	pending := false
	for _, event := range state.NativeSourceTurn.Events.Queue {
		if nativeCombatCallback(event.Kind) != "" {
			if p.Stage == "complete" {
				return ErrNativeSourceFrameUnavailable
			}
			pending = true
		}
	}
	if current := state.NativeSourceTurn.Events.Current; current != nil && nativeCombatCallback(current.Kind) != "" {
		pending = true
	}
	if p.Stage != "complete" && !pending {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}

type nativeCellCombatExecution struct {
	command Command
	payload combatPayload
	body    *cellCombatExecution
	result  *CombatResult
	raw     json.RawMessage
}

// Actual public human body -> Battle GEV. There is no manufactured processing
// flag: insert runs the SAME source dispatcher, which owns current callbacks.
func runNativeSourceCellCombat(ctx context.Context, state *State, command Command, p combatPayload, sources Sources, r *rules.RuntimeRules) (*CombatResult, json.RawMessage, error) {
	if state == nil || r == nil || ctx == nil {
		return nil, nil, ErrNativeSourceFrameUnavailable
	}
	origin := sources.nativeSourceSession
	if origin == nil || origin.command == nil || origin.processing || origin.purpose != nativeParticipantExecute || origin.command.Type != CommandCombat || command.Type != CommandCombat || origin.command.ID != command.ID || origin.command.ActorPlayerID != command.ActorPlayerID || state.NativeSourceTurn == nil || state.NativeSourceTurn.Stage != NativeSourceStagePhysicalResolution {
		return nil, nil, ErrNativeSourceFrameUnavailable
	}
	var sealed combatPayload
	if err := json.Unmarshal(origin.command.Payload, &sealed); err != nil || sealed != p {
		return nil, nil, ErrNativeSourceFrameUnavailable
	}
	h := state.NativeSourceTurn
	if h.Events == nil {
		return nil, nil, ErrNativeSourceFrameUnavailable
	}
	if h.Events.Current != nil || len(h.Events.Queue) != 0 || h.Events.SelectedActor != command.ActorPlayerID || h.Director == nil || h.Director.GameActions == nil || h.Director.GameActions.Count != 0 || h.Director.GameActions.EndTurnRequested {
		return nil, nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	target, err := prepareCellCombatTarget(state, command, p, r)
	if err != nil {
		return nil, nil, err
	}
	if err := nativeCellCombatBodyInputs(*state, target, r); err != nil {
		return nil, nil, err
	}
	if h.Events.Combat != nil && h.Events.Combat.Stage != "complete" {
		return nil, nil, ErrNativeSourceFrameUnavailable
	}
	bound := *origin
	bound.state, bound.runtime, bound.ctx, bound.sources = state, r, ctx, sources
	ownedCommand := command
	ownedCommand.Payload = append(json.RawMessage(nil), command.Payload...)
	bound.combat = &nativeCellCombatExecution{command: ownedCommand, payload: p}
	if err := enterNativeSourceFrameContext(ctx, state, NativeSourceStageDispatch, command.ActorPlayerID, r); err != nil {
		return nil, nil, err
	}
	state.NativeSourceTurn = cloneNativeSourceTurn(state.NativeSourceTurn)
	state.NativeSourceTurn.Events.Combat = &NativeSourceCellCombat{CommandID: command.ID, Actor: command.ActorPlayerID, Defender: target.defenderOwner, ArmyID: target.attackers.ID, TileID: p.TargetTileID, RulesHash: state.Rules.ContentHash, Generation: h.Generation, Stage: "battle", Steps: []NativeSourceCallbackReference{}, Overrun: cellCombatDefendersCanBeOverrun(target.defenderUnits, r)}
	if err := bound.insert(nativeSourceAfterCurrent, NativeSourceEvent{Kind: NativeSourceEventBattle, Actor: command.ActorPlayerID, SubjectID: target.attackers.ID}); err != nil {
		return nil, nil, err
	}
	if bound.combat.result == nil || bound.combat.raw == nil || state.NativeSourceTurn.Events.Combat.Stage != "complete" {
		return nil, nil, ErrNativeSourceFrameUnavailable
	}
	return bound.combat.result, bound.combat.raw, nil
}

func (s *nativeSourceResolutionSession) nativeCombatEventInputs(event NativeSourceEvent) error {
	if s == nil || s.combat == nil || s.command == nil || s.command.Type != CommandCombat || s.combat.command.ID != s.command.ID || s.actor != s.combat.command.ActorPlayerID {
		return ErrNativeSourceFrameUnavailable
	}
	p := s.state.NativeSourceTurn.Events.Combat
	if p == nil || p.CommandID != s.command.ID || p.Actor != s.actor || event.Actor != s.actor || p.Stage == "complete" {
		return ErrNativeSourceFrameUnavailable
	}
	if event.Kind != NativeSourceEventCombatKill && event.SubjectID != p.ArmyID {
		return ErrNativeSourceFrameUnavailable
	}
	switch event.Kind {
	case NativeSourceEventBattle:
		if p.Stage != "battle" {
			return ErrNativeSourceFrameUnavailable
		}
	case NativeSourceEventStartCombat:
		if p.Stage != "start" || s.combat.body == nil {
			return ErrNativeSourceFrameUnavailable
		}
	case NativeSourceEventRunCombat:
		if p.Stage != "running" || s.combat.body == nil || s.combat.body.battle.done() {
			return ErrNativeSourceFrameUnavailable
		}
	case NativeSourceEventCombatKill:
		if p.Stage != "killing" || s.combat.body == nil {
			return ErrNativeSourceFrameUnavailable
		}
		found := false
		for _, id := range s.combat.body.battle.dead {
			found = found || id == event.SubjectID
		}
		if !found {
			return ErrNativeSourceFrameUnavailable
		}
	case NativeSourceEventBattleAftermath:
		if p.Stage != "killing" && p.Stage != "aftermath" {
			return ErrNativeSourceFrameUnavailable
		}
	case NativeSourceEventVictoryMove, NativeSourceEventCombatMoveArmy, NativeSourceEventCombatMoveUnits:
		stage := "victory"
		if event.Kind == NativeSourceEventCombatMoveArmy {
			stage = "move-army"
		}
		if event.Kind == NativeSourceEventCombatMoveUnits {
			stage = "move-units"
			if event.Callback == NativeSourceCallbackCombatCheckOrders {
				stage = "check-orders"
			}
		}
		if p.Stage != stage || s.combat.result == nil || s.combat.result.Outcome != CombatOutcomeAttackerWon {
			return ErrNativeSourceFrameUnavailable
		}
	default:
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}

func nativeCombatArmyAtTile(state State, army Army, tile string) bool {
	if len(army.UnitIDs) == 0 {
		return false
	}
	for _, id := range army.UnitIDs {
		unit, alive := unitByID(state, id)
		if !alive || unit.TileID != tile {
			return false
		}
	}
	return true
}

func (s *nativeSourceResolutionSession) runNativeCombatEvent() error {
	trial, unchanged, err := s.ownedCallbackTrial()
	if err != nil {
		return err
	}
	if !trial.processing {
		return ErrNativeSourceFrameUnavailable
	}
	event := trial.state.NativeSourceTurn.Events.Current
	if event == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if err = trial.nativeCombatEventInputs(*event); err != nil {
		return err
	}
	ref, err := CurrentNativeSourceCallbackReference(*trial.state, trial.actor, event.Callback)
	if err != nil {
		return err
	}
	if err = ValidateNativeSourceCallbackReference(*trial.state, ref, event.Callback, trial.actor); err != nil {
		return err
	}
	record := trial.state.NativeSourceTurn.Events.Combat
	private := trial.combat
	if private.body != nil {
		private.body.ctx = trial.ctx
	}
	actions := trial.state.NativeSourceTurn.Director.GameActions
	// World callbacks may replace roots. Record only the executed result, and
	// always re-read its live owner instead of writing pre-callback pointers.
	publishStep := func(stage string) {
		record = trial.state.NativeSourceTurn.Events.Combat
		actions = trial.state.NativeSourceTurn.Director.GameActions
		record.Steps = append(record.Steps, ref)
		record.Stage = stage
	}
	queue := func(kind NativeSourceEventKind) error {
		return trial.insert(nativeSourceAfterCurrent, NativeSourceEvent{Kind: kind, Actor: trial.actor, SubjectID: record.ArmyID})
	}
	finish := true
	switch event.Callback {
	case NativeSourceCallbackBattle:
		if trial.strategicComplete {
			army, alive := armyByID(trial.state, record.ArmyID)
			if !alive || army.NativeBegin == nil || army.NativeBegin.ExecutedThisTurn {
				return ErrNativeSourceFrameUnavailable
			}
			army.NativeBegin.ExecutedThisTurn = true
		}
		private.body, err = beginCellCombatExecution(trial.state, private.command, private.payload, trial.sources, trial.runtime)
		if err != nil {
			return err
		}
		if private.body.overrun {
			if err = private.body.resolve(trial.state, trial.sources); err != nil {
				return err
			}
			if err = writeCellCombatHealth(trial.state, private.body.battle, private.body.scales); err != nil {
				return err
			}
			publishStep("killing")
			events := []NativeSourceEvent{{Kind: NativeSourceEventBattleAftermath, Actor: trial.actor, SubjectID: record.ArmyID}}
			for _, id := range private.body.battle.dead {
				events = append(events, NativeSourceEvent{Kind: NativeSourceEventCombatKill, Actor: trial.actor, SubjectID: id})
			}
			err = trial.insertBatch(nativeSourceAfterCurrent, events)
			break
		}
		publishStep("start")
		if actions.Count == math.MaxInt32 {
			return ErrNativeSourceFrameUnavailable
		}
		actions.Count++
		// Source call order Run then Start, both AFTER_CURRENT -> START FIRST.
		err = trial.insertBatch(nativeSourceAfterCurrent, []NativeSourceEvent{{Kind: NativeSourceEventRunCombat, Actor: trial.actor, SubjectID: record.ArmyID}, {Kind: NativeSourceEventStartCombat, Actor: trial.actor, SubjectID: record.ArmyID}})
	case NativeSourceCallbackStartCombat:
		err = private.body.battle.enablePresentation()
		if err == nil {
			publishStep("running")
		}
	case NativeSourceCallbackRunCombat:
		err = private.body.resolveRound(trial.state, trial.sources)
		if err != nil {
			return err
		}
		if err = writeCellCombatHealth(trial.state, private.body.battle, private.body.scales); err != nil {
			return err
		}
		publishStep("running")
		record.Rounds = private.body.battle.rounds
		if private.body.battle.done() {
			record.Stage = "killing"
			actions.Count--
			events := []NativeSourceEvent{{Kind: NativeSourceEventBattleAftermath, Actor: trial.actor, SubjectID: record.ArmyID}}
			for _, id := range private.body.battle.dead {
				events = append(events, NativeSourceEvent{Kind: NativeSourceEventCombatKill, Actor: trial.actor, SubjectID: id})
			}
			err = trial.insertBatch(nativeSourceAfterCurrent, events)
		} else {
			err = queue(NativeSourceEventRunCombat)
		}
	case NativeSourceCallbackCombatKill:
		unit, known := unitByID(*trial.state, event.SubjectID)
		if !known {
			return ErrNativePhysicalOrderUnknown
		}
		var retire func() error
		retire, err = trial.prepareNativeCombatAgentRetirement(*unit)
		if err != nil {
			return err
		}
		killer := trial.actor
		if unit.OwnerID == trial.actor {
			killer = record.Defender
		}
		if hasEffect(unit.Effects, EffectDeathEffectsHappy) {
			recordUnitLossForPeaceMovement(trial.state, *unit)
		}
		cause := NativeUnitDeathAttacked
		if record.Overrun {
			cause = NativeUnitDeathDiedInAttack
		}
		err = removeUnitAndCargoContext(trial.ctx, trial.state, unit.ID, cause, killer, trial.runtime)
		if err == nil && retire != nil {
			err = retire()
		}
		if err == nil {
			publishStep("killing")
		}
	case NativeSourceCallbackBattleAftermathRegard:
		a, _ := playerByIDValue(*trial.state, record.Actor)
		d, _ := playerByIDValue(*trial.state, record.Defender)
		if err := recordNativeFieldBattleHotwar(trial.state, ref, a, d, trial.runtime); err != nil {
			return err
		}
		publishStep("aftermath")
		err = enterNativeSourceCallback(trial.state, NativeSourceCallbackBattleAftermath)
		finish = false
	case NativeSourceCallbackBattleAftermath:
		for _, member := range private.body.battle.attackers.members {
			if _, alive := unitByID(*trial.state, member.id); alive {
				if _, err = deductCellCombatCost(trial.ctx, trial.state, member.id, trial.runtime); err != nil {
					return err
				}
			}
		}
		private.result = &CombatResult{Version: CellCombatVersion, NoncombatPolicyVersion: rules.CellNoncombatPolicyVersion, TargetTileID: record.TileID, AttackerArmyID: record.ArmyID}
		err = private.body.applyAftermath(trial.state, private.command, private.payload, private.result, trial.sources, trial.runtime)
		if err != nil {
			return err
		}
		if private.result.Outcome == CombatOutcomeAttackerWon {
			publishStep("victory")
			actions.Count++
			err = queue(NativeSourceEventVictoryMove)
		} else {
			publishStep("complete")
		}
	case NativeSourceCallbackVictoryMove:
		army, alive := armyByID(trial.state, record.ArmyID)
		if !alive || !armyCanCaptureTargetCity(*trial.state, *army, record.TileID) || !cellCombatVictoryEnterable(*trial.state, *army, record.TileID, trial.runtime) {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		// AddOrders(VICTORY_MOVE) clears old orders and appends this live
		// private front. ExecuteMoveOrder queues MoveArmy, not a direct move.
		army.NativeOrders = nil
		publishStep("move-army")
		actions.Count--
		err = queue(NativeSourceEventCombatMoveArmy)
	case NativeSourceCallbackCombatMoveArmy:
		army, alive := armyByID(trial.state, record.ArmyID)
		if !alive || !cellCombatVictoryEnterable(*trial.state, *army, record.TileID, trial.runtime) {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		publishStep("move-units")
		err = queue(NativeSourceEventCombatMoveUnits)
	case NativeSourceCallbackCombatMoveUnits:
		err = private.body.enterVictory(trial.state, private.command, private.payload, private.result, trial.runtime)
		if err != nil {
			return err
		}
		army, alive := armyByID(trial.state, record.ArmyID)
		if !alive || !nativeCombatArmyAtTile(*trial.state, *army, record.TileID) {
			return ErrNativeSourceFrameUnavailable
		}
		publishStep("check-orders")
		err = enterNativeSourceCallback(trial.state, NativeSourceCallbackCombatCheckOrders)
		finish = false
	case NativeSourceCallbackCombatCheckOrders:
		army, alive := armyByID(trial.state, record.ArmyID)
		if !alive || !nativeCombatArmyAtTile(*trial.state, *army, record.TileID) {
			return ErrNativeSourceFrameUnavailable
		}
		// CheckOrders POST calls ExecuteOrders: the actual front has reached
		// its destination, ExecuteMoveOrder returns TRUE, and it is deleted.
		army.NativeOrders = &NativeArmyOrders{Version: nativeArmyOrdersVersion, Empty: true}
		publishStep("complete")
	default:
		return fmt.Errorf("unsupported native combat callback")
	}
	if err != nil {
		return err
	}
	if record.Stage == "complete" {
		private.result, private.raw, err = private.body.finish(*trial.state, trial.actor, private.result)
		if err != nil {
			return err
		}
	}
	if finish {
		if err = trial.finishCurrentSourceEvent(); err != nil {
			return err
		}
	}
	if err = unchanged(); err != nil {
		return err
	}
	*s.state = *trial.state
	s.combat = private
	return nil
}
