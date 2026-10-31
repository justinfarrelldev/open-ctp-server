package visibility

import (
	"context"
	"encoding/json"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

// Normal human/AI quotes share the exact pure canonical guard. Candidate targets
// were already authorized by this observer; no hidden protections are queried.
func nativeNuclearActionQuotes(ctx context.Context, state engine.State, p Projection, actor string, actions []ActionProjection) []ActionProjection {
	if p.Rules == nil || p.Rules.NativeNuclearAttack == nil {
		return actions
	}
	var prepared *engine.NativeNuclearAttackPreflight
	var err error
	if state.Phase.Mode == "hybrid" && state.Policy.Stage != "conflict" {
		err = engine.ErrPhaseRestricted
	} else {
		prepared, err = engine.PrepareNativeNuclearAttack(ctx, state, actor)
	}
	if err != nil {
		out := actions[:0]
		for _, a := range actions {
			if a.Command != engine.CommandNuclearAttack {
				out = append(out, a)
			}
		}
		return out
	}
	cities := map[string]string{}
	for _, city := range p.Cities {
		if !city.Stale && city.OwnerID != actor {
			cities[city.TileID] = city.ID
		}
	}
	out := actions[:0]
	for _, a := range actions {
		if a.Command != engine.CommandNuclearAttack {
			out = append(out, a)
			continue
		}
		var old struct {
			UnitID       string `json:"unit_id"`
			TargetTileID string `json:"target_tile_id"`
		}
		if json.Unmarshal(a.Payload, &old) != nil {
			continue
		}
		request := engine.NativeNuclearAttackRequest{UnitID: old.UnitID, TargetCityID: cities[old.TargetTileID], TargetTileID: old.TargetTileID}
		if prepared.Check(ctx, request) != nil {
			continue
		}
		a.Payload, _ = json.Marshal(request)
		a.Fields = []string{"unit_id", "target_city_id", "target_tile_id"}
		out = append(out, a)
	}
	return out
}
