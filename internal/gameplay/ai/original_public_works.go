package ai

import (
	"context"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type OriginalPublicWorksPolicy struct {
	hash    string
	reserve int64
	maxEval int
	road    float64
	tile    retail.TileImprovementPolicy
}

func (p *OriginalPublicWorksPolicy) CatalogHash() string {
	if p == nil {
		return ""
	}
	return p.hash
}
func (p *OriginalPublicWorksPolicy) Reserve() int64 {
	if p == nil {
		return 0
	}
	return p.reserve
}
func (p *OriginalPublicWorksPolicy) MaxEval() int {
	if p == nil {
		return 0
	}
	return p.maxEval
}
func (p *OriginalPublicWorksPolicy) RoadBonus() float64 {
	if p == nil {
		return 0
	}
	return p.road
}
func (p *OriginalPublicWorksPolicy) TilePolicy() retail.TileImprovementPolicy {
	if p == nil {
		return retail.TileImprovementPolicy{}
	}
	return p.tile
}
func (p *OriginalPublicWorksPolicy) Select(ctx context.Context, materials int64, goals []retail.PublicWorksGoal) (retail.PublicWorksPlan, error) {
	if p == nil {
		return retail.PublicWorksPlan{}, fmt.Errorf("public works needs pinned original policy")
	}
	return retail.SelectPublicWorks(ctx, goals, materials, p.reserve, p.maxEval)
}
func CompileOriginalPublicWorksPolicy(ctx context.Context, program *rules.OriginalAIProgram, strategy *rules.OriginalAIEffectiveRecord) (*OriginalPublicWorksPolicy, error) {
	if ctx == nil || program == nil || strategy == nil {
		return nil, fmt.Errorf("public works requires context/pinned program/active strategy")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strategy.CatalogHash() != program.ContentHash() {
		return nil, fmt.Errorf("foreign public works strategy provenance")
	}
	scalar := func(key string) (string, error) {
		raw, present := strategy.Scalar(key)
		if !present {
			return "", fmt.Errorf("active public works strategy lacks %s", key)
		}
		return raw, nil
	}
	p := &OriginalPublicWorksPolicy{hash: program.ContentHash()}
	for _, entry := range []struct {
		key    string
		target *float64
	}{{"RoadUtilityBonus", &p.road}, {"ImproveGrowthBonus", &p.tile.Growth}, {"ImproveSmallCityGrowthBonus", &p.tile.SmallCityGrowth}, {"ImproveProductionBonus", &p.tile.Production}, {"ImproveLargeCityProductionBonus", &p.tile.LargeCityProduction}, {"ImproveGoodBonus", &p.tile.Good}} {
		raw, err := scalar(entry.key)
		if err != nil {
			return nil, err
		}
		*entry.target, err = governorPolicyFloat(raw, entry.key)
		if err != nil {
			return nil, err
		}
	}
	raw, err := scalar("PublicWorksReserve")
	if err != nil {
		return nil, err
	}
	p.reserve, err = governorPolicyCount(raw, "PublicWorksReserve")
	if err != nil || p.reserve < 0 {
		return nil, fmt.Errorf("invalid native public works reserve")
	}
	raw, err = scalar("MaxEvalTileImprovements")
	if err != nil {
		return nil, err
	}
	count, err := governorPolicyCount(raw, "MaxEvalTileImprovements")
	if err != nil || count < 0 {
		return nil, fmt.Errorf("invalid native public works evaluation bound")
	}
	p.maxEval = int(count)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return p, nil
}
