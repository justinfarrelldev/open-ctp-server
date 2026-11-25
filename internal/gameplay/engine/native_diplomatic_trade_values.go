package engine

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// An owned snapshot of Foreigner::BeginTurn + UpdateAttributes' trade pass.
// Includes the actor's own slot; Core.Peers deliberately excludes that slot.
// Source0 is outside the source's normal-slot reset loop, not an invented0.
type NativeDiplomaticTradeValue struct {
	PlayerID        string `json:"player_id"`
	TradeValue      *int32 `json:"trade_value,omitempty"`
	GoldFromTribute int32  `json:"gold_from_tribute"`
}

func (p *NativeDiplomaticTradeValue) UnmarshalJSON(raw []byte) error {
	type plain NativeDiplomaticTradeValue
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeDiplomaticTradeValue(next)
	return nil
}
func cloneNativeDiplomaticTradeValues(rows *[]NativeDiplomaticTradeValue) *[]NativeDiplomaticTradeValue {
	if rows == nil {
		return nil
	}
	next := append([]NativeDiplomaticTradeValue{}, (*rows)...)
	for n := range next {
		next[n].TradeValue = copyMapValue(next[n].TradeValue)
	}
	return &next
}
func computeNativeDiplomaticTradeValues(ctx context.Context, s State, r *rules.RuntimeRules, actor string) ([]NativeDiplomaticTradeValue, error) {
	if ctx == nil || s.NativeSourcePreflight {
		return nil, ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if r == nil || r.ContentHash != s.Rules.ContentHash {
		return nil, ErrNativeDiplomaticParticipantUnavailable
	}
	cohort, err := nativeDiplomaticParticipantCohort(s)
	if err != nil {
		return nil, err
	}
	rows := []NativeDiplomaticTradeValue{}
	index := map[string]int{}
	for _, player := range cohort {
		if *player.NativeIndex == 0 {
			continue
		}
		index[player.ID] = len(rows)
		rows = append(rows, NativeDiplomaticTradeValue{PlayerID: player.ID})
	}
	if _, known := playerByIDValue(s, actor); !known {
		return nil, ErrNativeDiplomaticParticipantUnavailable
	}
	if nativeRouteLifecycleSelected(r) {
		if err := nativeTradeHeader(s, r); err != nil {
			return nil, err
		}
	}
	ids, err := SourceActorCityRoster(s, actor)
	if err != nil {
		if errors.Is(err, ErrNativeEconomyUnavailable) {
			return rows, nil
		} // Missing history is UNKNOWN.
		return nil, err // Malformed retained source order is not an empty/unknown success.
	}
	if len(ids) > 0 && !nativeRouteLifecycleSelected(r) {
		return rows, nil
	}
	for n := range rows {
		zero := int32(0)
		rows[n].TradeValue = &zero
	}
	if len(ids) == 0 {
		return rows, nil
	} // Real empty own source array, not a census guess.
	routes := make(map[string]TradeRoute, len(s.TradeRoutes))
	for _, route := range s.TradeRoutes {
		routes[route.ID] = route
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		city, known := cityByID(s, id)
		if !known || city.OwnerID != actor {
			return nil, ErrNativeDiplomaticParticipantUnavailable
		}
		at, known := nativeTradeCity(s.NativeTradeRoutes, id)
		if !known {
			return nil, ErrNativeEconomyUnavailable
		}
		for _, routeID := range s.NativeTradeRoutes.Cities[at].SourceRouteIDs {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			route, known := routes[routeID]
			if !known || seen[routeID] || route.SourceCityID != id || route.Native == nil || route.Native.Version != rules.NativeTradeLifecycleVersion || route.Native.OwnerID != actor {
				return nil, fmt.Errorf("source attribute route outside actual own list")
			}
			seen[routeID] = true
			destination, known := cityByID(s, route.DestinationCityID)
			if !known {
				return nil, ErrNativeEconomyUnavailable
			}
			value, err := SourceResourceTradeValue(s, destination.ID, route.GoodID)
			if err != nil {
				return nil, err
			}
			if value < 0 || int64(route.Gold) != int64(value) {
				return nil, fmt.Errorf("source attribute route value contradicts retained distance history")
			}
			target, normal := index[destination.OwnerID]
			if !normal {
				player, known := playerByIDValue(s, destination.OwnerID)
				if !known || player.NativeIndex == nil || *player.NativeIndex != 0 {
					return nil, ErrNativeDiplomaticParticipantUnavailable
				}
				continue // No statement about the source0 slot's unreset accumulator.
			}
			total := rows[target].TradeValue
			if value > math.MaxInt32-*total {
				return nil, fmt.Errorf("source diplomatic trade value overflow")
			}
			*total += value
		}
	}
	return rows, nil
}
func validateNativeDiplomaticTradeValues(s State, p *NativeDiplomaticAttributeSummary) error {
	if p.TradeValues == nil {
		return nil
	}
	if *p.TradeValues == nil || len(*p.TradeValues) > rules.OriginalMaxPlayers-1 {
		return fmt.Errorf("invalid attribute trade cohort")
	}
	seen := map[string]bool{}
	last := 0
	for _, row := range *p.TradeValues {
		player, known := playerByIDValue(s, row.PlayerID)
		if !known || player.NativeIndex == nil || *player.NativeIndex <= last || seen[row.PlayerID] || row.GoldFromTribute != 0 || row.TradeValue != nil && *row.TradeValue < 0 {
			return fmt.Errorf("invalid retained attribute trade slot")
		}
		last = *player.NativeIndex
		seen[row.PlayerID] = true
	}
	return nil
}
