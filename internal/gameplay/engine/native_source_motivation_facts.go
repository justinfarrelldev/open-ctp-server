package engine

import (
	"context"
	"errors"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// This is the own-input part of motivationevent.cpp, not a completed event or
// permission to negotiate. Missing public/authorized foreign facts remain nil;
// unjoined OWN scheduler/map/piracy getters reject rather than become false0.
// Positive own totals use the retained exact own Map output. Unknown outgoing
// route loss stays unavailable on populated actors. No foreign census is read.
func nativeSourceOwnMotivationFacts(ctx context.Context, state State, actor string, runtime *rules.RuntimeRules) (diplomacy.DiplomaticMotivationFacts, error) {
	var facts diplomacy.DiplomaticMotivationFacts
	if ctx == nil {
		return facts, ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return facts, err
	}
	cursor, err := nativeParticipantCursorFor(state, actor, runtime)
	if err != nil {
		return facts, err
	}
	player, known := playerByIDValue(state, actor)
	if !known || cursor == nil || player.NativeIndex == nil || *player.NativeIndex < 0 || *player.NativeIndex >= rules.OriginalMaxPlayers {
		return facts, ErrNativeSourceFrameUnavailable
	}
	nation := nationForID(&state, player.NationID)
	if nation == nil || nation.NativeEconomy == nil || nation.NativeEconomy.GoldStats == nil {
		return facts, ErrNativeSourceTurnCallbacksUnavailable
	}
	if err := validateNativeGoldStats(state, *nation, runtime); err != nil {
		return facts, err
	}
	cities, err := SourceActorCityRoster(state, actor)
	if err != nil {
		return facts, err
	}
	units, err := SourceActorUnitRoster(state, actor)
	if err != nil {
		return facts, err
	}
	if state.NativeSourceTurn == nil || state.NativeSourceTurn.Scheduler == nil {
		return facts, ErrNativeSourceTurnCallbacksUnavailable
	}
	if err := validateNativeSourceSchedulerState(state, runtime); err != nil {
		return facts, err
	}
	slot := state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex]
	for _, goal := range slot.Goals {
		if goal.TypeID != "GOAL_DEFEND" {
			continue
		}
		program, err := runtime.NativeController.Program()
		if err != nil {
			return facts, err
		}
		definition, eligible := nativeOwnerCityGoalDefinition(program, goal.TypeID)
		kinds := definition.Record.Values("TargetType")
		if !eligible || len(kinds) != 1 || kinds[0] != "City" {
			return facts, ErrNativeSourceTurnCallbacksUnavailable
		}
		break
	}
	// Only processed GOAL_DEFEND targets participate (scheduler.cpp1093).
	// A known empty agent list proves unsatisfied independently of the still
	// unavailable city priority/force. Pending owner-city births do not count.
	defenseRisk, defenseCity, err := nativeSourceOwnCityDefenseRisk(ctx, state, actor, slot, runtime)
	fair := runtime.NativeFairMotivationsVersion == rules.NativeFairMotivationsVersion
	if err == nil {
		facts.CityDefenseAtRisk = &defenseRisk
		facts.DefenseCityID = defenseCity
	} else if !fair || !errors.Is(err, ErrNativeSourceTurnCallbacksUnavailable) {
		return facts, err
	}
	if len(units) == 0 && len(cities) == 0 {
		if err := nativeSourceEmptyPreMapActor(state, actor, runtime); err != nil {
			return facts, err
		}
		zero := int64(0)
		facts.OwnPower, facts.OwnTotalValue = &zero, &zero
	} else {
		if err := nativeSourcePreMapRosterInputs(state, actor, runtime); err != nil {
			return facts, err
		}
		analysis := cursor.MapAnalysis
		if analysis == nil || analysis.Callback.PlayerRound != *cursor.SourceRound {
			return facts, ErrNativeSourceTurnCallbacksUnavailable
		}
		known := false
		for _, total := range analysis.PeerTotals {
			if total.PlayerID == actor && !total.Estimated && !total.ValueIncomplete {
				facts.OwnTotalValue, facts.OwnPower, known = copyMapValue(&total.Value), copyMapValue(&total.Threat), true
				break
			}
		}
		if !known && !fair {
			return facts, ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	number := func(value int64) *int64 { return &value }
	// Gold.h44 GetIncome reads income_this_turn, NOT gross income or an estimate.
	facts.Income = number(int64(nation.NativeEconomy.GoldStats.IncomeThisTurn))
	facts.Gold = number(int64(nation.Gold))
	if len(cities) == 0 {
		facts.PiracyLoss = number(0)
	} else if mapOutput := cursor.MapAnalysis; mapOutput != nil && mapOutput.Callback.PlayerRound == *cursor.SourceRound {
		facts.PiracyLoss = copyMapValue(mapOutput.OwnPiracyLoss)
	}
	// Populated outgoing-route loss is not an empty roster. Until its actual
	// reader is joined, retain an unavailable motivation, never invented loss0.
	forecast, err := nativeSourcePollutionForecast(state, runtime)
	if err != nil {
		return facts, err
	}
	if forecast.Known {
		if forecast.Rounds == nil {
			facts.PollutionDisasterInactive = true
		} else {
			facts.RoundsToDisaster = number(int64(*forecast.Rounds))
		}
	}
	// Attributes are the preceding source UpdateAttributes output. Do not replace
	// unknown cached relationship statistics with a current hidden-world scan.
	row := nativeDiplomaticParticipantFor(&state, actor)
	if row == nil {
		return facts, ErrNativeSourceTurnCallbacksUnavailable
	}
	if row.Attributes == nil {
		return facts, nil
	}
	summary := row.Attributes
	if summary.FriendCount != nil {
		facts.Friends = number(int64(*summary.FriendCount))
	}
	if summary.EnemyCount != nil {
		facts.Enemies = number(int64(*summary.EnemyCount))
	}
	if summary.FriendPower != nil {
		facts.FriendPower = number(int64(*summary.FriendPower))
	}
	if summary.EnemyThreat != nil {
		facts.EnemyThreat = number(int64(*summary.EnemyThreat))
	}
	facts.PowerEstimated = summary.Estimated
	count, err := nativeSourceOwnAtWarCount(ctx, state, actor, runtime)
	if err != nil {
		return facts, err
	}
	facts.AtWarCount = &count
	return facts, nil
}
