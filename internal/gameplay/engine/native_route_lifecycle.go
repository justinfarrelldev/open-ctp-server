package engine

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type CreateNativeTradeRoutePayload struct {
	SourceCityID      string `json:"source_city_id"`
	DestinationCityID string `json:"destination_city_id"`
	GoodID            string `json:"good_id"`
}

func (p *CreateNativeTradeRoutePayload) UnmarshalJSON(raw []byte) error {
	type plain CreateNativeTradeRoutePayload
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	*p = CreateNativeTradeRoutePayload(next)
	return nil
}

func (p *TradeRoute) UnmarshalJSON(raw []byte) error {
	type plain TradeRoute
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	*p = TradeRoute(next)
	return nil
}

const nativeRouteKeyMask uint64 = 0x0fffffff // ObjPool.h23–27; never recycle a live/history identity.

type NativeTradeLifecycleState struct {
	Version  string   `json:"version"`
	RouteIDs []string `json:"route_ids"`
}
type NativeResourceRoute struct {
	Version      string                 `json:"version"`
	OwnerID      string                 `json:"owner_id"`
	PayingForID  string                 `json:"paying_for_id"`
	Active       bool                   `json:"active"`
	GoldInReturn int32                  `json:"gold_in_return"`
	Path         []string               `json:"path"`
	Directions   []SourceRouteDirection `json:"directions"`
	Waypoints    []string               `json:"waypoints"`
}

func (p *NativeTradeLifecycleState) UnmarshalJSON(raw []byte) error {
	type plain NativeTradeLifecycleState
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	*p = NativeTradeLifecycleState(next)
	return nil
}
func (p *NativeResourceRoute) UnmarshalJSON(raw []byte) error {
	type plain NativeResourceRoute
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	*p = NativeResourceRoute(next)
	return nil
}
func cloneNativeResourceRoute(p *NativeResourceRoute) *NativeResourceRoute {
	if p == nil {
		return nil
	}
	next := *p
	next.Path = append([]string{}, p.Path...)
	next.Directions = append([]SourceRouteDirection{}, p.Directions...)
	next.Waypoints = append([]string{}, p.Waypoints...)
	return &next
}
func nativeRouteLifecycleSelected(rt *rules.RuntimeRules) bool {
	return nativeTradeEnabled(rt) && rt.NativeTradeRoutes.Lifecycle != nil && rt.NativeTradeRoutes.Lifecycle.Version == rules.NativeTradeLifecycleVersion
}
func prepareNativeTradeCityBirth(state State, city City, rt *rules.RuntimeRules) (*NativeTradeRouteState, error) {
	if !nativeRouteLifecycleSelected(rt) {
		return nil, nil
	}
	if err := nativeTradeHeader(state, rt); err != nil {
		return nil, err
	}
	if state.NativeSourcePreflight || city.ID == "" || city.NativeEconomy != nil {
		return nil, ErrNativeEconomyUnavailable
	}
	if _, exists := nativeTradeCity(state.NativeTradeRoutes, city.ID); exists {
		return nil, fmt.Errorf("native city route arrays already constructed")
	}
	next := cloneNativeTradeState(state.NativeTradeRoutes)
	next.Cities = append(next.Cities, NativeCityTradeRoster{CityID: city.ID, SourceRouteIDs: []string{}, DestinationRouteIDs: []string{}})
	sort.Slice(next.Cities, func(i, j int) bool { return next.Cities[i].CityID < next.Cities[j].CityID })
	return next, nil
}
func nativeRouteIdentity(sequence uint64) (string, error) {
	if sequence == 0 || sequence > nativeRouteKeyMask {
		return "", fmt.Errorf("native route identity exhausted")
	}
	return "native-route:" + strconv.FormatUint(sequence, 10), nil
}
func nativeRouteIdentitySequence(id string) (uint64, error) {
	if !strings.HasPrefix(id, "native-route:") {
		return 0, fmt.Errorf("invalid native route identity")
	}
	n, err := strconv.ParseUint(strings.TrimPrefix(id, "native-route:"), 10, 32)
	if err != nil {
		return 0, err
	}
	canonical, err := nativeRouteIdentity(n)
	if err != nil || canonical != id {
		return 0, fmt.Errorf("noncanonical native route identity")
	}
	return n, nil
}

// wonderutil BOOL_WNDR requires GLOBAL non-obsolescence, not only ownership.
// Missing relevant source rows are unknown; a later known active match may still
// decide true independently. Non-free owned wonders do not require those rows.
func nativeFreeTradeRoutes(state State, actor string, rt *rules.RuntimeRules) (bool, error) {
	if !nativeRouteLifecycleSelected(rt) {
		return false, ErrNativeEconomyUnavailable
	}
	var unavailable error
	for _, wonder := range state.Wonders {
		if wonder.OwnerID != actor || wonder.Destroyed {
			continue
		}
		free := false
		for _, id := range rt.NativeTradeRoutes.Lifecycle.FreeTradeWonderIDs {
			if wonder.ID == id {
				free = true
				break
			}
		}
		if !free {
			continue
		}
		if rt.NativeEconomy == nil || (rt.NativeEconomy.Version != rules.NativeEconomyVersion && rt.NativeEconomy.Version != rules.NativeEconomyVersionV2) {
			unavailable = errNativeWonderEffectUnavailable
			continue
		}
		if len(rt.NativeEconomy.Wonders) > 64 {
			return false, fmt.Errorf("source wonder bitset exceeds64 rows")
		}
		found := false
		for _, asset := range rt.NativeEconomy.Wonders {
			if asset.ID != wonder.ID {
				continue
			}
			found = true
			obsolete, err := nativeSourceWonderObsolete(state, asset.ObsoleteBy)
			if err != nil {
				unavailable = err
				break
			}
			if !obsolete {
				return true, nil
			}
			break
		}
		if !found {
			unavailable = errNativeWonderEffectUnavailable
		}
	}
	return false, unavailable
}
func nativeRouteCaps(state State, actor string, rt *rules.RuntimeRules) (int32, int32, error) {
	nation := nationForID(&state, nationForPlayer(state, actor))
	if nation == nil {
		return 0, 0, ErrNativeEconomyUnavailable
	}
	for _, cap := range rt.NativeTradeRoutes.Lifecycle.Governments {
		if cap.ID == nation.GovernmentID {
			return cap.MaxOutgoing, cap.MaxIncoming, nil
		}
	}
	return 0, 0, fmt.Errorf("native source route government unavailable")
}

func validateNativeRouteLifecycle(state State, rt *rules.RuntimeRules) error {
	p := state.NativeTradeRoutes
	if !nativeRouteLifecycleSelected(rt) {
		if p != nil && p.Lifecycle != nil {
			return fmt.Errorf("unselected native route lifecycle")
		}
		for _, route := range state.TradeRoutes {
			if route.Native != nil {
				return fmt.Errorf("unselected native route object")
			}
		}
		return nil
	}
	if p == nil || p.Lifecycle == nil || p.Lifecycle.Version != rules.NativeTradeLifecycleVersion || p.Lifecycle.RouteIDs == nil {
		return ErrNativeEconomyUnavailable
	}
	if p.NextRouteSequence == 0 || p.NextRouteSequence > nativeRouteKeyMask+1 {
		return fmt.Errorf("invalid native route highwater")
	}
	routes := make(map[string]TradeRoute, len(state.TradeRoutes))
	used := map[string]int64{}
	expectedCells := map[string]map[string]bool{}
	for _, route := range state.TradeRoutes {
		n, err := nativeRouteIdentitySequence(route.ID)
		if err != nil || n >= p.NextRouteSequence {
			return fmt.Errorf("native route outside birth highwater")
		}
		if _, exists := routes[route.ID]; exists {
			return fmt.Errorf("duplicate native route")
		}
		routes[route.ID] = route
		data := route.Native
		source, sourceKnown := cityByID(state, route.SourceCityID)
		dest, destKnown := cityByID(state, route.DestinationCityID)
		if data == nil || data.Version != rules.NativeTradeLifecycleVersion || !sourceKnown || !destKnown || source.ID == dest.ID || data.OwnerID != source.OwnerID || data.PayingForID == "" || data.GoldInReturn < 0 || data.Path == nil || len(data.Path) < 2 || len(data.Path) > MaxAIPhysicalBodyUnits || data.Directions == nil || len(data.Directions) != len(data.Path)-1 || data.Waypoints == nil || len(data.Waypoints) != 2 || data.Waypoints[0] != source.TileID || data.Waypoints[1] != dest.TileID || data.Path[0] != source.TileID || data.Path[len(data.Path)-1] != dest.TileID || route.TransportCost < 1 || int64(route.TransportCost) > math.MaxInt32 {
			return fmt.Errorf("invalid native resource route object")
		}
		if _, known := nativeTraderActor(p, data.PayingForID); !known {
			return ErrNativeEconomyUnavailable
		}
		value, err := SourceResourceTradeValue(state, dest.ID, route.GoodID)
		if err != nil || int64(route.Gold) != int64(value) {
			return fmt.Errorf("native route value outside retained resource history")
		}
		used[data.PayingForID] += int64(route.TransportCost)
		if used[data.PayingForID] > math.MaxInt32 {
			return fmt.Errorf("native used freight overflow")
		}
		for index, id := range data.Path {
			tile, known := tileByID(state, id)
			if !known {
				return fmt.Errorf("native path references absent cell")
			}
			if index == 0 {
				continue
			}
			before, _ := tileByID(state, data.Path[index-1])
			direction := data.Directions[index-1]
			if int(direction) >= len(sourceRouteOffsets) {
				return fmt.Errorf("invalid native path direction")
			}
			offset := sourceRouteOffsets[direction]
			x, y := before.X+offset[0], before.Y+offset[1]
			if state.Topology != nil {
				var ok bool
				x, y, ok = state.Topology.Normalize(x, y)
				if !ok {
					return fmt.Errorf("native path leaves world")
				}
			}
			if x != tile.X || y != tile.Y {
				return fmt.Errorf("native path lost source direction identity")
			}
			if expectedCells[id] == nil {
				expectedCells[id] = map[string]bool{}
			}
			expectedCells[id][route.ID] = true
		}
	}
	seen := map[string]bool{}
	for _, id := range p.Lifecycle.RouteIDs {
		if seen[id] {
			return fmt.Errorf("duplicate source all-routes reference")
		}
		seen[id] = true
		if _, known := routes[id]; !known {
			return fmt.Errorf("source pool route reference absent")
		}
	}
	if len(seen) != len(routes) {
		return fmt.Errorf("source all-routes array incomplete")
	}
	for _, actor := range p.Actors {
		if int64(actor.UsedTransportPoints) != used[actor.PlayerID] {
			return fmt.Errorf("native route payer/freight ledger diverged")
		}
	}
	cities := map[string]bool{}
	for _, row := range p.Cities {
		city, known := cityByID(state, row.CityID)
		if !known || cities[row.CityID] || row.SourceRouteIDs == nil || row.DestinationRouteIDs == nil || city.NativeEconomy == nil || city.NativeEconomy.Goods == nil {
			return fmt.Errorf("invalid native city endpoint array")
		}
		cities[row.CityID] = true
		selling, buying := map[string]int64{}, map[string]int64{}
		for _, list := range []struct {
			ids      []string
			outgoing bool
		}{{row.SourceRouteIDs, true}, {row.DestinationRouteIDs, false}} {
			refs := map[string]bool{}
			for _, id := range list.ids {
				route, exists := routes[id]
				if !exists || refs[id] || list.outgoing && route.SourceCityID != row.CityID || !list.outgoing && route.DestinationCityID != row.CityID {
					return fmt.Errorf("invalid native city route reference")
				}
				refs[id] = true
				if list.outgoing {
					selling[route.GoodID]++
				} else {
					buying[route.GoodID]++
				}
			}
		}
		for _, resource := range city.NativeEconomy.Goods.Resources {
			if selling[resource.ID] != int64(resource.Selling) || buying[resource.ID] != int64(resource.Buying) {
				return fmt.Errorf("native endpoint/resource counter mismatch")
			}
		}
	}
	if len(cities) != len(state.Cities) {
		return fmt.Errorf("native city endpoint birth missing")
	}
	for _, route := range state.TradeRoutes {
		s, _ := nativeTradeCity(p, route.SourceCityID)
		d, _ := nativeTradeCity(p, route.DestinationCityID)
		if !containsString(p.Cities[s].SourceRouteIDs, route.ID) || !containsString(p.Cities[d].DestinationRouteIDs, route.ID) {
			return fmt.Errorf("native route missing endpoint callback")
		}
	}
	for _, tile := range state.Tiles {
		if tile.NativeCellObjects == nil {
			return ErrNativeEconomyUnavailable
		}
		found := map[string]bool{}
		for _, object := range tile.NativeCellObjects.Objects {
			if object.Kind == NativeCellObjectTradeRoute {
				if !expectedCells[tile.ID][object.ID] || found[object.ID] {
					return fmt.Errorf("native route cell membership stale")
				}
				found[object.ID] = true
			}
		}
		if len(found) != len(expectedCells[tile.ID]) {
			return fmt.Errorf("native route path not registered in cells")
		}
	}
	return nil
}

// The caller owns final transaction publication; this helper owns an isolated
// trial so cancellation/late source callbacks never expose route/ID/freight prefixes.
func createNativeResourceRouteContext(ctx context.Context, state *State, actor string, payload CreateNativeTradeRoutePayload, rt *rules.RuntimeRules) error {
	if ctx == nil || state == nil || state.NativeSourcePreflight {
		return ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if !nativeRouteLifecycleSelected(rt) || rt.ContentHash != state.Rules.ContentHash {
		return ErrNativeEconomyUnavailable
	}
	if err := nativeTradeHeader(*state, rt); err != nil {
		return err
	}
	if err := validateNativeRouteLifecycle(*state, rt); err != nil {
		return err
	}
	source, known := cityByID(*state, payload.SourceCityID)
	if !known || source.OwnerID != actor {
		return nativeTradeRejected("source_unavailable", "native resource source unavailable")
	}
	dest, known := cityByID(*state, payload.DestinationCityID)
	if !known || dest.ID == source.ID {
		return nativeTradeRejected("destination_unavailable", "native resource destination unavailable")
	}
	good := -1
	for n, row := range source.NativeEconomy.Goods.Resources {
		if row.ID == payload.GoodID {
			good = n
			break
		}
	}
	if good < 0 {
		return fmt.Errorf("native resource requires explicit pinned good")
	}
	supply := source.NativeEconomy.Goods.Resources[good]
	if supply.Collecting <= supply.Selling {
		return nativeTradeRejected("resource_unavailable", "native resource unavailable; retarget tail required")
	}
	outgoing, incoming, err := nativeRouteCaps(*state, actor, rt)
	if err != nil {
		return err
	}
	si, _ := nativeTradeCity(state.NativeTradeRoutes, source.ID)
	di, _ := nativeTradeCity(state.NativeTradeRoutes, dest.ID)
	if int64(len(state.NativeTradeRoutes.Cities[si].SourceRouteIDs)) >= int64(outgoing) || int64(len(state.NativeTradeRoutes.Cities[di].DestinationRouteIDs)) >= int64(incoming) {
		return nativeTradeRejected("route_cap", "source government route cap reached")
	}
	path, err := FindNativeTradePath(ctx, *state, actor, []string{source.TileID, dest.TileID})
	if err != nil {
		if errors.Is(err, ErrNativeTradeNoPath) {
			return &nativeTradeBodyRejection{code: "no_path", message: err.Error(), cause: err}
		}
		return err
	}
	ai, known := nativeTraderActor(state.NativeTradeRoutes, actor)
	if !known {
		return ErrNativeEconomyUnavailable
	}
	nation := nationForID(state, nationForPlayer(*state, actor))
	if nation == nil {
		return ErrNativeEconomyUnavailable
	}
	used := int64(state.NativeTradeRoutes.Actors[ai].UsedTransportPoints) + int64(path.TransportCost)
	if used > math.MaxInt32 {
		return nativeTradeRejected("transport_capacity", "native trade transport capacity exceeded")
	}
	if used > int64(nation.TradeTransportPoints) {
		free, err := nativeFreeTradeRoutes(*state, actor, rt)
		if err != nil {
			return err
		}
		if !free {
			return nativeTradeRejected("transport_capacity", "native trade transport capacity exceeded")
		}
	}
	value, err := SourceResourceTradeValue(*state, dest.ID, payload.GoodID)
	if err != nil {
		return err
	}
	id, err := nativeRouteIdentity(state.NativeTradeRoutes.NextRouteSequence)
	if err != nil {
		return err
	}
	next, err := canonicalClone(*state)
	if err != nil {
		return err
	}
	copyAIObservationTrace(&next, *state)
	data := &NativeResourceRoute{Version: rules.NativeTradeLifecycleVersion, OwnerID: actor, PayingForID: actor, Path: append([]string{}, path.Path...), Directions: append([]SourceRouteDirection{}, path.Directions...), Waypoints: []string{source.TileID, dest.TileID}}
	water := false
	for _, id := range path.Path[1:] {
		water = water || isWaterTerrain(EffectiveTerrain(next, id))
	}
	next.TradeRoutes = append(next.TradeRoutes, TradeRoute{ID: id, SourceCityID: source.ID, DestinationCityID: dest.ID, GoodID: payload.GoodID, Gold: int(value), TransportCost: path.TransportCost, CrossesWater: water, Native: data})
	next.NativeTradeRoutes.NextRouteSequence++
	next.NativeTradeRoutes.Lifecycle.RouteIDs = append(next.NativeTradeRoutes.Lifecycle.RouteIDs, id)
	next.NativeTradeRoutes.Cities[si].SourceRouteIDs = append(next.NativeTradeRoutes.Cities[si].SourceRouteIDs, id)
	next.NativeTradeRoutes.Cities[di].DestinationRouteIDs = append(next.NativeTradeRoutes.Cities[di].DestinationRouteIDs, id)
	ns, _ := cityByID(next, source.ID)
	nd, _ := cityByID(next, dest.ID)
	ns.NativeEconomy.Goods.Resources[good].Selling++
	nd.NativeEconomy.Goods.Resources[good].Buying++
	next.NativeTradeRoutes.Actors[ai].UsedTransportPoints = int32(used)
	cells, err := prepareNativeCellObjects(&next, rt)
	if err != nil {
		return err
	}
	for _, tile := range path.Path[1:] {
		if err := cells.mutatePoolObject(ctx, tile, NativeCellObjectTradeRoute, id, true); err != nil {
			return err
		}
	}
	if err := validateNativeRouteLifecycle(next, rt); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	*state = next
	return nil
}
