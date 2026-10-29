package retail

import (
	"context"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"
)

type RallyDecision struct{ Value, Known, Estimated bool }
type RallyPosition struct {
	X, Y  int
	Known bool
}
type RallyAgent struct {
	ID              string
	Dead            bool
	Units           int64
	Position        RallyPosition
	PositionFilled  RallyDecision // current observed cell fullness, not this army's size
	MinimumMovement *int64        // actual current top-level member minimum, not future capacity
}
type RallyAssessment struct {
	Complete RallyDecision
	Work     uint64
}
type RallyPartner struct {
	AgentID         string
	Known           bool
	DistanceSquared int64
	Countermove     RallyDecision
	Work            uint64
}
type rallyCell struct{ x, y int }

func validateRallyRoster(ctx context.Context, grid AnalysisGridConfig, agents []RallyAgent) error {
	if err := scheduleContext(ctx); err != nil {
		return err
	}
	if _, _, err := analysisGridDimensions(grid); err != nil {
		return err
	}
	if grid.Resolution != 1 || len(agents) > MaxAnalysisGridCells {
		return fmt.Errorf("rally requires bounded exact public geometry/roster")
	}
	seen := make(map[string]bool, len(agents))
	for _, agent := range agents {
		if err := ctx.Err(); err != nil {
			return err
		}
		if strings.TrimSpace(agent.ID) == "" || !utf8.ValidString(agent.ID) || seen[agent.ID] || agent.Units < 0 || agent.Units > 12 || !agent.Dead && agent.Units == 0 {
			return fmt.Errorf("invalid/duplicate rally resource")
		}
		seen[agent.ID] = true
		if agent.Position.Known {
			if agent.Position.X < 0 || agent.Position.Y < 0 || agent.Position.X >= grid.Width || agent.Position.Y >= grid.Height {
				return fmt.Errorf("rally position outside pinned geometry")
			}
		} else if agent.Position.X != 0 || agent.Position.Y != 0 {
			return fmt.Errorf("unknown rally position carries coordinates")
		}
		if agent.PositionFilled.Estimated && !agent.PositionFilled.Known {
			return fmt.Errorf("unknown rally fullness cannot certify an estimate")
		}
		if agent.MinimumMovement != nil && (*agent.MinimumMovement < 0 || *agent.MinimumMovement > math.MaxInt32) {
			return fmt.Errorf("invalid current rally movement minimum")
		}
	}
	return ctx.Err()
}

// AssessRallyCompletion fixes AI-040's self-position lookup and narrow counts.
// Each live army needs min(3, all OTHER live armies) actual neighbors, with at
// most one unfilled position. Prepared sparse cell counts cost O(n), not n²;
// unavailable own geometry/fullness remains unknown and estimates are labelled.
func AssessRallyCompletion(ctx context.Context, grid AnalysisGridConfig, agents []RallyAgent) (result RallyAssessment, err error) {
	defer func() {
		if err == nil && ctx != nil {
			if cancelled := ctx.Err(); cancelled != nil {
				result = RallyAssessment{}
				err = cancelled
			}
		}
	}()
	if err := validateRallyRoster(ctx, grid, agents); err != nil {
		return RallyAssessment{}, err
	}
	result.Work = uint64(len(agents))
	positions := make(map[rallyCell]int)
	alive, unknown, full, fullCertain, partial, partialCertain := 0, 0, 0, 0, 0, 0
	for _, agent := range agents {
		if err := ctx.Err(); err != nil {
			return RallyAssessment{}, err
		}
		if agent.Dead {
			continue
		}
		alive++
		result.Work++
		if agent.Position.Known {
			positions[rallyCell{agent.Position.X, agent.Position.Y}]++
		} else {
			unknown++
		}
		if agent.PositionFilled.Known {
			if agent.PositionFilled.Value {
				full++
				if !agent.PositionFilled.Estimated {
					fullCertain++
				}
			} else {
				partial++
				if !agent.PositionFilled.Estimated {
					partialCertain++
				}
			}
		}
	}
	if alive <= 1 {
		result.Complete = RallyDecision{Value: true, Known: true}
		return result, nil
	}
	filled := RallyDecision{}
	if partial >= 2 {
		filled = RallyDecision{Known: true, Estimated: partialCertain < 2}
	} else if alive-full <= 1 {
		filled = RallyDecision{Value: true, Known: true, Estimated: fullCertain < alive-1}
	}
	needed := min(3, alive-1)
	adjacentKnown := true
	for _, agent := range agents {
		if err := ctx.Err(); err != nil {
			return RallyAssessment{}, err
		}
		if agent.Dead {
			continue
		}
		result.Work++
		if !agent.Position.Known {
			adjacentKnown = false
			continue
		}
		neighbors := 0
		var seen [8]rallyCell
		count := 0
		for dx := -1; dx <= 1; dx++ {
			for dy := -1; dy <= 1; dy++ {
				if dx == 0 && dy == 0 {
					continue
				}
				result.Work++
				x, y := agent.Position.X+dx, agent.Position.Y+dy
				if grid.WrapX {
					if x < 0 {
						x += grid.Width
					} else if x >= grid.Width {
						x -= grid.Width
					}
				}
				if grid.WrapY {
					if y < 0 {
						y += grid.Height
					} else if y >= grid.Height {
						y -= grid.Height
					}
				}
				if x < 0 || y < 0 || x >= grid.Width || y >= grid.Height || x == agent.Position.X && y == agent.Position.Y {
					continue
				}
				cell := rallyCell{x, y}
				duplicate := false
				for index := 0; index < count; index++ {
					if seen[index] == cell {
						duplicate = true
						break
					}
				}
				if duplicate {
					continue
				}
				seen[count] = cell
				count++
				neighbors += positions[cell]
			}
		}
		if neighbors >= needed {
			continue
		}
		if neighbors+unknown < needed {
			result.Complete = RallyDecision{Known: true}
			return result, nil
		}
		adjacentKnown = false
	}
	if filled.Known && !filled.Value {
		result.Complete = filled
	} else if adjacentKnown && filled.Known {
		result.Complete = filled
	}
	return result, nil
}
func rallyDistanceSquared(grid AnalysisGridConfig, a, b RallyPosition) int64 {
	dx, dy := int64(a.X-b.X), int64(a.Y-b.Y)
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	if grid.WrapX {
		dx = min(dx, int64(grid.Width)-dx)
	}
	if grid.WrapY {
		dy = min(dy, int64(grid.Height)-dy)
	}
	return dx*dx + dy*dy
}

// SelectRallyPartner ports RallyTroops's SAME full/partial preference before
// distance, preserving first historical-list ties. Army size (not cell fullness)
// selects the preference. GetRounds<=1 is a safe direct current-cost comparison:
// zero-distance is0 rounds; nonzero distance with0 MP cannot divide/narrow.
func SelectRallyPartner(ctx context.Context, grid AnalysisGridConfig, agents []RallyAgent, sourceID string) (result RallyPartner, err error) {
	defer func() {
		if err == nil && ctx != nil {
			if cancelled := ctx.Err(); cancelled != nil {
				result = RallyPartner{}
				err = cancelled
			}
		}
	}()
	if err := validateRallyRoster(ctx, grid, agents); err != nil {
		return RallyPartner{}, err
	}
	result.Work = uint64(len(agents))
	source := -1
	for index, agent := range agents {
		if err := ctx.Err(); err != nil {
			return RallyPartner{}, err
		}
		result.Work++
		if agent.ID == sourceID && !agent.Dead {
			source = index
			break
		}
	}
	if source < 0 {
		return RallyPartner{}, fmt.Errorf("rally source is not a live committed resource")
	}
	first := agents[source]
	same := false
	others := 0
	for index, agent := range agents {
		if err := ctx.Err(); err != nil {
			return RallyPartner{}, err
		}
		result.Work++
		if index == source || agent.Dead {
			continue
		}
		others++
		same = same || (agent.Units < 12) == (first.Units < 12)
	}
	if others == 0 {
		result.Known = true
		return result, nil
	}
	if !first.Position.Known {
		return result, nil
	}
	selected := -1
	var distance int64
	for index, agent := range agents {
		if err := ctx.Err(); err != nil {
			return RallyPartner{}, err
		}
		result.Work++
		if index == source || agent.Dead || same && (agent.Units < 12) != (first.Units < 12) {
			continue
		}
		if !agent.Position.Known {
			return RallyPartner{Work: result.Work}, nil
		}
		squared := rallyDistanceSquared(grid, first.Position, agent.Position)
		if selected < 0 || squared < distance {
			selected = index
			distance = squared
		}
	}
	result.AgentID = agents[selected].ID
	result.Known = true
	result.DistanceSquared = distance
	if distance == 0 {
		result.Countermove = RallyDecision{Value: true, Known: true}
	} else if first.MinimumMovement != nil {
		result.Countermove = RallyDecision{Value: 100*math.Sqrt(float64(distance)) <= float64(*first.MinimumMovement), Known: true}
	}
	return result, nil
}
