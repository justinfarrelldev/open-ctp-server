package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

// CityInfluenceWork is an audited mechanics-dispatch work classification, NOT
// request authorization. Unknown commands conservatively retain full refresh.
// DependencyChecked still refreshes on ACTUAL city/geometry/topology/claim
// changes, including captures or source callbacks behind any command family.
type CityInfluenceWork string

const (
	CityInfluenceDependencyChecked CityInfluenceWork = "city-dependencies"
	CityInfluenceConservativeWorld CityInfluenceWork = "world"
)

func CommandCityInfluenceWork(kind string) (CityInfluenceWork, bool) {
	switch kind {
	case CommandNoop, CommandQueueProduction, CommandCancelProduction, CommandEditProduction, CommandRushBuy, CommandSellBuilding, CommandSetSpecialists, CommandSetGovernor, CommandRenameCity,
		CommandSetGovernment, CommandSetScienceRate, CommandSetPublicWorksRate, CommandSetSocialPolicy, CommandSetReadiness, CommandSetResearch, CommandSetResearchGoal, CommandSetResearchObjectGoal, CommandActivateGaia,
		CommandSetMovementOrder, CommandCancelMovementOrder, CommandArmyCreate, CommandArmyJoin, CommandArmyLeave, CommandFortify, CommandSleep, CommandWake, CommandMoveUnit, CommandDisband, CommandEmbark, CommandDisembark, CommandGiftUnit, CommandSpaceLaunch, CommandUpgradeUnit,
		CommandSetWar, CommandEstablishContact, CommandCancelResearchStop, CommandProposeAgreement, CommandRespondAgreement, CommandCounterAgreement, CommandThreatenAgreement, CommandRespondThreat, CommandSetEmbargo, CommandDiplomaticFollowThrough,
		CommandEstablishEmbassy, CommandSoothsaying, CommandCauseUnhappiness, CommandInciteRevolution, CommandIndulgenceSales, CommandSlaveUprising, CommandStealTechnology, CommandConvertCity, CommandSlaveRaid, CommandSettlerSlaveRaid, CommandCreateFranchise, CommandInvestigateCity, CommandAdvertise, CommandThrowParty, CommandAssassinateRuler, CommandExpel, CommandInjoin, CommandReform, CommandUndergroundRailway, CommandSue, CommandPirateTrade, CommandCreateTradeRoute:
		return CityInfluenceDependencyChecked, true
	case CommandFoundCity, CommandDisbandCity, CommandCombat, CommandBombard, CommandNuclearAttack, CommandPlantNuke, CommandBioTerror, CommandNanoTerror, CommandPlague, CommandCreatePark, CommandPillage, CommandTerraform, CommandBuildImprovement, CommandCancelTerraform, CommandPass, CommandRoundComplete, CommandEndGame, CommandResolveWorldUnion, CommandLeaveGame, CommandTakeoverAI:
		return CityInfluenceDependencyChecked, true
	default:
		return CityInfluenceConservativeWorld, false
	}
}

type cityInfluenceDependency struct {
	id, owner, center        string
	intRadius, squaredRadius int
}
type cityInfluenceTileDependency struct {
	id, owner, influence string
	x, y                 int
}

type cityInfluenceDependencies struct {
	cities      []cityInfluenceDependency
	tiles       []cityInfluenceTileDependency
	topology    topology.Grid
	hasTopology bool
}

func cityInfluenceTileInput(tile Tile) cityInfluenceTileDependency {
	return cityInfluenceTileDependency{id: tile.ID, owner: tile.OwnerID, influence: tile.InfluenceCityID, x: tile.X, y: tile.Y}
}

func cityInfluenceInput(city City, r *rules.RuntimeRules) cityInfluenceDependency {
	row := cityInfluenceDependency{id: city.ID, owner: city.OwnerID, center: city.TileID}
	if r != nil && r.CityTerritory != nil {
		size := r.CityTerritory.SizeForPopulation(city.Population)
		row.intRadius, row.squaredRadius = size.IntRadius, size.SquaredRadius
	}
	return row
}
func captureCityInfluenceDependencies(s State, r *rules.RuntimeRules) cityInfluenceDependencies {
	// Own exact scalar dependencies: callbacks may mutate trial backing slices.
	// Terrain/pollution/unit data are not consumed by refreshCityInfluence.
	rows := cityInfluenceDependencies{cities: make([]cityInfluenceDependency, len(s.Cities)), tiles: make([]cityInfluenceTileDependency, len(s.Tiles))}
	for i, city := range s.Cities {
		rows.cities[i] = cityInfluenceInput(city, r)
	}
	for i, tile := range s.Tiles {
		rows.tiles[i] = cityInfluenceTileInput(tile)
	}
	if s.Topology != nil {
		rows.topology = *s.Topology
		rows.hasTopology = true
	}
	return rows
}
func (before cityInfluenceDependencies) unchanged(after State, r *rules.RuntimeRules) bool {
	if len(before.cities) != len(after.Cities) || len(before.tiles) != len(after.Tiles) || (after.Topology != nil) != before.hasTopology {
		return false
	}
	if after.Topology != nil && *after.Topology != before.topology {
		return false
	}
	for i, tile := range after.Tiles {
		if before.tiles[i] != cityInfluenceTileInput(tile) {
			return false
		}
	}
	for i, city := range after.Cities {
		if before.cities[i] != cityInfluenceInput(city, r) {
			return false
		}
	}
	return true
}
