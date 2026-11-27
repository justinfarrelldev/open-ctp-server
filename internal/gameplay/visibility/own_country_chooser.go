package visibility

import (
	"sort"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

// ReadOwnCountryChooser projects only the dependencies of the entered chooser.
// Neither permission to change policy nor an ordinary command is inferred here.
func ReadOwnCountryChooser(state engine.State, actor string, ref engine.NativeSourceCallbackReference) (Projection, engine.ControllerRulesView, bool) {
	var zero engine.ControllerRulesView
	status := planningStatus(state, actor)
	if ref.Actor != actor || (ref.Callback != engine.NativeSourceCallbackGovernment && ref.Callback != engine.NativeSourceCallbackResearch) || status == PlanningStatusQueued || engine.IsBarbarianPlayer(state, actor) {
		return Projection{}, zero, false
	}
	read, ok := prepareOwnPolicyInspection(state, actor)
	if !ok || read.frontier.Reference == nil || *read.frontier.Reference != ref {
		return Projection{}, zero, false
	}
	p := Projection{
		ViewerPlayerID: actor, Turn: state.Phase.Turn, Revision: state.Revision, PlanningStatus: status,
		OwnNativeIdentity: read.owner.OwnNativeIdentity, OwnNativeParticipant: read.owner.OwnNativeParticipant,
		OwnNativeDiplomaticParticipant: read.owner.OwnNativeDiplomaticParticipant,
		Contract:                       &ContractProjection{Version: viewerContractVersion}, Rules: &RulesProjection{ContentHash: state.Rules.ContentHash},
	}
	nationID := nationForPlayer(state, actor)
	for _, n := range state.Nations {
		if n.ID != nationID {
			continue
		}
		canAct := controllerReplayAdvice(state, actor) || viewerCanAct(state, p, actor)
		if ref.Callback == engine.NativeSourceCallbackGovernment {
			if n.GovernmentID == "" {
				return Projection{}, zero, false
			}
			p.Diplomacy = &DiplomacyProjection{GovernmentID: n.GovernmentID}
			p.Research = &ResearchProjection{Advances: append([]string(nil), n.Advances...)}
			sort.Strings(p.Research.Advances)
			p.Rules.Governments = read.inspector.GovernmentChooserRules()
			p.Cities = countryGovernmentCensus(state, read)
			if canAct {
				p.LegalActions = appendGovernmentAdoptions(nil, p, actor)
				sort.Slice(p.LegalActions, func(i, j int) bool { return p.LegalActions[i].TargetID < p.LegalActions[j].TargetID })
			}
		} else {
			research := read.inspector.ResearchChooserFor(actor)
			p.Rules.Advances = research.Advances
			p.Rules.ResearchCommandsVersion = research.ResearchCommandsVersion
			p.Rules.ResearchStopsVersion = research.ResearchStopsVersion
			p.Rules.PlayerIndexVersion = research.PlayerIndexVersion
			p.Players = playerIdentities(state)
			p.Research = &ResearchProjection{TargetID: n.ResearchTargetID, NativeOffers: engine.SnapshotNativeResearchOffers(n), Available: research.Available}
			p.Diplomacy = &DiplomacyProjection{OwnResearchStops: read.inspector.OwnResearchStops(actor)}
			if canAct {
				p.LegalActions = append(p.LegalActions, researchActions(p, actor)...)
			}
		}
		return p, read.rules, true
	}
	return Projection{}, zero, false
}

// The chooser bounds the entire observed list before counting owned cities.
// Retain foreign headers in that bound but never inspect a hidden live city.
func countryGovernmentCensus(state engine.State, read *ownPolicyInspection) []CityProjection {
	var cities []CityProjection
	for _, row := range read.rows {
		id := state.Tiles[row].ID
		if i, ok := read.memory[id]; ok && !read.visible[id] {
			f := state.Fog[i]
			if f.CityID != "" {
				cities = append(cities, CityProjection{ID: f.CityID, OwnerID: f.CityOwnerID, Stale: true, Observed: f.Turn})
			}
		}
	}
	for _, c := range state.Cities {
		if read.visible[c.TileID] {
			cities = append(cities, CityProjection{ID: c.ID, OwnerID: c.OwnerID, Observed: state.Phase.Turn})
		}
	}
	sort.Slice(cities, func(i, j int) bool { return cities[i].ID < cities[j].ID })
	return cities
}
