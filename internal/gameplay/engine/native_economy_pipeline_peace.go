package engine

import (
	"context"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const NativePlayerPeaceVersion = "ctp2-source-player-peace-v1"

// PlayHap caches the GLOBAL overseas amount and an ALREADY-per-city war amount
// before all city callbacks. Units born/moved later do not rewrite this history.
type NativePlayerPeaceState struct {
	Version       string  `json:"version"`
	OwnerID       string  `json:"owner_id"`
	RulesHash     string  `json:"rules_hash"`
	Turn          int     `json:"turn"`
	Overseas      float64 `json:"overseas"`
	WarDiscontent float64 `json:"war_discontent"`
}

func (p *NativePlayerPeaceState) UnmarshalJSON(raw []byte) error {
	type plain NativePlayerPeaceState
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	*p = NativePlayerPeaceState(next)
	return nil
}
func nativePipeline(runtime *rules.RuntimeRules) bool {
	return runtime != nil && runtime.NativeEconomy != nil && runtime.NativeEconomy.PipelineVersion == rules.NativeEconomicPipelineV1
}
func validateNativePlayerPeace(state State, nation Nation) error {
	p := nation.NativeEconomy
	if p == nil || p.Peace == nil {
		return nil
	}
	peace := p.Peace
	if peace.Version != NativePlayerPeaceVersion || peace.OwnerID != p.OwnerID || peace.RulesHash != state.Rules.ContentHash || peace.Turn < p.CreatedTurn || peace.Turn > state.Phase.Turn {
		return fmt.Errorf("invalid native player peace binding")
	}
	for _, v := range []float64{peace.Overseas, peace.WarDiscontent} {
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 1<<53 {
			return fmt.Errorf("invalid native player peace amount")
		}
	}
	return nil
}
func captureNativePlayerPeace(i *NativeEconomicInspector, actor string, g map[string]float64) (*NativePlayerPeaceState, error) {
	return captureNativePlayerPeaceContext(context.Background(), i, actor, g)
}
func captureNativePlayerPeaceContext(ctx context.Context, i *NativeEconomicInspector, actor string, g map[string]float64) (*NativePlayerPeaceState, error) {
	overseas, war, err := i.ownPeaceTerms(ctx, actor, g)
	if err != nil {
		return nil, err
	}
	return &NativePlayerPeaceState{Version: NativePlayerPeaceVersion, OwnerID: actor, RulesHash: i.state.Rules.ContentHash, Turn: i.state.Phase.Turn, Overseas: overseas * float64(max(1, ownedCityCount(i.state, actor))), WarDiscontent: war}, nil
}
