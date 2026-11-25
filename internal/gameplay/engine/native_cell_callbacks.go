package engine

import (
	"context"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func (p *nativeCellObjectsContext) bestRoad(ctx context.Context, tileID, actor string) (string, error) {
	if ctx == nil {
		return "", fmt.Errorf("source road read requires context")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	index, err := p.cell(tileID)
	if err != nil {
		return "", err
	}
	owned, ok := p.advances[actor]
	if !ok {
		return "", ErrNativeEconomyUnavailable
	}
	best := ""
	lowest := math.MaxInt32
	for _, record := range p.runtime.NativePublicWorks.Records {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if record.Class&(rules.NativePublicWorksClassRoad|rules.NativePublicWorksClassOceanRoad) == 0 {
			continue
		}
		effect, applicable, err := currentNativeImprovementEffect(p.runtime, record.ID, p.state.Tiles[index].Terrain)
		if err != nil {
			return "", err
		}
		if !applicable || effect.EnableAdvance != "" && !owned[effect.EnableAdvance] || effect.MovementCost == nil {
			continue
		}
		if lowest < *effect.MovementCost {
			continue
		}
		lowest = *effect.MovementCost
		best = record.ID
	}
	return best, nil
}
func (p *nativeCellObjectsContext) setCityRoad(ctx context.Context, tileID, actor string) error {
	if err := nativeCellMutationContext(ctx, p.state); err != nil {
		return err
	}
	id, err := p.bestRoad(ctx, tileID, actor)
	if err != nil {
		return err
	}
	if id == "" {
		return nil
	}
	return p.insertDBImprovement(ctx, tileID, id)
}

// AI-103: original RemoveDBImprovement(type) ignores type and removes EVERY DB
// record, skipping other records' border teardown in CutImprovements. Remove
// exactly one requested record so each caller can run its own real consequences.
// This primitive deliberately does not invent SetEnv/movement/cost callbacks.
func removeNativeCellDBImprovement(ctx context.Context, state *State, runtime *rules.RuntimeRules, tileID, id string) error {
	if err := nativeCellMutationContext(ctx, state); err != nil {
		return err
	}
	p, err := prepareNativeCellObjects(state, runtime)
	if err != nil {
		return err
	}
	return p.removeDBImprovement(ctx, tileID, id)
}
func (p *nativeCellObjectsContext) removeDBImprovement(ctx context.Context, tileID, id string) error {
	if err := nativeCellMutationContext(ctx, p.state); err != nil {
		return err
	}
	if _, known := p.records[id]; !known {
		return fmt.Errorf("native deletion requires actual DB record")
	}
	index, err := p.cell(tileID)
	if err != nil {
		return err
	}
	objects := cloneNativeCellObjects(p.state.Tiles[index].NativeCellObjects)
	for n := len(objects.Objects) - 1; n >= 0; n-- {
		object := objects.Objects[n]
		if object.Kind == NativeCellObjectDBImprovement && object.ID == id {
			objects.Objects = append(objects.Objects[:n], objects.Objects[n+1:]...)
			break
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	p.state.Tiles[index].NativeCellObjects = objects
	return nil
}

// Actual source AddTradeRoute/DelTradeRoute callbacks for an already-owned
// ordinary trial. Caller owns route birth/path admission and final publication.
// For a path batch, prepareNativeCellObjects ONCE and reuse its methods.
func InsertNativeCellTradeRoute(ctx context.Context, state *State, runtime *rules.RuntimeRules, tileID, id string) error {
	return mutateNativeCellPoolObject(ctx, state, runtime, tileID, NativeCellObjectTradeRoute, id, true)
}
func DeleteNativeCellTradeRoute(ctx context.Context, state *State, runtime *rules.RuntimeRules, tileID, id string) error {
	return mutateNativeCellPoolObject(ctx, state, runtime, tileID, NativeCellObjectTradeRoute, id, false)
}
func InsertNativeCellTerrainImprovement(ctx context.Context, state *State, runtime *rules.RuntimeRules, tileID, id string) error {
	return mutateNativeCellPoolObject(ctx, state, runtime, tileID, NativeCellObjectTerrainImprovement, id, true)
}
func DeleteNativeCellTerrainImprovement(ctx context.Context, state *State, runtime *rules.RuntimeRules, tileID, id string) error {
	return mutateNativeCellPoolObject(ctx, state, runtime, tileID, NativeCellObjectTerrainImprovement, id, false)
}
func mutateNativeCellPoolObject(ctx context.Context, state *State, runtime *rules.RuntimeRules, tileID string, kind NativeCellObjectKind, id string, insert bool) error {
	if err := nativeCellMutationContext(ctx, state); err != nil {
		return err
	}
	p, err := prepareNativeCellObjects(state, runtime)
	if err != nil {
		return err
	}
	return p.mutatePoolObject(ctx, tileID, kind, id, insert)
}
func (p *nativeCellObjectsContext) mutatePoolObject(ctx context.Context, tileID string, kind NativeCellObjectKind, id string, insert bool) error {
	if err := nativeCellMutationContext(ctx, p.state); err != nil {
		return err
	}
	index, err := p.cell(tileID)
	if err != nil {
		return err
	}
	if !validNativeCellObjectID(id) {
		return fmt.Errorf("invalid source pool object")
	}
	switch kind {
	case NativeCellObjectTradeRoute:
		if !p.routes[id] {
			return fmt.Errorf("source route callback missing pool object")
		}
	case NativeCellObjectTerrainImprovement:
		if p.improvements[id] != tileID {
			return fmt.Errorf("source improvement callback missing pool object")
		}
	default:
		return fmt.Errorf("pool callback cannot insert DB record")
	}
	object := NativeCellObject{Kind: kind, ID: id}
	objects := cloneNativeCellObjects(p.state.Tiles[index].NativeCellObjects)
	env := cloneNativeCellEnvironment(p.state.Tiles[index].NativeEnvironment)
	found := -1
	for i, candidate := range objects.Objects {
		if candidate == object {
			found = i
			break
		}
	}
	if insert {
		if found < 0 {
			objects.Objects = append(objects.Objects, object)
		} else if kind == NativeCellObjectTerrainImprovement {
			return fmt.Errorf("duplicate terrain improvement insertion")
		}
	} else if found >= 0 {
		objects.Objects = append(objects.Objects[:found], objects.Objects[found+1:]...)
	}
	any := false
	for _, candidate := range objects.Objects {
		any = any || candidate.Kind == kind
	}
	if kind == NativeCellObjectTradeRoute {
		if any {
			env.Movement |= rules.NativeMoveTrade
		} else {
			env.Movement &^= rules.NativeMoveTrade
		}
	} else {
		env.Categories.HasImprovement = any
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	p.state.Tiles[index].NativeCellObjects = objects
	p.state.Tiles[index].NativeEnvironment = env
	return nil
}
