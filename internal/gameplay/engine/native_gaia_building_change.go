package engine

import (
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// recordNativeGaiaBuildingChange implements GaiaController::HandleBuildingChange.
// Call at actual shared insertion/removal, not when projecting a command/menu.
// It owns and validates the entire cache before publishing either cache or city.
func recordNativeGaiaBuildingChange(s *State, city *City, id string, delta int32, r *rules.RuntimeRules) error {
	if !nativeGaiaProfileEnabled(r) {
		return nil
	}
	if s == nil || city == nil || delta != 1 && delta != -1 {
		return ErrNativeSourceFrameUnavailable
	}
	if r.NativeWorldUnion == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	kind := ""
	for _, row := range r.NativeWorldUnion.Objects {
		if row.Gaia == nil {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		if row.Gaia.BuildingID != id {
			continue
		}
		switch row.ID {
		case "ENDGAME_POWER_SATELLITE":
			kind = "satellite"
		case "ENDGAME_GAIA_COMPUTER":
			// Source compares satellite first, independently of DB order.
			if kind != "satellite" {
				kind = "mainframe"
			}
		}
	}
	if kind == "" {
		return nil
	}
	n := nationForID(s, nationForPlayer(*s, city.OwnerID))
	if n == nil || n.NativeEconomy == nil || n.NativeEconomy.Gaia == nil || n.NativeEconomy.RulesHash != s.Rules.ContentHash {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	next := cloneNativeNationEconomy(n.NativeEconomy)
	p := next.Gaia
	if err := validateNativeGaiaControllerState(p); err != nil {
		return err
	}
	if kind == "satellite" {
		p.Satellites += delta
		if err := validateNativeGaiaControllerState(p); err != nil {
			return err
		}
		if err := recomputeNativeGaiaCoverage(*s, city.OwnerID, p, r); err != nil {
			return err
		}
	} else {
		p.Mainframes += delta
	}
	if err := validateNativeGaiaControllerState(p); err != nil {
		return err
	}
	if delta < 0 {
		trial := *s
		trial.Nations = append([]Nation(nil), s.Nations...)
		nationForID(&trial, n.ID).NativeEconomy = next
		ready, err := nativeGaiaCanStartCountdown(trial, city.OwnerID, r)
		if err != nil {
			return err
		}
		if !ready {
			p.CompletedTurn = -1
		}
	}
	var buildings []Building
	if kind == "satellite" && delta > 0 {
		count := 0
		buildings = make([]Building, 0, len(city.Buildings))
		for _, b := range city.Buildings {
			if b.ID == id {
				count++
				continue
			}
			buildings = append(buildings, b)
		}
		if count != 1 {
			return fmt.Errorf("source satellite launch requires exactly one actual inserted building")
		}
	}
	n.NativeEconomy = next
	if buildings != nil {
		city.Buildings = buildings
	}
	return nil
}

// State.Overlays contains the server's physical installations, including their
// owner, source-bound improvement identity and pending/completed lifetime.
// Terrain DB bits alone are NOT installation instances. Coverage deduplicates
// normalized positions, unlike source occurrence iteration used for RNG draws.
func recomputeNativeGaiaCoverage(s State, actor string, p *NativeGaiaControllerState, r *rules.RuntimeRules) error {
	if r.NativeWorldUnion == nil || r.NativeWorldUnion.GaiaTowers == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	var tower, satellite *rules.NativeGaiaObjectGetters
	for _, row := range r.NativeWorldUnion.Objects {
		if row.ID == "ENDGAME_PROCESSING_TOWER" {
			tower = row.Gaia
		}
		if row.ID == "ENDGAME_POWER_SATELLITE" {
			satellite = row.Gaia
		}
	}
	if tower == nil || satellite == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	radius := int(tower.MinRadius)
	if p.Satellites > satellite.MinNeeded && tower.MaxRadius > tower.MinRadius {
		if satellite.MaxNeeded <= satellite.MinNeeded {
			return fmt.Errorf("source Gaia radius has invalid satellite interval")
		}
		ratio := float64(p.Satellites-satellite.MinNeeded) / float64(satellite.MaxNeeded-satellite.MinNeeded)
		radius += int(math.Ceil(math.Min(1, ratio) * float64(tower.MaxRadius-tower.MinRadius)))
	}
	if radius < 0 || radius > 64 {
		return fmt.Errorf("source Gaia radius exceeds supported iterator bound")
	}
	centers := []Tile{}
	for _, overlay := range s.Overlays {
		if overlay.OwnerID != actor || !completedNativeGaiaTower(overlay, r) {
			continue
		}
		tile, ok := tileByID(s, overlay.TileID)
		if !ok {
			return ErrNativeSourceFrameUnavailable
		}
		centers = append(centers, tile)
	}
	if len(centers) > math.MaxInt16 {
		return fmt.Errorf("source Gaia tower count overflows")
	}
	p.Towers = int32(len(centers))
	p.Coverage = 0
	if len(centers) == 0 {
		return nil
	}
	if s.Topology == nil || s.Topology.Width <= 0 || s.Topology.Height <= 0 || s.Topology.Width > math.MaxInt32/s.Topology.Height {
		return ErrNativeSourceFrameUnavailable
	}
	covered := map[[2]int]bool{}
	for _, center := range centers {
		for dy := -radius; dy <= radius; dy++ {
			for dx := -radius; dx <= radius; dx++ {
				if dx*dx+dy*dy > radius*radius {
					continue
				}
				point, valid := s.coordinate(center.X+dx, center.Y+dy)
				if valid {
					covered[point] = true
				}
			}
		}
	}
	p.Coverage = float32(len(covered)) / float32(s.Topology.Width*s.Topology.Height)
	return nil
}

func nativeGaiaSatellite(r *rules.RuntimeRules, id string) bool {
	if r == nil || r.NativeWorldUnion == nil {
		return false
	}
	for _, row := range r.NativeWorldUnion.Objects {
		if row.ID == "ENDGAME_POWER_SATELLITE" && row.Gaia != nil && row.Gaia.BuildingID == id {
			return true
		}
	}
	return false
}
