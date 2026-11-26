package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Strategic opportunities are gameplay approximations, not additional retail
// ExecuteOpportunityActions cases. One idle detachment can take one ordinary
// action in place of entrenching. No goal allocation or mission is persisted.
type NativeStrategicOpportunity struct{ Kind, UnitID, Target, TileID string }

const strategicOpportunityPrefix = "native-opportunity:"

func NativeStrategicOpportunityCommandID(ref NativeSourceCallbackReference) string {
	return fmt.Sprintf("%s%s:%d:%d", strategicOpportunityPrefix, ref.NativeIdentityHash, ref.EventSerial, ref.FrameGeneration)
}
func isStrategicOpportunitySubmission(c *Command) bool {
	return c != nil && c.AI != nil && c.IdempotencyKey == c.ID && strings.HasPrefix(c.ID, strategicOpportunityPrefix)
}
func (o NativeStrategicOpportunity) Payload() json.RawMessage {
	p := map[string]any{"unit_id": o.UnitID}
	switch o.Kind {
	case CommandCombat:
		p = map[string]any{"combat_version": CellCombatVersion, "attacker_army_id": o.Target, "target_tile_id": o.TileID}
	case CommandEmbark:
		p["boarding_version"] = ArmyBoardingVersion
		p["passenger_unit_ids"] = []string{o.UnitID}
		p["transport_ids"] = []string{o.Target}
	case CommandDisembark:
		p["tile_id"] = o.TileID
	case CommandSpaceLaunch:
		p["target_tile_id"] = o.TileID
	case CommandInjoin:
		p["city_id"] = o.Target
	case CommandMoveUnit:
		p["path"] = []string{o.TileID}
	default:
		return nil
	}
	raw, _ := json.Marshal(p)
	return raw
}

func OwnNativeStrategicOpportunity(s State, actor string) (*NativeStrategicOpportunity, error) {
	ref, err := CurrentNativeSourceCallbackReference(s, actor, NativeSourceCallbackMatchResources)
	if err != nil {
		return nil, err
	}
	r, err := runtimeRulesForState(s)
	if err != nil {
		return nil, err
	}
	return strategicOpportunityAtCallback(s, ref, r)
}

// Window eligibility is not command authority. The selected callback, subject,
// original work and (in hybrid) conflict target still have to match at execution.
func nativeOpportunityExecutionWindow(s State) bool {
	switch s.Phase.Mode {
	case turns.ModeSequential, turns.ModeLongTurn:
		return !s.Phase.ResolutionLocked
	case turns.ModeHybrid, turns.ModeSimultaneous:
		return s.Phase.ResolutionLocked && s.Policy.Stage == turns.StageSourceReplay
	}
	return false
}

func strategicOpportunityAtCallback(s State, ref NativeSourceCallbackReference, r *rules.RuntimeRules) (*NativeStrategicOpportunity, error) {
	cycles, err := nativeSourceMatchingCycles(r)
	if err != nil {
		return nil, err
	}
	p, ok := playerByIDValue(s, ref.Actor)
	if ref.EventKind != NativeSourceEventProcessMatches || ref.Callback != NativeSourceCallbackMatchResources || ref.EventActor != ref.Actor || ref.MatchCycle != cycles-1 || !nativeOpportunityExecutionWindow(s) || !ok || p.Controller != ControllerAI || p.NativeIndex == nil || s.NativeSourceTurn == nil || s.NativeSourceTurn.Scheduler == nil {
		return nil, nil
	}
	if *p.NativeIndex < 0 || *p.NativeIndex >= len(s.NativeSourceTurn.Scheduler.Slots) {
		return nil, ErrNativeSourceFrameUnavailable
	}
	slot := s.NativeSourceTurn.Scheduler.Slots[*p.NativeIndex]
	if slot.Work == nil || slot.Work.Coastal != nil || slot.Work.CommittedAgents != 0 || len(slot.NewGoals) != 0 {
		return nil, nil
	}
	fieldOnly := slot.Work.Matching != nil
	// A completed NoMatch may retain noncontributing plans. Only its own
	// final callback, never a live auction or previous pass, is idle.
	if pass := slot.Work.Matching; pass != nil {
		if !pass.NoMatch || pass.Callback != ref {
			return nil, nil
		}
	} else if len(slot.Work.Matches) != 0 {
		return nil, nil
	}
	for _, goal := range slot.Goals {
		if nativeSourceFieldGoal(goal) {
			fieldOnly = true
		} else if !nativeSourceUnrankedGoal(goal) && slot.Work.Matching == nil {
			return nil, nil
		}
	}
	if fieldOnly {
		if slot.FieldObjective == nil {
			return nil, nil
		}
		if t, _, err := nativeSourceCoastalOffer(context.Background(), s, p.ID, slot.Work, ref, r); t != nil || err != nil {
			return nil, err
		}
		if t, err := nativeSourceRallyOffer(context.Background(), s, p.ID, slot.Work, ref, r); t != nil || err != nil {
			return nil, err
		}
	}
	ids, err := SourceActorUnitRoster(s, p.ID)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, nil
	}
	n := nationForID(&s, p.NationID)
	own := make([]Unit, 0, len(ids))
	for _, id := range ids {
		u, ok := unitByID(s, id)
		if !ok || u.OwnerID != p.ID {
			return nil, ErrNativeSourceFrameUnavailable
		}
		d, known := r.Unit(u.TypeID)
		if !known || n == nil || d.OriginalClass == nil || d.OriginalClass.Nuclear {
			return nil, nil
		}
		for _, advance := range d.ObsoleteBy {
			if containsString(n.Advances, advance) {
				return nil, nil
			}
		}
		if u.TransportID == "" {
			a, ok := armyByID(&s, u.ArmyID)
			if !ok || !nativeArmyOrdersKnownEmpty(*a) || a.NativeBegin == nil || a.NativeBegin.InSpace || a.NativeBegin.Pirating {
				return nil, nil
			}
			if !nativeSingletonMember(*u, a) || a.NativeBegin.ExecutedThisTurn {
				if slot.FieldObjective == nil {
					return nil, nil
				}
				fieldOnly = true
				continue
			}
		}
		own = append(own, *u)
	}
	for _, order := range s.MovementOrders {
		if order.PlayerID == p.ID {
			return nil, nil
		}
	}
	var o *NativeStrategicOpportunity
	if g := slot.FieldObjective; g != nil {
		o, err = nativeFieldApproachAtCallback(s, ref, own, slot, r)
		if err != nil {
			return nil, err
		}
	}
	if o == nil && !fieldOnly {
		o = observedStrategicOpportunity(s, p.ID, own)
	}
	if o == nil {
		return nil, nil
	}
	u, _ := unitByID(s, o.UnitID)
	if o.Kind == CommandInjoin && (u.ActionState == nil || u.ActionState.UsedSpecial == nil || *u.ActionState.UsedSpecial || !nativeSourceBombardActionReady(*u, r)) {
		return nil, nil
	}
	if o.Kind == CommandEmbark && u.Domain == DomainAir && (r.NativeNuclearAttack == nil || !hasEffect(u.Effects, EffectNoFuelThenCrash) || float64(u.Fuel) > r.NativeNuclearAttack.NonSpaceFuelCost) {
		return nil, nil
	}
	armies, err := SourceActorArmyRoster(s, p.ID)
	if err != nil {
		return nil, err
	}
	other := o.remainingArmies(s, armies)
	if len(other) > 0 {
		if err := nativeSourceOrdinaryIdleFinalInputs(s, p.ID, other, r); err != nil {
			return nil, nil
		}
		for _, id := range other {
			a, _ := armyByID(&s, id)
			for _, uid := range a.UnitIDs {
				u, _ := unitByID(s, uid)
				d, _ := r.Unit(u.TypeID)
				if d.OriginalClass.CanBombard {
					return nil, nil
				}
			}
		}
	}
	return o, nil
}

func observedStrategicOpportunity(s State, actor string, own []Unit) *NativeStrategicOpportunity {
	// Roster order breaks unit ties. Use stable tile IDs for city ties instead of
	// exposing canonical city traversal order. Do not inspect foreign city state.
	visible := MovementSight(s, actor, false)
	s.NativeMapIntelligence = nil // no shared-map or saved-fog occupancy for a physical choice
	occupied := map[string]bool{}
	for _, u := range s.Units {
		if u.OwnerID != actor && visible[u.TileID] && MovementUnitVisible(s, actor, visible, u) {
			occupied[u.TileID] = true
		}
	}
	cities := make([]City, 0)
	observedCity := make(map[string]bool)
	for _, c := range s.Cities {
		if !observedPhysicalCity(s, actor, visible, c) {
			continue
		}
		cities = append(cities, c)
		observedCity[c.TileID] = true
	}
	sort.Slice(cities, func(i, j int) bool { return cities[i].TileID < cities[j].TileID })
	loaded := map[string]int{}
	for _, unit := range own {
		if unit.OwnerID == actor && unit.TransportID != "" {
			loaded[unit.TransportID]++
		}
	}
	for _, u := range own {
		if u.OwnerID != actor || u.Asleep || u.InSpace || u.Fortified || unitCurrentHealth(u) <= 0 || u.Movement <= 0 {
			continue
		}
		origin := u.TileID
		if u.TransportID != "" {
			for _, partner := range own {
				if partner.ID == u.TransportID {
					origin = partner.TileID
				}
			}
		}
		from, ok := tileByID(s, origin)
		if !ok {
			continue
		}
		base, inCity := cityByTile(s, from.ID)
		atHome := inCity && base.OwnerID == actor
		for _, c := range cities {
			to, ok := tileByID(s, c.TileID)
			if !ok || from.ID == to.ID {
				continue
			}
			adjacent := s.adjacent(from, to)
			switch {
			case u.TransportID != "" && adjacent && c.OwnerID == actor && !occupied[to.ID] && to.Ruin == nil:
				return &NativeStrategicOpportunity{CommandDisembark, u.ID, u.TransportID, to.ID}
			case u.TransportID == "" && !atHome && unitSpaceLaunchTurns(&u) > 0 && c.OwnerID == actor:
				return &NativeStrategicOpportunity{CommandSpaceLaunch, u.ID, to.ID, to.ID}
			case u.TransportID == "" && adjacent && playersAtWar(s, actor, c.OwnerID) && hasEffect(u.Effects, EffectSpecialInjoin):
				return &NativeStrategicOpportunity{CommandInjoin, u.ID, c.ID, to.ID}
			}
		}
		if u.TransportID != "" {
			continue
		}
		for _, partner := range own {
			if partner.ID == u.ID || partner.OwnerID != actor || partner.TransportID != "" || partner.InSpace {
				continue
			}
			to, ok := tileByID(s, partner.TileID)
			if !ok || !visible[to.ID] || occupied[to.ID] {
				continue
			}
			boardReachable := partner.TileID == origin || s.adjacent(from, to) && !observedCity[to.ID]
			if boardReachable && partner.CargoCapacity > loaded[partner.ID] && transportCanCarryUnit(partner, u) && (u.Domain == DomainAir && u.MaxFuel > u.Fuel || !atHome && u.Domain == DomainLand && partner.Domain == DomainSea) {
				return &NativeStrategicOpportunity{CommandEmbark, u.ID, partner.ID, to.ID}
			}
			if s.adjacent(from, to) && u.Defense > 0 && u.Domain == DomainLand && partner.SettleCityTypeID != "" && u.SettleCityTypeID == "" && to.Ruin == nil && (to.OwnerID == "" || to.OwnerID == actor) {
				return &NativeStrategicOpportunity{CommandMoveUnit, u.ID, partner.ID, to.ID}
			}
		}
	}
	return nil
}

// Only the acting detachment substitutes for idle entrenchment. All unrelated
// armies keep their ordinary final orders in actual source roster order.
func (o NativeStrategicOpportunity) remainingArmies(s State, armies []string) []string {
	partner := ""
	switch o.Kind {
	case CommandDisembark, CommandEmbark, CommandMoveUnit:
		partner = o.Target
	}
	out := make([]string, 0, len(armies))
	for _, id := range armies {
		a, ok := armyByID(&s, id)
		if ok && (containsString(a.UnitIDs, o.UnitID) || partner != "" && containsString(a.UnitIDs, partner)) {
			continue
		}
		out = append(out, id)
	}
	return out
}
func (o NativeStrategicOpportunity) applied(s State, event string) bool {
	u, ok := unitByID(s, o.UnitID)
	if !ok {
		return false
	}
	switch o.Kind {
	case CommandSpaceLaunch:
		return event == EventUnitLaunched && u.InSpace && u.TileID == "" && u.ReentryTileID == o.TileID && u.ReentryTurns == unitSpaceLaunchTurns(u)
	case CommandEmbark:
		return event == "unit.embarked" && u.TransportID == o.Target && u.TileID == ""
	case CommandDisembark:
		return event == "unit.disembarked" && u.TransportID == "" && u.TileID == o.TileID
	case CommandMoveUnit:
		return event == EventUnitMoved && u.TileID == o.TileID
	case CommandInjoin:
		c, ok := cityByTile(s, o.TileID)
		return event == EventCityInjoined && ok && c.ID == o.Target && hasEffect(c.Effects, EffectInjunction)
	}
	return false
}
func validateStrategicOpportunity(s State, c Command, r *rules.RuntimeRules, sources Sources) error {
	a, session := sources.nativeParticipantProgress, sources.nativeSourceSession
	if a == nil || a.strategicOpportunity == nil || !a.callbackBody || a.origin == nil || a.origin.scope.SourceCallback == nil || a.origin.purpose != nativeParticipantExecute || a.disposition != NativeParticipantPolicyProposeBody || a.proposal == nil || !reflect.DeepEqual(*a.proposal, c) || session == nil || session.command == nil || !reflect.DeepEqual(*session.command, c) || session.purpose != nativeParticipantExecute {
		return ErrNativeSourceFrameUnavailable
	}
	ref := *a.origin.scope.SourceCallback
	if a.matchedSupport {
		task, err := currentNativeSourceMatchingTask(s, c.ActorPlayerID, &ref)
		if err != nil {
			return err
		}
		if !nativeSourceSupportProposalMatches(a, task, ref) || *task.SupportAction != *a.strategicOpportunity {
			return ErrNativeSourceFrameUnavailable
		}
		return task.SupportAction.lockedDestination(s, ref.Actor)
	}
	if err := ValidateNativeSourceCallbackReference(s, ref, NativeSourceCallbackMatchResources, c.ActorPlayerID); err != nil {
		return err
	}
	o, err := strategicOpportunityAtCallback(s, ref, r)
	if err != nil {
		return err
	}
	if o == nil || *o != *a.strategicOpportunity || c.ID != NativeStrategicOpportunityCommandID(ref) || c.Type != o.Kind || !bytes.Equal(c.Payload, o.Payload()) {
		return ErrNativeSourceFrameUnavailable
	}
	return o.lockedDestination(s, c.ActorPlayerID)
}
func (o NativeStrategicOpportunity) lockedDestination(s State, actor string) error {
	if o.Kind == CommandMoveUnit || o.Kind == CommandDisembark || o.Kind == CommandEmbark {
		for _, u := range s.Units {
			if u.TileID == o.TileID && u.OwnerID != actor {
				return ErrNativeSourceFrameUnavailable
			}
		}
		if city, ok := cityByTile(s, o.TileID); ok && city.OwnerID != actor {
			return ErrNativeSourceFrameUnavailable
		}
	}
	return nil
}

func (request NativeParticipantProgressRequest) NativeStrategicOpportunity() (*NativeStrategicOpportunity, error) {
	if request.origin == nil || request.SourceCallback == nil || request.SourceCallback.Callback != NativeSourceCallbackMatchResources {
		return nil, ErrNativeSourceFrameUnavailable
	}
	scope := cloneNativeProgressRequest(request)
	scope.origin = nil
	if !reflect.DeepEqual(scope, request.origin.scope) {
		return nil, ErrNativeSourceFrameUnavailable
	}
	return OwnNativeStrategicOpportunity(request.origin.state, request.Cursor.PlayerID)
}

func finishStrategicOpportunity(s *State, a *NativeParticipantProgressAdmission, event string, sources Sources) error {
	if sources.nativeSourceSession == nil || a.origin == nil || a.origin.scope.SourceCallback == nil {
		return ErrNativeSourceFrameUnavailable
	}
	ref := *a.origin.scope.SourceCallback
	bound := *sources.nativeSourceSession
	bound.state, bound.sources = s, sources
	if a.strategicOpportunity.Kind == CommandCombat {
		c := s.NativeSourceTurn.Events.Combat
		if event != EventCombatResolved || a.proposal == nil || c == nil || c.Stage != "complete" || c.CommandID != a.proposal.ID || c.Generation != ref.FrameGeneration || c.Actor != ref.Actor || c.ArmyID != a.strategicOpportunity.Target || c.TileID != a.strategicOpportunity.TileID {
			return ErrNativeSourceFrameUnavailable
		}
		return finishNativeSourceOpportunityCloseout(*s, bound.actor, ref, bound.runtime)
	}
	if !a.strategicOpportunity.applied(*s, event) {
		return ErrNativeSourceFrameUnavailable
	}
	if err := ValidateNativeSourceCallbackReference(*s, ref, NativeSourceCallbackMatchResources, bound.actor); err != nil {
		return err
	}
	bound.strategicComplete = true
	bound.processing = true
	if u, ok := unitByID(*s, a.strategicOpportunity.UnitID); ok && u.ArmyID != "" {
		army, ok := armyByID(s, u.ArmyID)
		if !ok || army.NativeBegin == nil {
			return ErrNativeSourceFrameUnavailable
		}
		army.NativeBegin.ExecutedThisTurn = true
	}
	if err := bound.finishSourceMatchingActions(ref, false); err != nil {
		return err
	}
	if err := bound.finishCurrentSourceEvent(); err != nil {
		return err
	}
	bound.processing = false
	next, err := bound.runInline()
	if err != nil {
		return err
	}
	if next != nil {
		return ErrNativeSourceFrameUnavailable
	}
	return finishNativeSourceOpportunityCloseout(*s, bound.actor, ref, bound.runtime)
}
