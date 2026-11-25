package engine

import (
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const NativeGaiaControllerStateVersion = "ctp2-source-gaia-controller-v1"

// NativeGaiaControllerState is the actual serialized GaiaController cache.
// In particular Satellites counts launches: HandleBuildingChange removes the
// city's satellite building bit after incrementing it. A current-building
// census cannot recover this history. Nil old state must remain unknown.
type NativeGaiaControllerState struct {
	Version       string  `json:"version"`
	Mainframes    int32   `json:"mainframes"`
	Satellites    int32   `json:"satellites"`
	Towers        int32   `json:"towers"`
	Wonders       int32   `json:"wonders"`
	Coverage      float32 `json:"coverage"`
	CompletedTurn int32   `json:"completed_turn"`
}

func (p *NativeGaiaControllerState) UnmarshalJSON(raw []byte) error {
	type plain NativeGaiaControllerState
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	if err := validateNativeGaiaControllerState((*NativeGaiaControllerState)(&next)); err != nil {
		return err
	}
	*p = NativeGaiaControllerState(next)
	return nil
}

// No activation for old pins or partial optional native profiles. Selection
// requires all three actual source getter compartments before genuine birth.
func nativeGaiaProfileEnabled(r *rules.RuntimeRules) bool {
	if r == nil || r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || !nativePipeline(r) || r.NativeWorldUnion == nil {
		return false
	}
	found := 0
	for _, row := range r.NativeWorldUnion.Objects {
		if row.ID == "ENDGAME_PROCESSING_TOWER" || row.ID == "ENDGAME_GAIA_COMPUTER" || row.ID == "ENDGAME_POWER_SATELLITE" {
			if row.Gaia == nil {
				return false
			}
			found++
		}
	}
	return found == 3
}

func validateNativeGaiaControllerState(p *NativeGaiaControllerState) error {
	if p == nil {
		return nil
	}
	if p.Version != NativeGaiaControllerStateVersion || p.CompletedTurn < -1 || math.IsNaN(float64(p.Coverage)) || math.IsInf(float64(p.Coverage), 0) || p.Coverage < 0 || p.Coverage > 1 {
		return fmt.Errorf("invalid source Gaia controller cache")
	}
	for _, v := range []int32{p.Mainframes, p.Satellites, p.Towers, p.Wonders} {
		if v < 0 || v > math.MaxInt16 {
			return fmt.Errorf("source Gaia counter outside nonnegative signed16 range")
		}
	}
	return nil
}

// Pure source predicate, not command/callback admission. Preserve short-circuit
// order: an unreached missing getter is not a guessed zero or needed authority.
func nativeGaiaCanStartCountdown(s State, actor string, r *rules.RuntimeRules) (bool, error) {
	n := nationForID(&s, nationForPlayer(s, actor))
	if r == nil || r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || r.NativeWorldUnion == nil || n == nil || n.NativeEconomy == nil || n.NativeEconomy.OwnerID != actor || n.NativeEconomy.RulesHash != s.Rules.ContentHash || n.NativeEconomy.Gaia == nil {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	p := n.NativeEconomy.Gaia
	if err := validateNativeGaiaControllerState(p); err != nil {
		return false, err
	}
	object := func(id string) *rules.NativeWorldUnionObject {
		for i := range r.NativeWorldUnion.Objects {
			if r.NativeWorldUnion.Objects[i].ID == id {
				return &r.NativeWorldUnion.Objects[i]
			}
		}
		return nil
	}
	tower := object("ENDGAME_PROCESSING_TOWER")
	if tower == nil || tower.Gaia == nil {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	coverage := float64(0)
	if tower.MinCoverage != nil {
		coverage = *tower.MinCoverage
	}
	if float64(p.Coverage) < coverage || p.Towers < tower.Gaia.MinNeeded {
		return false, nil
	}
	mainframe := object("ENDGAME_GAIA_COMPUTER")
	if mainframe == nil || mainframe.Gaia == nil {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	if p.Mainframes < mainframe.Gaia.MinNeeded {
		return false, nil
	}
	satellite := object("ENDGAME_POWER_SATELLITE")
	if satellite == nil || satellite.Gaia == nil {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	return p.Satellites >= satellite.Gaia.MinNeeded, nil
}
