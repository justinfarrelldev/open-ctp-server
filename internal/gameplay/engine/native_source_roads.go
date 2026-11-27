package engine

import (
	"context"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

func nativeSourceRoadPrioritiesDue(round int32) bool { return round >= 0 && round%5 == 0 }

// CtpAi::BeginTurn's first ComputeRoadPriorities only appends to s_tiQueue.
// PlaceTileImprovements clears that scratch queue before recomputing; there is
// no reader in between, including the Gaia tower branch. Compute the retained
// road choices once, in the placement callback which actually emits events.
func (session *nativeSourceResolutionSession) checkRoadPriorities() (bool, error) {
	if err := session.check(); err != nil {
		return false, err
	}
	s := session.state
	ref, _, err := session.callbackDispatchAdmission().inputReference(session, NativeSourceCallbackBeginRoads)
	if err != nil {
		return false, err
	}
	if err := validateNativeDiplomaticParticipants(*s); err != nil {
		return false, err
	}
	row := nativeDiplomaticParticipantFor(s, session.actor)
	if row == nil || row.WorldUnion == nil || row.WorldUnion.LastCheck == nil {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	prior := row.WorldUnion.LastCheck
	if prior.FrameTurn != ref.FrameTurn || prior.Actor != ref.Actor || prior.EventActor != ref.EventActor || prior.EventSerial != ref.EventSerial || prior.PlayerRound != ref.PlayerRound || prior.ParticipantInvocation != ref.ParticipantInvocation || prior.FrameGeneration == math.MaxUint64 || prior.FrameGeneration+1 != ref.FrameGeneration {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	candidate := *s
	if err := session.callbackDispatchAdmission().ordinal(&candidate, NativeSourceCallbackBeginGaia); err != nil {
		return false, err
	}
	if err := session.pollContext(); err != nil {
		return false, err
	}
	s.NativeSourceTurn = candidate.NativeSourceTurn
	return true, nil
}

type nativeGovernorRoadCell struct {
	tile        Tile
	city, built bool
	offer       nativeGovernorWorksOffer
}

// Approximate CityAstar over current own land using the pinned topology and
// honest built-road facts. A governor city with an observed road connection
// already needn't pave a second route to its neighbor. Otherwise propose only
// missing interior links on a complete traversable path to another own city.
func nativeGovernorRoadGoals(ctx context.Context, s State, ids []string, cities map[string]*City, governed map[string]bool, cells map[[2]int]nativeGovernorRoadCell, utility float64) ([]retail.PublicWorksGoal, map[string]bool, error) {
	var goals []retail.PublicWorksGoal
	used := map[string]bool{}
	if s.Topology == nil || len(ids) < 2 || utility <= 0 {
		return goals, used, nil
	}
	centers := make(map[string][2]int, len(ids))
	for pos, cell := range cells {
		if cell.city {
			centers[cell.tile.ID] = pos
		}
	}
	for _, id := range ids {
		city := cities[id]
		origin, known := centers[city.TileID]
		if !known || !governed[id] {
			continue
		}
		// A completed link to one city must not prevent joining two
		// already connected clusters. Exclude the entire built component.
		connected := map[[2]int]bool{origin: true}
		queue := [][2]int{origin}
		for i := 0; i < len(queue); i++ {
			if err := ctx.Err(); err != nil {
				return nil, nil, err
			}
			pos := queue[i]
			for _, next := range s.Topology.Neighbors(pos[0], pos[1], false) {
				cell := cells[next]
				if !connected[next] && (cell.city || cell.built) {
					connected[next] = true
					queue = append(queue, next)
				}
			}
		}
		path, err := nativeGovernorRoadPath(ctx, s, cells, origin, connected)
		if err != nil {
			return nil, nil, err
		}
		for _, cell := range path {
			if cell.offer.index != 0 && !used[cell.tile.ID] {
				goals = append(goals, cell.offer.goal(cell.tile.ID, utility))
				used[cell.tile.ID] = true
			}
		}
	}
	return goals, used, nil
}

func nativeGovernorRoadPath(ctx context.Context, s State, cells map[[2]int]nativeGovernorRoadCell, origin [2]int, connected map[[2]int]bool) ([]nativeGovernorRoadCell, error) {
	queue := [][2]int{origin}
	parent := map[[2]int][2]int{origin: origin}
	for head := 0; head < len(queue); head++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		pos := queue[head]
		if !connected[pos] && cells[pos].city {
			path := []nativeGovernorRoadCell{cells[pos]}
			for pos != origin {
				pos = parent[pos]
				path = append(path, cells[pos])
			}
			// The origin's first missing segment wins equal utility ties.
			for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
				path[i], path[j] = path[j], path[i]
			}
			return path, nil
		}
		for _, next := range s.Topology.Neighbors(pos[0], pos[1], false) {
			_, known := cells[next]
			if !known {
				continue
			}
			if _, visited := parent[next]; !visited {
				parent[next] = pos
				queue = append(queue, next)
			}
		}
	}
	return nil, nil
}
