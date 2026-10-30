package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

type ResearchObjectGoalProjection struct {
	Database  string `json:"database"`
	RecordID  string `json:"record_id"`
	AdvanceID string `json:"advance_id"`
}
type ResearchGoalOptions struct {
	Advances []string
	Objects  []ResearchObjectGoalProjection
}

// ResearchGoalOptions prepares ONE owner/offer snapshot for every goal/alias,
// sharing last-unmet-chain results rather than rebuilding the entire DB for
// every advertisement. Returned IDs contain no foreign research intelligence.
// Menu ordering is presentation, not a controller/retail numeric choice order.
func (i *Inspector) ResearchGoalOptions(playerID string) ResearchGoalOptions {
	var out ResearchGoalOptions
	if i == nil || i.runtime == nil {
		return out
	}
	player, known := playerByIDValue(i.state, playerID)
	if !known {
		return out
	}
	nation := nationForID(&i.state, player.NationID)
	if nation == nil {
		return out
	}
	runtime := *i.runtime
	aliases := runtime.ResearchGoalAliasesVersion == rules.OriginalResearchGoalAliasesVersion
	if aliases && nation.ResearchOffers == nil {
		return out
	}
	var planner *nativeResearchGoalPlanner
	if nation.ResearchOffers != nil && runtime.ResearchOffers != nil {
		var err error
		planner, err = prepareNativeResearchGoals(*nation, runtime)
		if err != nil {
			return out
		}
	}
	eligible := map[string]bool{}
	owned := map[string]bool{}
	for _, id := range nation.Advances {
		owned[id] = true
	}
	for _, advance := range runtime.Advances {
		if advance.ID == nation.ResearchGoalID || owned[advance.ID] {
			continue
		}
		allowed := false
		if planner != nil {
			_, err := planner.next(advance.ID)
			allowed = err == nil
		} else {
			allowed = CanSetResearchGoal(*nation, runtime, advance.ID)
		}
		if allowed {
			out.Advances = append(out.Advances, advance.ID)
			eligible[advance.ID] = true
		}
	}
	if !aliases {
		return out
	}
	add := func(kind, id, advance string) {
		if eligible[advance] {
			out.Objects = append(out.Objects, ResearchObjectGoalProjection{Database: kind, RecordID: id, AdvanceID: advance})
		}
	}
	for _, advance := range runtime.Advances {
		add("advance", advance.ID, advance.ID)
	}
	for _, unit := range runtime.Units {
		if len(unit.Prerequisites) == 1 {
			add("unit", unit.ID, unit.Prerequisites[0])
		}
	}
	for _, item := range runtime.Production {
		if (item.Kind == "building" || item.Kind == "wonder") && len(item.Prerequisites) == 1 {
			add(item.Kind, item.ID, item.Prerequisites[0])
		}
	}
	for _, government := range runtime.Governments {
		add("government", government.ID, government.EnableAdvanceID)
	}
	return out
}
