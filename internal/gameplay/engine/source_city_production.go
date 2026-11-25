package engine

import (
	"fmt"
	"math"
	"sort"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// cityYieldForProduction is shared by ordinary queue execution and the
// current-rate inspector. Readiness is charged before materials, as in
// Player::BeginTurnProduction. Disbanding remains with annual readiness.
func cityYieldForProduction(state State, city City, runtime *rules.RuntimeRules) (Yield, error) {
	yield, err := cityYieldWithRuntime(state, city, runtime)
	if err != nil || !sourceCityCollectionSelected(runtime) || yield.Production <= 0 {
		return yield, err
	}
	nation := nationForID(&state, nationForPlayer(state, city.OwnerID))
	if nation == nil {
		return yield, nil
	}
	owners := playerIDsForNation(state, nation.ID)
	cost := readinessSupportCost(state, *nation, owners, runtime) - nation.FranchiseProduction
	if cost <= 0 {
		return yield, nil
	}
	type cityProduction struct {
		id         string
		production int
	}
	producing := []cityProduction{{city.ID, yield.Production}}
	total := yield.Production
	for _, other := range state.Cities {
		if other.ID == city.ID || !owners[other.OwnerID] {
			continue
		}
		value, err := cityYieldWithRuntime(state, other, runtime)
		if err != nil {
			return Yield{}, err
		}
		if value.Production > 0 {
			if value.Production > math.MaxInt-total {
				return Yield{}, fmt.Errorf("production support budget overflow")
			}
			total += value.Production
			producing = append(producing, cityProduction{other.ID, value.Production})
		}
	}
	cost = min(cost, total)
	percent := float64(cost) / float64(total)
	sort.Slice(producing, func(i, j int) bool { return producing[i].id < producing[j].id })
	remaining := cost
	for i, next := range producing {
		paid := readinessProductionShare(next.production, remaining, percent, i == len(producing)-1)
		if next.id == city.ID {
			yield.Production -= paid
			break
		}
		remaining -= paid
	}
	return yield, nil
}

func readinessProductionShare(production, remaining int, percent float64, last bool) int {
	if !last {
		remaining = min(remaining, int(math.Ceil(float64(production)*percent)))
	}
	return max(0, min(production, remaining))
}
