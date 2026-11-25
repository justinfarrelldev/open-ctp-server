package ai

import (
	"context"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const StrategicFrameVersion = "ctp2-observed-strategic-frame-v1"

type StrategicEmpireSummary struct {
	CityCount       int64
	CityCountKnown  bool
	Population      int64
	PopulationKnown bool
	// These require source numeric city getters, not net/current Yield substitutes.
	NativeEconomyKnown bool
}
type StrategicFrame struct {
	Schema             string
	Identity           ControllerIdentity
	Revision           int64
	Turn               int
	WarCountKnown      bool
	Facts              retail.StrategicObservation
	Analysis           retail.AnalysisObservation
	AnalysisIncomplete bool
	// Sum of authorized observed public-type contributions, NOT a certificate
	// of the actual hostile maximum. An empty observed roster can estimate0
	// while hostile units remain unknown outside detection.
	ObservedThreatEstimate       int64
	ObservedSettledContinentSize *int64
	DemandBoundary               *StrategicDemandCache
	Empire                       StrategicEmpireSummary
	Missing                      []string
}

// ObserveStrategicFrame consumes only ordinary authorized DTOs plus explicitly
// retained OWN assessed demand. No global census, arbitrary relation booleans,
// transient combat-context stats, hidden city ranks, command or RNG authority.
func ObserveStrategicFrame(ctx context.Context, in ControllerInput, cache *StrategicDemandCache) (StrategicFrame, error) {
	var zero StrategicFrame
	if err := validateOwnedTransportInput(ctx, in); err != nil {
		return zero, err
	}
	p := in.Projection
	if p.Contract == nil || p.Contract.Version != 2 || p.Revision < 0 || p.Turn < 0 || p.Turn > math.MaxInt32 || len(p.Players) == 0 || len(p.Players) > 64 || len(p.Cities) > retail.MaxAnalysisGridCells {
		return zero, fmt.Errorf("incomplete strategic owner projection")
	}
	f := StrategicFrame{Schema: StrategicFrameVersion, Identity: in.Identity(), Revision: p.Revision, Turn: p.Turn, Facts: retail.StrategicObservation{ViewerID: p.ViewerPlayerID, Round: int64(p.Turn)}, Empire: StrategicEmpireSummary{PopulationKnown: true, CityCountKnown: true}}
	weapons, err := ObserveWeapons(ctx, p)
	if err != nil {
		return zero, err
	}
	force, err := ObserveAnalysisForces(ctx, p, 1)
	if err != nil {
		return zero, err
	}
	f.Analysis = retail.AnalysisObservation{ViewerID: p.ViewerPlayerID, Grid: force.Grid, Forces: force.Forces, Weapons: weapons}
	f.Analysis.Routes, err = ObserveAnalysisRoutes(ctx, p)
	if err != nil {
		return zero, err
	}
	alliedPacts := map[string]bool{}
	contacts := make(map[string]bool)
	war := make(map[string]bool)
	actors := make(map[string]bool, len(p.Players))
	for _, a := range p.Players {
		actors[a.ID] = true
	}
	if p.Diplomacy != nil {
		if len(p.Diplomacy.Relations) > 63 {
			return zero, fmt.Errorf("unbounded strategic contact roster")
		}
		for _, r := range p.Diplomacy.Relations {
			if err := ctx.Err(); err != nil {
				return zero, err
			}
			if !actors[r.TargetPlayerID] || r.TargetPlayerID == p.ViewerPlayerID || contacts[r.TargetPlayerID] {
				return zero, fmt.Errorf("invalid strategic contact roster")
			}
			contacts[r.TargetPlayerID] = true
			alliedPacts[r.TargetPlayerID] = r.AlliedPact
		}
		if wars := p.Diplomacy.OwnWars; wars != nil {
			if p.Rules.WarHistoryVersion != rules.OriginalWarHistoryVersion || wars.Version != rules.OriginalWarHistoryVersion || len(wars.Wars) > 63 {
				return zero, fmt.Errorf("unbound strategic own wars")
			}
			f.WarCountKnown = wars.Complete
			for _, w := range wars.Wars {
				if !actors[w.TargetPlayerID] || w.TargetPlayerID == p.ViewerPlayerID || war[w.TargetPlayerID] {
					return zero, fmt.Errorf("invalid strategic war roster")
				}
				war[w.TargetPlayerID] = true
			}
			f.Facts.AtWarCount = int64(len(war))
		}
	}
	if !f.WarCountKnown {
		f.Missing = append(f.Missing, "current-own-war-roster")
		f.Facts.Incomplete = true
	}
	byWeapon := make(map[string]retail.AnalysisWeapons, len(weapons))
	for _, w := range weapons {
		byWeapon[w.PlayerID] = w
	}
	hostile := map[string]bool{}
	regardUnknown := false
	var directed NativeDirectedEffectiveRegardObservation
	var incursions []retail.StrategicWarIncursion
	ownerCache := p.OwnNativeDiplomaticParticipant
	if ownerCache != nil && in.NativeProgram != nil {
		if p.Rules.NativeDiplomaticParticipantVersion != rules.NativeDiplomaticParticipantVersion {
			return zero, fmt.Errorf("unbound strategic diplomatic profile")
		}
		directed, err = prepareCanonicalDirectedEffectiveRegard(ctx, in, in.NativeProgram)
		if err != nil {
			return zero, err
		}
	}
	for _, a := range p.Players {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		w := byWeapon[a.ID]
		if a.ID == p.ViewerPlayerID {
			f.Facts.OwnNuclearCount = w.NuclearCount
			f.Analysis.Relations = append(f.Analysis.Relations, retail.AnalysisRelation{PlayerID: a.ID, Allied: true, Neutral: true})
			continue
		}
		f.Facts.Opponents = append(f.Facts.Opponents, retail.StrategicOpponent{PlayerID: a.ID, Contact: contacts[a.ID], Barbarian: a.IsBarbarian, NuclearCount: w.NuclearCount, Complete: w.Complete})
		var regard *int64
		if value, ok := directed.values[a.ID]; ok {
			regard = &value
		}
		relation, known, err := strategicMapRelation(ctx, a.ID, contacts[a.ID], f.WarCountKnown, war[a.ID], regard, alliedPacts[a.ID])
		if err != nil {
			return zero, err
		}
		if contacts[a.ID] && !known {
			regardUnknown = true
			f.AnalysisIncomplete = true
		}
		hostile[a.ID] = relation.Contact && !relation.Neutral
		f.Analysis.Relations = append(f.Analysis.Relations, relation)
		if war[a.ID] {
			row := retail.StrategicWarIncursion{PlayerID: a.ID, Barbarian: a.IsBarbarian}
			if directed.values != nil {
				if peer := diplomacy.ParticipantPeerFor(&ownerCache.Core, a.ID); peer != nil {
					row.LastRound = peer.LastIncursion
				}
			}
			incursions = append(incursions, row)
		}
	}
	if cache != nil {
		if err := validateStrategicDemandInput(ctx, *cache, in); err != nil {
			return zero, err
		}
		boundary := *cache
		f.DemandBoundary = &boundary
		o, d, r := cache.Offense, cache.Defense, cache.Ranged
		f.Facts.Offense = &o
		f.Facts.Defense = &d
		f.Facts.Ranged = &r
	}
	tiles := make(map[string][2]int, len(p.Tiles))
	for _, tile := range p.Tiles {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		x, xok := observerCoordinate(tile.X, p.World.MinX, p.World.Width)
		y, yok := observerCoordinate(tile.Y, p.World.MinY, p.World.Height)
		if !xok || !yok {
			return zero, fmt.Errorf("invalid strategic city geometry")
		}
		tiles[tile.ID] = [2]int{x, y}
	}
	nativeCityMetrics, err := observeNativeStrategicCityMetrics(ctx, in)
	if err != nil {
		return zero, err
	}
	nativeEconomyKnown := true
	cityIDs := make(map[string]bool)
	ownPositions := [][2]int{}
	ownPositionsKnown := true
	for _, c := range p.Cities {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		if !actors[c.OwnerID] || !ownObservationID(c.ID) || cityIDs[c.ID] {
			return zero, fmt.Errorf("invalid strategic city roster")
		}
		cityIDs[c.ID] = true
		own := c.OwnerID == p.ViewerPlayerID
		if own {
			m := nativeCityMetrics[c.ID]
			if c.Stale || c.Observed != p.Turn || m.Value == nil || m.GrossProduction == nil || m.GrowthRate == nil || m.GrossGold == nil || m.Happiness == nil {
				nativeEconomyKnown = false
			}
			f.Empire.CityCount++
			if c.Stale || c.Observed != p.Turn {
				f.Empire.PopulationKnown = false
				f.Empire.CityCountKnown = false
				ownPositionsKnown = false
			} else {
				if c.Population < 1 || int64(c.Population) > math.MaxInt32-f.Empire.Population {
					return zero, fmt.Errorf("invalid/overflowing strategic own population")
				}
				f.Empire.Population += int64(c.Population)
			}
		}
		point, ok := tiles[c.TileID]
		if !ok || c.Stale || c.Observed != p.Turn {
			if own {
				ownPositionsKnown = false
			}
			continue
		}
		observed := retail.AnalysisCity{ID: c.ID, OwnerID: c.OwnerID, X: point[0], Y: point[1]}
		if own {
			m := nativeCityMetrics[c.ID]
			if m.Value != nil {
				value := int64(*m.Value)
				observed.Value = &value
			}
			if m.GrossProduction != nil && m.GrowthRate != nil && m.GrossGold != nil && m.Happiness != nil {
				observed.Metrics = &retail.AnalysisCityMetrics{Production: int64(*m.GrossProduction), Growth: int64(*m.GrowthRate), Commerce: int64(*m.GrossGold), Happiness: *m.Happiness}
			}
			ownPositions = append(ownPositions, point)
			if c.NuclearSafe != nil {
				safe := *c.NuclearSafe
				observed.NuclearSafe = &safe
			}
		}
		f.Analysis.Cities = append(f.Analysis.Cities, observed)
		f.AnalysisIncomplete = f.AnalysisIncomplete || observed.Value == nil || observed.Metrics == nil
	}
	if nativeEconomyKnown {
		f.Empire.NativeEconomyKnown = true
	} else {
		f.Missing = append(f.Missing, "native-city-value-gross-production-growth-gross-gold-happiness")
	}
	geography, err := ObserveStrategicGeography(ctx, p)
	if err != nil {
		return zero, err
	}
	if ownPositionsKnown {
		if average, observed, complete := geography.observedSettledContinentSize(ownPositions); observed {
			if complete {
				f.Facts.AverageSettledContinentSize = &average
			} else {
				f.ObservedSettledContinentSize = &average
			}
		}
	}
	if f.Facts.AverageSettledContinentSize == nil {
		f.Missing = append(f.Missing, "current-native-settled-continent-size")
	}
	// Relax retains every old cell and only attenuates nonnegative neighbors;
	// therefore EACH actor maximum equals its max accumulated seed cell. Sum the
	// actor maxima as MapAnalysis::GetMaxThreat does, not max of their sum.
	cells := make(map[string]map[[2]int]int64)
	maxima := make(map[string]int64)
	estimated := false
	for _, v := range force.Forces {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		if v.OwnerID == p.ViewerPlayerID || !contacts[v.OwnerID] {
			continue
		}
		if !hostile[v.OwnerID] {
			continue
		}
		actor := cells[v.OwnerID]
		if actor == nil {
			actor = make(map[[2]int]int64)
			cells[v.OwnerID] = actor
		}
		key := [2]int{v.X, v.Y}
		if actor[key] > math.MaxInt32-v.Attack-v.Ranged {
			return zero, fmt.Errorf("strategic threat cell overflow")
		}
		actor[key] += v.Attack + v.Ranged
		maxima[v.OwnerID] = max(maxima[v.OwnerID], actor[key])
		estimated = estimated || v.Estimated
	}
	threat := int64(0)
	for _, value := range maxima {
		threat += value
	}
	f.ObservedThreatEstimate = threat
	// No foreign unit census is authorized here. Even with no detected rows,
	// contacted players may have unseen forces; coarse regard also cannot
	// prove a nonwar contact ineligible for the native enemy-threat sum.
	// Only an explicitly present, empty own contact/war roster independently
	// proves that the source has no qualifying enemy contribution.
	if f.WarCountKnown && p.Diplomacy != nil && len(contacts) == 0 && len(war) == 0 {
		f.Facts.MaximumThreat = &threat
	} else {
		f.Missing = append(f.Missing, "complete-authorized-hostile-force-intelligence")
		f.Facts.Incomplete = true
		f.AnalysisIncomplete = true
	}
	if regardUnknown {
		f.Missing = append(f.Missing, "native-directed-effective-regard")
		f.Facts.Incomplete = true
	}
	if estimated {
		f.Missing = append(f.Missing, "observed-force-public-type-estimate")
		f.Facts.Incomplete = true
	}
	if f.WarCountKnown {
		// Native LastIncursion is a player round, not the displayed game turn.
		if len(incursions) == 0 {
			recent := false
			f.Facts.RecentWarIncursion = &recent
		} else if directed.values != nil && in.SourceCallback != nil && in.SourceCallback.Actor == p.ViewerPlayerID && in.SourceCallback.NativeIdentityHash == directed.nativeIdentityHash {
			recent, e := retail.ObserveStrategicWarIncursions(int64(in.SourceCallback.PlayerRound), incursions)
			if e != nil {
				return zero, e
			}
			if recent.Known {
				f.Facts.RecentWarIncursion = &recent.Recent
			}
		}
	}
	if f.Facts.RecentWarIncursion == nil {
		f.Missing = append(f.Missing, "own-border-incursion-history")
	}
	return f, ctx.Err()
}

// ComposeObservedStrategicPolicy returns complete=false for a labelled partial
// policy, or a zero policy when war-count authority is unavailable. Partial
// policies must never advance retained strategy or commands.
func ComposeObservedStrategicPolicy(ctx context.Context, in ControllerInput, program *rules.OriginalAIProgram, personality string, cache *StrategicDemandCache) (OriginalStrategicPolicy, bool, error) {
	if program == nil || program.ContentHash() != in.CatalogHash {
		return OriginalStrategicPolicy{}, false, fmt.Errorf("foreign strategic catalog")
	}
	if err := validateOwnedTransportInput(ctx, in); err != nil {
		return OriginalStrategicPolicy{}, false, err
	}
	if indexed, known := program.Record("Personality", personality); known && indexed.Ordinal == 0 {
		// Native ordinal0 Next directly resets BARBARIAN and reads none of the
		// strategic callbacks. Do not demand irrelevant owner/map/history DTOs.
		_, policy, err := InitializeOriginalStrategicPolicy(ctx, program, personality)
		return policy, err == nil, err
	}
	frame, err := ObserveStrategicFrame(ctx, in, cache)
	if err != nil || !frame.WarCountKnown {
		return OriginalStrategicPolicy{}, false, err
	}
	policy, err := ComposeOriginalStrategicPolicy(ctx, program, personality, frame.Facts)
	return policy, err == nil && !policy.Selection.Incomplete, err
}

// Contact permits peer-specific queries; neutral/ally gates independently
// control contributions to the aggregate. Never treat missing regard as war.
func strategicMapRelation(ctx context.Context, id string, contact, warComplete, atWar bool, regard *int64, alliedPact bool) (retail.AnalysisRelation, bool, error) {
	f := retail.EffectiveRegardFacts{Regard: regard}
	if warComplete || atWar {
		f.War = &atWar
	}
	neutral, err := retail.TestEffectiveRegard(ctx, retail.DiplomaticNeutralRegard, f)
	if err != nil {
		return retail.AnalysisRelation{}, false, err
	}
	ally, err := retail.TestEffectiveRegard(ctx, retail.DiplomaticAlliedRegard, f)
	return retail.AnalysisRelation{PlayerID: id, Contact: contact, Neutral: !neutral.Known || neutral.Value, Allied: alliedPact || ally.Known && ally.Value}, neutral.Known && (alliedPact || ally.Known), err
}
