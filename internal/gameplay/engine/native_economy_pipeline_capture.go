package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

// Called only at a real canonical ownership transition. It is NOT a new city
// or player constructor: birth, population debt, physical crime and ecology
// survive. Owner-dependent current getters wait for a real first-pass callback.
func transferNativeCityEconomy(state *State, city *City, runtime *rules.RuntimeRules, conquest bool, oldOwner string) {
	if runtime == nil {
		var err error
		runtime, err = runtimeRulesForState(*state)
		if err != nil {
			return
		}
	}
	if !nativePipeline(runtime) {
		return
	}
	removeNativeOwnedCity(state, oldOwner, city.ID)
	appendNativeOwnedCity(state, city.OwnerID, city.ID)
	if city.NativeEconomy == nil {
		return
	}
	p := cloneNativeCityEconomy(city.NativeEconomy)
	p.OwnerID = city.OwnerID
	p.OwnerTransition = true
	p.Evaluated = false
	p.ProductionKnown = false
	if p.Infection != nil {
		p.Infection.OwnerID = city.OwnerID
		p.Infection.BioTurns = 0
		p.Infection.NanoTurns = 0
		p.Infection.BioBy = -1
		p.Infection.NanoBy = -1
		p.Infection.Turn = state.Phase.Turn
	}
	p.Timed = 0
	if p.Capital != nil {
		p.Capital.OwnerID = city.OwnerID
	}
	if p.Ecology != nil {
		p.Ecology.OwnerID = city.OwnerID
	}
	if conquest {
		nation := nationForID(state, nationForPlayer(*state, city.OwnerID))
		if nation != nil {
			for _, g := range runtime.NativeEconomy.PipelineGovernments {
				if g.ID == nation.GovernmentID {
					p.ConquestDistress = g.ConquestDistress
					break
				}
			}
		}
	}
	city.NativeEconomy = p
}
