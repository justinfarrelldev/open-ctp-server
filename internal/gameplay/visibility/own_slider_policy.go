package visibility

import (
	"context"
	"fmt"
	"maps"
	"sort"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

// SliderPolicyRead is only the observation used by the reset/search chooser;
// it is not a general viewer snapshot. The inspector remains private behind
// the owner-bound numeric forecast method.
type SliderPolicyRead struct {
	Projection Projection
	Rules      engine.ControllerRulesView
	Reference  *engine.NativeSourceCallbackReference
	inspector  *engine.Inspector
	actor      string
}

func ReadOwnSliderPolicy(state engine.State, actor string, ref engine.NativeSourceCallbackReference) (SliderPolicyRead, bool) {
	if ref.Actor != actor || (ref.Callback != engine.NativeSourceCallbackBeginSliders && ref.Callback != engine.NativeSourceCallbackSliderSearch) {
		return SliderPolicyRead{}, false
	}
	status := planningStatus(state, actor)
	// Queued management and barbarians have additional command filters.
	if status == PlanningStatusQueued || engine.IsBarbarianPlayer(state, actor) {
		return SliderPolicyRead{}, false
	}
	read, ok := prepareOwnPolicyInspection(state, actor)
	if !ok || read.frontier.Reference == nil || *read.frontier.Reference != ref {
		return SliderPolicyRead{}, false
	}
	p := Projection{
		ViewerPlayerID: actor, OwnNativeIdentity: read.owner.OwnNativeIdentity,
		OwnNativeParticipant: read.owner.OwnNativeParticipant, OwnNativeDiplomaticParticipant: read.owner.OwnNativeDiplomaticParticipant,
	}
	p.Turn, p.Revision, p.PlanningStatus = state.Phase.Turn, state.Revision, status
	p.Rules = &RulesProjection{ContentHash: state.Rules.ContentHash}
	nationID := nationForPlayer(state, actor)
	for _, nation := range state.Nations {
		if nation.ID == nationID {
			p.Rules.Governments, p.Rules.AI = read.inspector.SliderActionRules(nation.GovernmentID)
			p.Diplomacy = &DiplomacyProjection{GovernmentID: nation.GovernmentID, Workday: copyValue(nation.Workday), Wages: copyValue(nation.Wages), Rations: copyValue(nation.Rations)}
		}
	}
	readSliderCitiesAndForm(&p, state, actor, read)
	p.Contract = &ContractProjection{Version: viewerContractVersion}
	return SliderPolicyRead{Projection: p, Rules: read.rules, Reference: read.frontier.Reference, inspector: read.inspector, actor: actor}, true
}

// OwnEconomicForecast is the only query available through this read. The
// inspector holds the single admitted snapshot and never escapes to policy.
func (s *SliderPolicyRead) OwnEconomicForecast(ctx context.Context, request engine.OwnEconomicForecastRequest) (*engine.OwnEconomicForecast, error) {
	if s == nil || s.inspector == nil || request.PlayerID != s.actor {
		return nil, fmt.Errorf("slider forecast requires observed actor")
	}
	return s.inspector.OwnEconomicForecast(ctx, request)
}

func readSliderCitiesAndForm(p *Projection, state engine.State, actor string, read *ownPolicyInspection) {
	var out []CityProjection
	for _, n := range read.rows {
		id := state.Tiles[n].ID
		if read.visible[id] {
			continue
		}
		i, ok := read.memory[id]
		if !ok {
			continue
		}
		f := state.Fog[i]
		if f.CityID != "" && f.CityOwnerID == actor {
			out = append(out, CityProjection{ID: f.CityID, OwnerID: actor, Population: knownPopulation(f.CityPopulation), Observed: f.Turn, Stale: true})
		}
	}
	for _, c := range state.Cities {
		if c.OwnerID == actor && read.visible[c.TileID] {
			out = append(out, CityProjection{ID: c.ID, OwnerID: actor, Observed: state.Phase.Turn, Population: c.Population, Specialists: maps.Clone(c.Specialists), Yields: copyValue(&c.Yields), StoredFood: c.StoredFood, Queue: c.Queue})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	p.Cities = out

	if p.Diplomacy != nil && (controllerReplayAdvice(state, actor) || viewerCanAct(state, *p, actor)) {
		p.LegalActions = []ActionProjection{socialPolicyAction(*p, actor)}
	}
	// Queue presence affects only the ordinary form's heuristic example.
	// The economic reader consumes the census, never production entries.
	for i := range p.Cities {
		p.Cities[i].Queue = nil
	}
}
