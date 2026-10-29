package retail

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type MapGoalPoint struct{ X, Y int }
type MapGoalDefinition struct {
	ID    string
	Types GoalTargetType
}
type MapGoalCount struct {
	GoalID string
	Count  int64
}

// True misc flags are authorized observed positive facts. False is absence of a
// contribution, NOT knowledge that no live hidden hut/choke point actually exists.
type MapGoalMiscObservation struct {
	X, Y                      int
	Choke, Hut, BasedOnMemory bool
}
type MapGoalTargetKind string

const (
	MapGoalSettle  MapGoalTargetKind = "settle"
	MapGoalExplore MapGoalTargetKind = "explore"
	MapGoalChoke   MapGoalTargetKind = "choke"
	MapGoalHut     MapGoalTargetKind = "hut"
)

type MapGoalTarget struct {
	GoalID        string
	Kind          MapGoalTargetKind
	X, Y          int
	BasedOnMemory bool
}
type MapGoalGenerationInput struct {
	Grid             AnalysisGridConfig
	Definitions      []MapGoalDefinition
	Active           []rules.OriginalAIGoalElement
	Existing         []MapGoalCount     // complete OWN live roster counts, not pending additions
	Explored         []MapGoalPoint     // complete monotonic OWN explored-cell set
	Settlements      []SettlementTarget // already selected/source ordered observer sites
	Misc             []MapGoalMiscObservation
	CivilizationZero bool // known OWN civilization identity, not controller type
}
type MapGoalGeneration struct {
	Targets []MapGoalTarget
	Work    int
}
type mapGoalWork struct {
	ctx    context.Context
	result MapGoalGeneration
}

func (w *mapGoalWork) step() error {
	if err := w.ctx.Err(); err != nil {
		return err
	}
	if w.result.Work >= MaxAnalysisGridWork {
		return fmt.Errorf("source map goal generation exceeds work bound")
	}
	w.result.Work++
	return nil
}
func (w *mapGoalWork) add(goal string, kind MapGoalTargetKind, x, y int, memory bool) error {
	if err := w.step(); err != nil {
		return err
	}
	if len(w.result.Targets) >= MaxAnalysisGridCells {
		return fmt.Errorf("source map goal queue exceeds target bound")
	}
	w.result.Targets = append(w.result.Targets, MapGoalTarget{GoalID: goal, Kind: kind, X: x, Y: y, BasedOnMemory: memory})
	return nil
}
func mapGoalName(id string) bool { return strings.TrimSpace(id) != "" && utf8.ValidString(id) }
func mapGoalPosition(config AnalysisGridConfig, x, y int) bool {
	return x >= 0 && y >= 0 && x < config.Width && y < config.Height
}
func admitMapGoalGeneration(ctx context.Context, input MapGoalGenerationInput) (map[string]MapGoalDefinition, map[string]int64, map[[2]int]bool, []MapGoalMiscObservation, error) {
	if input.Grid.Resolution != 1 {
		return nil, nil, nil, nil, fmt.Errorf("map goal creation needs native cell resolution")
	}
	if _, _, err := analysisGridDimensions(input.Grid); err != nil {
		return nil, nil, nil, nil, err
	}
	for _, size := range []int{len(input.Definitions), len(input.Active), len(input.Existing), len(input.Explored), len(input.Settlements), len(input.Misc)} {
		if size > MaxAnalysisGridCells {
			return nil, nil, nil, nil, fmt.Errorf("map goal frame exceeds bound")
		}
	}
	definitions := make(map[string]MapGoalDefinition, len(input.Definitions))
	for _, definition := range input.Definitions {
		if err := ctx.Err(); err != nil {
			return nil, nil, nil, nil, err
		}
		key := strings.ToLower(definition.ID)
		if !mapGoalName(definition.ID) || definition.Types&^allGoalTargetTypes != 0 {
			return nil, nil, nil, nil, fmt.Errorf("invalid map goal definition")
		}
		if _, duplicate := definitions[key]; duplicate {
			return nil, nil, nil, nil, fmt.Errorf("duplicate map goal definition")
		}
		definitions[key] = definition
	}
	active := make(map[string]bool)
	for _, budget := range input.Active {
		if err := ctx.Err(); err != nil {
			return nil, nil, nil, nil, err
		}
		key := strings.ToLower(budget.GoalID)
		if _, known := definitions[key]; !known || active[key] || !finite(budget.MaxEval) {
			return nil, nil, nil, nil, fmt.Errorf("invalid/missing/duplicate active map goal")
		}
		active[key] = true
	}
	counts := make(map[string]int64, len(input.Existing))
	for _, count := range input.Existing {
		if err := ctx.Err(); err != nil {
			return nil, nil, nil, nil, err
		}
		key := strings.ToLower(count.GoalID)
		if _, known := definitions[key]; !known || count.Count < 0 || count.Count > math.MaxInt32 {
			return nil, nil, nil, nil, fmt.Errorf("invalid map goal live count")
		}
		if _, duplicate := counts[key]; duplicate {
			return nil, nil, nil, nil, fmt.Errorf("duplicate map goal live count")
		}
		counts[key] = count.Count
	}
	explored := make(map[[2]int]bool, len(input.Explored))
	for _, point := range input.Explored {
		if err := ctx.Err(); err != nil {
			return nil, nil, nil, nil, err
		}
		if !mapGoalPosition(input.Grid, point.X, point.Y) {
			return nil, nil, nil, nil, fmt.Errorf("explored point outside pinned geometry")
		}
		explored[[2]int{point.X, point.Y}] = true
	}
	sites := make(map[[2]int]bool, len(input.Settlements))
	for _, site := range input.Settlements {
		if err := ctx.Err(); err != nil {
			return nil, nil, nil, nil, err
		}
		point := [2]int{site.X, site.Y}
		if !mapGoalPosition(input.Grid, site.X, site.Y) || !finite(site.Value) || sites[point] {
			return nil, nil, nil, nil, fmt.Errorf("invalid/duplicate selected settlement position")
		}
		sites[point] = true
	}
	misc := append([]MapGoalMiscObservation(nil), input.Misc...)
	positions := make(map[[2]int]bool, len(misc))
	for _, fact := range misc {
		if err := ctx.Err(); err != nil {
			return nil, nil, nil, nil, err
		}
		point := [2]int{fact.X, fact.Y}
		if !mapGoalPosition(input.Grid, fact.X, fact.Y) || positions[point] {
			return nil, nil, nil, nil, fmt.Errorf("invalid/duplicate observed misc map position")
		}
		positions[point] = true
	}
	sort.SliceStable(misc, func(i, j int) bool {
		if misc[i].X != misc[j].X {
			return misc[i].X < misc[j].X
		}
		return misc[i].Y < misc[j].Y
	})
	return definitions, counts, explored, misc, nil
}

// GenerateMapGoalTargets ports CtpAi's Settle -> Explore -> Misc call order.
// It returns source NEW-goal seeds, not persistent IDs/squads/tasks. Caller must
// supply complete owned counts/knowledge and identity-bound creation chronology.
// It never scans hidden canonical cells or certifies ordinary site legality.
func GenerateMapGoalTargets(ctx context.Context, input MapGoalGenerationInput) (MapGoalGeneration, error) {
	if err := scheduleContext(ctx); err != nil {
		return MapGoalGeneration{}, err
	}
	definitions, counts, explored, misc, err := admitMapGoalGeneration(ctx, input)
	if err != nil {
		return MapGoalGeneration{}, err
	}
	work := mapGoalWork{ctx: ctx}
	for _, budget := range input.Active {
		if err := work.step(); err != nil {
			return MapGoalGeneration{}, err
		}
		key := strings.ToLower(budget.GoalID)
		definition := definitions[key]
		if definition.Types&(GoalTargetSettleLand|GoalTargetSettleSea) == 0 {
			continue
		}
		// Native AddSettleTargets uses RAW MaxEval - live count, then truncation,
		// independently of the later scheduler per-city/floor/sint16 limit phase.
		amount := math.Trunc(budget.MaxEval - float64(counts[key]))
		if amount < math.MinInt32 || amount > math.MaxInt32 {
			return MapGoalGeneration{}, fmt.Errorf("settlement creation room exceeds source safe integer range")
		}
		room := int64(amount)
		for _, target := range input.Settlements {
			if room <= 0 {
				break
			}
			if err := work.step(); err != nil {
				return MapGoalGeneration{}, err
			}
			if target.Land && definition.Types&GoalTargetSettleLand != 0 || !target.Land && definition.Types&GoalTargetSettleSea != 0 {
				if err := work.add(definition.ID, MapGoalSettle, target.X, target.Y, target.BasedOnMemory); err != nil {
					return MapGoalGeneration{}, err
				}
				room--
			}
		}
	}
	if input.CivilizationZero {
		return work.result, nil
	}
	for _, budget := range input.Active {
		if err := work.step(); err != nil {
			return MapGoalGeneration{}, err
		}
		key := strings.ToLower(budget.GoalID)
		definition := definitions[key]
		if definition.Types&GoalTargetUnexplored == 0 || counts[key] > 0 {
			continue
		}
		for x := 0; x < input.Grid.Width; x += 5 {
			for y := 0; y < input.Grid.Height; y += 5 {
				if err := work.step(); err != nil {
					return MapGoalGeneration{}, err
				}
				if explored[[2]int{x, y}] {
					continue
				}
				if err := work.add(definition.ID, MapGoalExplore, x, y, false); err != nil {
					return MapGoalGeneration{}, err
				}
			}
		}
	}
	for _, budget := range input.Active {
		if err := work.step(); err != nil {
			return MapGoalGeneration{}, err
		}
		key := strings.ToLower(budget.GoalID)
		definition := definitions[key]
		if definition.Types&(GoalTargetGoodyHut|GoalTargetChokePoint) == 0 || counts[key] > 0 {
			continue
		}
		for _, fact := range misc {
			if err := work.step(); err != nil {
				return MapGoalGeneration{}, err
			}
			if fact.Choke && definition.Types&GoalTargetChokePoint != 0 {
				if err := work.add(definition.ID, MapGoalChoke, fact.X, fact.Y, fact.BasedOnMemory); err != nil {
					return MapGoalGeneration{}, err
				}
			}
			// AI-031: the source forgot this GoodyHut target-family guard.
			if fact.Hut && definition.Types&GoalTargetGoodyHut != 0 {
				if err := work.add(definition.ID, MapGoalHut, fact.X, fact.Y, fact.BasedOnMemory); err != nil {
					return MapGoalGeneration{}, err
				}
			}
		}
	}
	return work.result, nil
}
