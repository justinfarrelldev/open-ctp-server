package retail

import (
	"context"
	"fmt"
)

type rallyProgressLink struct{ previous, next string }

// Replays the source std::list iterator/promote operations with indexed links.
// Work counts node/advance operations, independent of public map dimensions.
func replayRallyPassProgress(ctx context.Context, source []string, advances []RallyPassAdvance) (order []string, cursor, completedPairs int, work uint64, err error) {
	if err = scheduleContext(ctx); err != nil {
		return
	}
	if len(source) > MaxRallyPassAgents || len(advances) > len(source) {
		err = fmt.Errorf("rally cursor replay exceeds bound")
		return
	}
	links := make(map[string]rallyProgressLink, len(source))
	head := ""
	for index, id := range source {
		if err = ctx.Err(); err != nil {
			return
		}
		work++
		if !validRallyPassID(id) {
			err = fmt.Errorf("invalid source rally slot")
			return
		}
		if _, duplicate := links[id]; duplicate {
			err = fmt.Errorf("duplicate source rally slot")
			return
		}
		link := rallyProgressLink{}
		if index > 0 {
			link.previous = source[index-1]
		} else {
			head = id
		}
		if index+1 < len(source) {
			link.next = source[index+1]
		}
		links[id] = link
	}
	current := head
	for _, advance := range advances {
		if err = ctx.Err(); err != nil {
			return
		}
		work++
		if current == "" || advance.PrimaryID != current {
			err = fmt.Errorf("rally progress skipped its historical cursor")
			return
		}
		if advance.DeadSkip {
			if advance.PartnerID != "" || advance.Promote {
				err = fmt.Errorf("invalid dead rally cursor advance")
				return
			}
			current = links[current].next
			continue
		}
		partner, known := links[advance.PartnerID]
		if !known || advance.PrimaryID == advance.PartnerID {
			err = fmt.Errorf("rally progress has invalid partner")
			return
		}
		completedPairs++
		if advance.Promote && head != advance.PartnerID {
			work += 4
			if partner.previous != "" {
				previous := links[partner.previous]
				previous.next = partner.next
				links[partner.previous] = previous
			}
			if partner.next != "" {
				next := links[partner.next]
				next.previous = partner.previous
				links[partner.next] = next
			}
			first := links[head]
			first.previous = advance.PartnerID
			links[head] = first
			partner.previous = ""
			partner.next = head
			links[advance.PartnerID] = partner
			head = advance.PartnerID
		}
		current = links[advance.PrimaryID].next
	}
	cursor = -1
	for id := head; id != ""; {
		if err = ctx.Err(); err != nil {
			return
		}
		work++
		if len(order) >= len(source) {
			err = fmt.Errorf("cyclic rally cursor replay")
			return
		}
		link, known := links[id]
		if !known {
			err = fmt.Errorf("missing rally replay link")
			return
		}
		if id == current {
			cursor = len(order)
		}
		order = append(order, id)
		id = link.next
	}
	if current == "" {
		cursor = len(order)
	}
	if len(order) != len(source) || cursor < 0 {
		err = fmt.Errorf("rally replay lost source slot/cursor")
	}
	return
}
