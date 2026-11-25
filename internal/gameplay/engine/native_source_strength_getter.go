package engine

import (
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"math"
)

// nativeSourceEmptyPreMapActor proves the own cached-map zero reductions from
// the actual BEFORE-map strength calculation, not merely today's empty roster
// after potential unit/city removals. Genuine untouched birth has no prior map.
func nativeSourceEmptyPreMapActor(state State, actor string, runtime *rules.RuntimeRules) error {
	cursor, err := nativeParticipantCursorFor(state, actor, runtime)
	if err != nil {
		return err
	}
	if cursor == nil || cursor.SourceRound == nil || cursor.Strengths == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if *cursor.SourceRound > 0 {
		records := cursor.Strengths.Records
		if len(records) == 0 || records[len(records)-1].Callback.PlayerRound != *cursor.SourceRound {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	for _, category := range []int{6, 10} {
		value, known, err := sourceLatestOwnStrength(state, actor, category, runtime)
		if err != nil {
			return err
		}
		if !known || value != 0 {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	return nil
}

// The current-round BEFORE-map source strengths must match actual own
// inputs. Category10 is total UNIT PRODUCTION COST, not a unit count.
func nativeSourcePreMapRosterInputs(state State, actor string, runtime *rules.RuntimeRules) error {
	cursor, err := nativeParticipantCursorFor(state, actor, runtime)
	if err != nil {
		return err
	}
	if cursor == nil || cursor.SourceRound == nil || *cursor.SourceRound < 1 || cursor.Strengths == nil || len(cursor.Strengths.Records) == 0 {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	records := cursor.Strengths.Records
	if records[len(records)-1].Callback.PlayerRound != *cursor.SourceRound {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	cities, err := SourceActorCityRoster(state, actor)
	if err != nil {
		return err
	}
	units, err := SourceActorUnitRoster(state, actor)
	if err != nil {
		return err
	}
	var cost int64
	for _, id := range units {
		unit, known := unitByID(state, id)
		if !known {
			return ErrNativePhysicalOrderUnknown
		}
		// Strengths and Map precede BuildFront. A genuine later production
		// writer must not retroactively change that cached pre-build census.
		if nativeSourceUnitProducedAfter(state, unit, records[len(records)-1].Callback) {
			continue
		}
		definition, known := runtime.Unit(unit.TypeID)
		if !known || definition.ProductionCost < 0 || int64(definition.ProductionCost) > math.MaxInt32-cost {
			return ErrNativeSourceFrameUnavailable
		}
		cost += int64(definition.ProductionCost)
	}
	for _, pair := range []struct {
		category int
		want     int64
	}{{6, int64(len(cities))}, {10, cost}} {
		value, known, err := sourceLatestOwnStrength(state, actor, pair.category, runtime)
		if err != nil {
			return err
		}
		if !known || int64(value) != int64(pair.want) {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	return nil
}

// sourceLatestOwnStrength reads an admitted actor's retained Strengths history,
// not the current world's units/cities/treasury. It is NOT an authorization to
// assemble foreign/global ranking facts for policy or a public projection.
//
// CTP-STRENGTH-001: SimpleDynArr::GetLast indexes [-1] on an empty constructor
// history. A genuine known-empty birth safely reads zero, matching the source
// GetTurnStrength empty-history convention. Absent history remains unknown;
// neither case writes a synthetic strength record or backfills a source turn.
func sourceLatestOwnStrength(state State, actor string, category int, runtime *rules.RuntimeRules) (int32, bool, error) {
	if category < 0 || category >= nativeStrengthCategoryCount {
		return 0, false, fmt.Errorf("invalid source strength category")
	}
	cursor, err := nativeParticipantCursorFor(state, actor, runtime)
	if err != nil {
		return 0, false, err
	}
	if cursor == nil || cursor.Strengths == nil {
		return 0, false, nil
	}
	// nativeParticipantCursorFor already validates the retained history.
	records := cursor.Strengths.Records
	if len(records) == 0 {
		// Once a Begin has advanced the source round, empty history is not
		// evidence of an untouched constructor. Never repair lost records.
		return 0, cursor.SourceRound != nil && *cursor.SourceRound == 0, nil
	}
	section := records[len(records)-1].Sections[category]
	if section.Value == nil {
		return 0, false, nil
	}
	return *section.Value, true, nil
}
