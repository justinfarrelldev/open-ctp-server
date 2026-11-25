package engine

import (
	"context"
	"encoding/json"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// ActuallySetGovernment's resource loops are source-empty for empty queues and
// government-compatible units. CityData::NewGovernment's remaining registration
// is empty in PlayerAI.cpp244. No collection/growth/reset is invented here.
func nativeGovernmentCompatibleResourceInputs(s *State, actor string, target rules.RuntimeGovernmentDefinition, r *rules.RuntimeRules) (int, error) {
	if s == nil || r == nil || r.NativeController == nil || len(r.NativeController.GovernmentOrder) == 0 || r.NativeEconomy == nil || len(s.Wonders) != 0 || len(s.Overlays) != 0 || !nativeGovernmentPlayerTriggersAbsent(r) || target.Fiscal == nil {
		return 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	cap, exact := target.Fiscal.ExactSciencePercent()
	if !exact {
		return 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	cities, err := SourceActorCityRoster(*s, actor)
	if err != nil {
		return 0, err
	}
	for _, id := range cities {
		city, known := cityByID(*s, id)
		if !known || city.OwnerID != actor || city.NativeEconomy == nil || city.NativeEconomy.TurnState == nil || len(city.Queue) != 0 {
			return 0, ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	units, err := SourceActorUnitRoster(*s, actor)
	if err != nil {
		return 0, err
	}
	for _, id := range units {
		u, known := unitByID(*s, id)
		if !known || u.OwnerID != actor || r.UnitBuildPolicyVersion != rules.OriginalUnitBuildPolicyVersion {
			return 0, ErrNativeSourceTurnCallbacksUnavailable
		}
		d, known := r.Unit(u.TypeID)
		if !known || d.Buildability == nil {
			return 0, ErrNativeSourceTurnCallbacksUnavailable
		}
		allowed := unitRequiredGovernmentIDs(d)
		if len(allowed) != 0 && !containsString(allowed, target.ID) {
			return 0, ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	for _, city := range s.Cities {
		if city.ConvertedToPlayerID == actor {
			return 0, ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	rawKnown := false
	for _, g := range r.NativeEconomy.Governments {
		if g.ID != target.ID {
			continue
		}
		rawKnown = true
		for key, want := range map[string]int{"WorkdayExpectation": target.WorkdayExpectation, "WagesExpectation": target.WagesExpectation, "RationsExpectation": target.RationsExpectation} {
			v, ok := g.Values[key]
			if !ok || v != float64(want) {
				return 0, ErrNativeSourceTurnCallbacksUnavailable
			}
		}
	}
	if !rawKnown {
		return 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	return cap, nil
}

// Player::SetGovernmentType8257 schedules one actual shared RNG delay and
// ActuallySetGovernment(0). Missing histories never become empty rosters.
func applyNativeAnarchyEntry(ctx context.Context, s *State, actor string, target rules.RuntimeGovernmentDefinition, payload setGovernmentPayload, r *rules.RuntimeRules, round int32) (string, json.RawMessage, error) {
	if ctx == nil || s == nil || r == nil || r.NativeController == nil || len(r.NativeController.GovernmentOrder) == 0 || round < 1 || s.RetailRNG == nil || !nativeGovernmentTransitionsEnabled(r) {
		return "", nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	anarchy, known := r.Government(r.NativeController.GovernmentOrder[0])
	if !known {
		return "", nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	cap, err := nativeGovernmentCompatibleResourceInputs(s, actor, anarchy, r)
	if err != nil {
		return "", nil, err
	}
	n := nationForID(s, nationForPlayer(*s, actor))
	if n == nil || n.NativeEconomy == nil || n.NativeEconomy.GovernmentTransition == nil || n.SciencePercent == nil || *n.SciencePercent < 0 || *n.SciencePercent > 100 || n.NativeEconomy.GovernmentTransition.ChangedThisTurn {
		return "", nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	rng := *s.RetailRNG
	delay := int64(rng.Next(r.NativeGovernmentTransitions.MaxChangeTurns)) + 1
	changeRound := int64(round) + delay
	if changeRound > math.MaxInt32 {
		return "", nil, ErrNativeSourceFrameUnavailable
	}
	if err = ctx.Err(); err != nil {
		return "", nil, err
	}
	next := *n
	next.Effects = append([]Effect(nil), n.Effects...)
	next.NativeEconomy = cloneNativeNationEconomy(n.NativeEconomy)
	transition := next.NativeEconomy.GovernmentTransition
	transition.TargetGovernmentID = target.ID
	transition.ChangeRound = int32(changeRound)
	before := *n.SciencePercent
	transition.ScienceBeforeAnarchy = &before
	next.GovernmentID = anarchy.ID
	next.Workday = newNativeConstructorInt(anarchy.WorkdayExpectation)
	next.Wages = newNativeConstructorInt(anarchy.WagesExpectation)
	next.Rations = newNativeConstructorInt(anarchy.RationsExpectation)
	science := min(before, cap)
	next.SciencePercent = &science
	upsertGovernmentEffects(&next, anarchy)
	*n = next
	*s.RetailRNG = rng
	encoded, _ := json.Marshal(payload)
	return EventGovernmentChanged, encoded, nil
}

func nativeGovernmentEnactmentInputs(s *State, actor string, target rules.RuntimeGovernmentDefinition, r *rules.RuntimeRules) (int, error) {
	cap, err := nativeGovernmentCompatibleResourceInputs(s, actor, target, r)
	if err != nil {
		return 0, err
	}
	if target.ID == r.NativeController.GovernmentOrder[0] {
		return cap, nil
	}
	if !nativeSourcePresentationMessagesClosed(r, map[string][]string{
		"012civnewgov":     nativeSourceSLICTokens(`MessageType("DIPLOMATIC");Abort();`),
		"012newgovenacted": nativeSourceSLICTokens(`Show();Text(ID_NEW_GOV_ENACTED);MessageType("CIVILIZATION");`),
	}) {
		return 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	return cap, nil
}

// ActuallySetGovernment8273: enact a due non-anarchy target without another
// delay draw or an instant legacy setter. The source retains target/timer and
// tax-before-anarchy history; queued BeginGovernment owns ChangedThisTurn.
func applyNativeGovernmentEnactment(ctx context.Context, s *State, actor string, target rules.RuntimeGovernmentDefinition, r *rules.RuntimeRules) error {
	cap, err := nativeGovernmentEnactmentInputs(s, actor, target, r)
	if err != nil {
		return err
	}
	n := nationForID(s, nationForPlayer(*s, actor))
	if n == nil || n.NativeEconomy == nil || n.NativeEconomy.GovernmentTransition == nil || n.SciencePercent == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if n.GovernmentID == target.ID {
		return nil
	}
	if ctx == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	next := *n
	next.Effects = append([]Effect(nil), n.Effects...)
	next.NativeEconomy = cloneNativeNationEconomy(n.NativeEconomy)
	next.GovernmentID = target.ID
	next.Workday = newNativeConstructorInt(target.WorkdayExpectation)
	next.Wages = newNativeConstructorInt(target.WagesExpectation)
	next.Rations = newNativeConstructorInt(target.RationsExpectation)
	science := cap
	if target.ID == r.NativeController.GovernmentOrder[0] {
		before := *n.SciencePercent
		next.NativeEconomy.GovernmentTransition.ScienceBeforeAnarchy = &before
		science = min(before, cap)
	}
	next.SciencePercent = &science
	upsertGovernmentEffects(&next, target)
	*n = next
	return nil
}
