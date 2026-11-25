package engine

import (
	"context"
	"slices"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// ComputeDesiredUnits has already accounted for the best type. Bound its
// additional demand, without deducting that inventory from Desired a second
// time. A partial map permits one exploratory settler, not one per unseen site.
func limitNativeSettlementDemand(ctx context.Context, state State, actor string, r *rules.RuntimeRules, d *retail.GovernorDemand) error {
	role := &d.Roles[retail.RoleSettler]
	player, ok := playerByIDValue(state, actor)
	if role.Desired <= 0 || !ok || player.Controller != ControllerAI || state.NativeSourceTurn == nil || state.NativeSourceTurn.Scheduler == nil {
		return nil
	}
	best, ok := r.Unit(role.BestID)
	if !ok || best.NativeSettlement == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if player.NativeIndex == nil || *player.NativeIndex < 0 || *player.NativeIndex >= len(state.NativeSourceTurn.Scheduler.Slots) {
		return ErrNativeSourceFrameUnavailable
	}
	frame, err := nativeSourceSettlementObservation(ctx, state, actor, r)
	if err != nil {
		return err
	}
	land, water, err := nativeGovernorSettlementSites(ctx, state, player, r, frame, *best.NativeSettlement)
	if err != nil {
		return err
	}
	current := 0
	for _, c := range frame.Cells {
		if !c.Stale && c.LandKnown && c.Score != nil {
			current++
		}
	}
	landOnly, waterOnly, both := nativeSettlementInventory(state, actor, r, d)
	vacant := max(0, land-landOnly) + max(0, water-waterOnly) - both
	compatibleExists := both > 0 || best.NativeSettlement.Land && landOnly > 0 || best.NativeSettlement.Water && waterOnly > 0
	if current < frame.Grid.Width*frame.Grid.Height && (best.NativeSettlement.Land || best.NativeSettlement.Water) && !compatibleExists {
		vacant = max(1, vacant)
	}
	role.Desired = min(role.Desired, max(0, vacant))
	role.Maximum = min(role.Maximum, role.Desired)
	return nil
}

func nativeSettlementInventory(state State, actor string, r *rules.RuntimeRules, d *retail.GovernorDemand) (landOnly, waterOnly, both int64) {
	// CurrentCounts includes owned units and queue heads. A later queued
	// settler also reserves a site, but is not present in that source counter.
	tailCounts := map[string]int64{}
	for _, city := range state.Cities {
		if city.OwnerID != actor || len(city.Queue) < 2 {
			continue
		}
		for _, item := range city.Queue[1:] {
			if item.Kind == ProductionUnit {
				tailCounts[item.ID]++
			}
		}
	}
	for _, u := range r.Units {
		a := u.NativeSettlement
		if a == nil {
			continue
		}
		n := d.CurrentCounts[u.ID] + tailCounts[u.ID]
		switch {
		case a.Land && a.Water:
			both += n
		case a.Land:
			landOnly += n
		case a.Water:
			waterOnly += n
		}
	}
	return landOnly, waterOnly, both
}

func nativeGovernorSettlementSites(ctx context.Context, state State, player Player, r *rules.RuntimeRules, frame retail.SettlementObservation, best rules.RuntimeNativeUnitSettlement) (int64, int64, error) {
	idx := *player.NativeIndex
	slot := state.NativeSourceTurn.Scheduler.Slots[idx]
	hasSite := func(g NativeSourceGoal) bool { return g.SettlementValue != nil }
	if !slices.ContainsFunc(slot.Goals, hasSite) && !slices.ContainsFunc(slot.NewGoals, hasSite) {
		return 0, 0, nil
	}
	cursor, err := nativeParticipantCursorFor(state, player.ID, r)
	if err != nil {
		return 0, 0, err
	}
	if cursor == nil || state.NativeSourceTurn.EmpireBounds == nil || idx >= len(state.NativeSourceTurn.EmpireBounds.Slots) {
		return 0, 0, ErrNativeSourceFrameUnavailable
	}
	bounds := state.NativeSourceTurn.EmpireBounds.Slots[idx]
	if !bounds.Known {
		return 0, 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	program, err := r.NativeController.Program()
	if err != nil {
		return 0, 0, err
	}
	strategy, err := program.Strategy(cursor.CurrentStrategy.Base, cursor.CurrentStrategy.Overlays)
	if err != nil {
		return 0, 0, err
	}
	candidates, policy, err := nativeSettlementScoredSites(ctx, state, player.ID, frame, bounds.Bounds, strategy)
	if err != nil {
		return 0, 0, err
	}
	seen := map[[2]int]bool{}
	var land, water int64
	for typeID, sites := range nativeSettlementRetainedSites(slot, candidates, policy.MinimumScore) {
		def, ok := program.Record("Goal", typeID)
		if !ok {
			return 0, 0, ErrNativeSourceFrameUnavailable
		}
		types := def.Record.Values("TargetType")
		landOK := best.Land && slices.Contains(types, "SettleLand")
		waterOK := best.Water && slices.Contains(types, "SettleSea")
		for pos, isLand := range sites {
			if seen[pos] {
				continue
			}
			if isLand && landOK {
				land++
			} else if !isLand && waterOK {
				water++
			} else {
				continue
			}
			seen[pos] = true
		}
	}
	return land, water, ctx.Err()
}
