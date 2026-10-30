package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

const GovernorCityPassVersion = "ctp2-source-normal-city-build-pass-v1"

// Static closure copied ONLY from the compiled active policy at phase birth.
// It is private controller memory, not an independent rule/world authority.
type governorCityPolicy struct {
	CatalogHash    string                          `json:"catalog_hash"`
	Demand         retail.GovernorDemandPolicy     `json:"demand"`
	Sequences      []OriginalGovernorBuildSequence `json:"sequences"`
	Rules          []retail.BuildSequenceRule      `json:"rules"`
	TransportLevel float64                         `json:"transport_level"`
	SettlerLevel   float64                         `json:"settler_level"`
}
type GovernorBuildCityFacts struct {
	Identity    ControllerIdentity        `json:"identity"`
	Revision    int64                     `json:"revision"`
	Turn        int                       `json:"turn"`
	CityID      string                    `json:"city_id"`
	Known       bool                      `json:"known"`
	Build       retail.CityBuildInput     `json:"build"`
	Ranks       retail.CityRanks          `json:"ranks"`
	Replacement *GovernorReplacementQuote `json:"replacement,omitempty"`
}
type GovernorCityVisit struct {
	CityID       string `json:"city_id"`
	Kind         string `json:"kind"`
	RequestIndex int    `json:"request_index"`
}
type GovernorCityPass struct {
	Version     string                  `json:"version"`
	Policy      governorCityPolicy      `json:"policy"`
	CityIDs     []string                `json:"city_ids"`
	Visits      []GovernorCityVisit     `json:"visits,omitempty"`
	LastFacts   *GovernorBuildCityFacts `json:"last_facts,omitempty"`
	WarBoundary *GovernorWarBoundary    `json:"war_boundary,omitempty"`
}
type GovernorCityBuildStep struct {
	Ledger                   GovernorBuildLedger
	Command                  *Candidate
	Known, Waiting, Complete bool
}

// NormalGovernorBuildStep preserves the existing normal-pass API type.
type NormalGovernorBuildStep = GovernorCityBuildStep

func snapshotGovernorCityPolicy(policy *OriginalGovernorBuildPolicy) (governorCityPolicy, error) {
	if policy == nil {
		return governorCityPolicy{}, fmt.Errorf("normal governor needs compiled active policy")
	}
	data := governorCityPolicy{CatalogHash: policy.CatalogHash(), Demand: policy.DemandPolicy(), Rules: policy.SequenceRules(), TransportLevel: policy.transportLevel, SettlerLevel: policy.settlerLevel}
	for _, sequence := range policy.sequences {
		data.Sequences = append(data.Sequences, cloneGovernorSequence(sequence))
	}
	return data, nil
}
func restoreGovernorCityPolicy(data governorCityPolicy) (*OriginalGovernorBuildPolicy, error) {
	finite := func(value float64) bool { return !math.IsNaN(value) && !math.IsInf(value, 0) }
	if !controllerHashValid(data.CatalogHash) || len(data.Sequences) == 0 || len(data.Sequences) > MaxGovernorBuildRequests || len(data.Rules) > MaxGovernorBuildRequests || !finite(data.TransportLevel) || !finite(data.SettlerLevel) || !finite(data.Demand.UnitSupportPercent) {
		return nil, fmt.Errorf("invalid normal governor static policy closure")
	}
	policy := &OriginalGovernorBuildPolicy{hash: data.CatalogHash, demand: data.Demand, sequences: data.Sequences, sequenceRules: data.Rules, transportLevel: data.TransportLevel, settlerLevel: data.SettlerLevel, byID: make(map[string]int, len(data.Sequences))}
	for i, sequence := range data.Sequences {
		key := strings.ToLower(sequence.ID)
		if !ownObservationID(sequence.ID) || sequence.Ordinal != i || len(sequence.Elements) > MaxGovernorBuildRequests {
			return nil, fmt.Errorf("invalid normal governor sequence identity/order")
		}
		if _, duplicate := policy.byID[key]; duplicate {
			return nil, fmt.Errorf("duplicate normal governor sequence")
		}
		policy.byID[key] = i
		for _, element := range sequence.Elements {
			for _, list := range []*retail.GovernorBuildList{element.Buildings, element.Wonders} {
				if list == nil {
					continue
				}
				if len(list.Items) > MaxGovernorBuildRequests {
					return nil, fmt.Errorf("normal governor sequence list exceeds source bound")
				}
				for _, id := range list.Items {
					if !ownObservationID(id) {
						return nil, fmt.Errorf("invalid saved native build-list item reference")
					}
				}
			}
		}
	}
	for _, rule := range data.Rules {
		if _, known := policy.byID[strings.ToLower(rule.SequenceID)]; !known {
			return nil, fmt.Errorf("normal governor rule lacks bound sequence")
		}
	}
	if _, err := retail.SelectBuildSequence(data.Rules, retail.CityRanks{}); err != nil {
		return nil, err
	}
	for _, role := range data.Demand.Roles {
		if !finite(role.SupportPercent) || len(role.Units) > MaxGovernorBuildRequests || role.DesiredCount < math.MinInt32 || role.DesiredCount > math.MaxInt32 || role.GarrisonPerCity < math.MinInt32 || role.GarrisonPerCity > math.MaxInt32 {
			return nil, fmt.Errorf("invalid normal governor role policy")
		}
		for _, id := range role.Units {
			if !ownObservationID(id) {
				return nil, fmt.Errorf("normal governor has invalid role unit reference")
			}
		}
	}
	return policy, nil
}

// BeginNormalGovernorBuildPass is explicitly the ordinary non-war-replacement
// branch. It requires saved, CURRENT native city chronology, never sorted IDs.
func BeginNormalGovernorBuildPass(ctx context.Context, input ControllerInput, policy *OriginalGovernorBuildPolicy, demand retail.GovernorDemand) (*GovernorBuildLedger, error) {
	data, err := snapshotGovernorCityPolicy(policy)
	if err != nil {
		return nil, err
	}
	return beginNormalGovernorBuildPass(ctx, input, data, demand)
}
func beginNormalGovernorBuildPass(ctx context.Context, input ControllerInput, data governorCityPolicy, demand retail.GovernorDemand) (*GovernorBuildLedger, error) {
	return beginGovernorCityPass(ctx, input, data, demand, nil)
}
func beginGovernorCityPass(ctx context.Context, input ControllerInput, data governorCityPolicy, demand retail.GovernorDemand, boundary *GovernorWarBoundary) (*GovernorBuildLedger, error) {
	if data.CatalogHash != input.CatalogHash {
		return nil, fmt.Errorf("foreign normal governor policy")
	}
	if _, err := restoreGovernorCityPolicy(data); err != nil {
		return nil, err
	}
	history, err := SettlementHistoryFromWork(ctx, input)
	if err != nil {
		return nil, err
	}
	if history == nil {
		return nil, fmt.Errorf("normal governor needs saved owner city chronology")
	}
	order, known, err := ObservedNativeCityOrder(ctx, input, *history)
	if err != nil {
		return nil, err
	}
	if !known {
		return nil, fmt.Errorf("normal governor native city order is unavailable/stale")
	}
	ledger, err := BeginGovernorBuildLedger(ctx, input, demand)
	if err != nil {
		return nil, err
	}
	ledger.CityPass = &GovernorCityPass{Version: GovernorCityPassVersion, Policy: data, CityIDs: order}
	if boundary != nil {
		ledger.CityPass.Version = GovernorFirstWarPassVersion
		ledger.CityPass.WarBoundary = boundary
	}
	copy, err := cloneGovernorBuildLedger(*ledger)
	if err != nil {
		return nil, err
	}
	if err := validateGovernorBuildLedger(ctx, input, copy); err != nil {
		return nil, err
	}
	return &copy, nil
}
func validateGovernorCityPass(ctx context.Context, input ControllerInput, ledger GovernorBuildLedger) error {
	pass := ledger.CityPass
	if pass == nil {
		return nil
	}
	if pass.Version != GovernorCityPassVersion && pass.Version != GovernorFirstWarPassVersion || pass.Policy.CatalogHash != input.CatalogHash || len(pass.CityIDs) > MaxGovernorBuildRequests || len(pass.Visits) > len(pass.CityIDs) {
		return fmt.Errorf("foreign/unsupported normal governor pass")
	}
	if pass.Version == GovernorFirstWarPassVersion {
		if err := validateGovernorWarBoundary(ctx, input, ledger, pass.WarBoundary); err != nil {
			return err
		}
	} else if pass.WarBoundary != nil {
		return fmt.Errorf("normal governor pass acquired destructive war semantics")
	}
	if _, err := restoreGovernorCityPolicy(pass.Policy); err != nil {
		return err
	}
	seen := make(map[string]bool, len(pass.CityIDs))
	for _, id := range pass.CityIDs {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !ownObservationID(id) || seen[id] {
			return fmt.Errorf("invalid/duplicate normal governor source city")
		}
		seen[id] = true
	}
	requests := 0
	for i, visit := range pass.Visits {
		if visit.CityID != pass.CityIDs[i] {
			return fmt.Errorf("normal governor skipped/reordered native city")
		}
		switch visit.Kind {
		case "request":
			if visit.RequestIndex != requests || requests >= len(ledger.Requests) || ledger.Requests[requests].CityID != visit.CityID {
				return fmt.Errorf("normal governor visit/request mismatch")
			}
			if pass.Version == GovernorCityPassVersion && ledger.Requests[requests].Operation != "" {
				return fmt.Errorf("normal source pass acquired replacement request")
			}
			requests++
		case "busy", "lost", "no-choice", "unavailable":
			if visit.RequestIndex != -1 {
				return fmt.Errorf("non-inserting native visit acquired request")
			}
		default:
			return fmt.Errorf("unknown normal governor city visit")
		}
	}
	if requests != len(ledger.Requests) {
		return fmt.Errorf("native build request lacks ordered city visit")
	}
	if pass.LastFacts != nil {
		facts := pass.LastFacts
		if len(pass.Visits) == 0 || facts.Identity != input.Identity() || facts.CityID != pass.Visits[len(pass.Visits)-1].CityID || facts.Revision < ledger.CreatedRevision || facts.Revision > input.Projection.Revision || facts.Turn < ledger.CreatedTurn || facts.Turn > input.Projection.Turn || !facts.Known {
			return fmt.Errorf("normal governor city facts lost observation binding")
		}
	}
	return ctx.Err()
}
func canonicalGovernorCityFacts(facts GovernorBuildCityFacts) (*GovernorBuildCityFacts, error) {
	// These are source-assessment fields, not a caller override of shared demand
	// or pinned static lists/thresholds. Omit data the city selector never reads.
	facts.Build.Demand = retail.GovernorDemand{}
	facts.Build.Inventory.Policy = retail.GovernorDemandPolicy{}
	facts.Build.Inventory.Owned = nil
	facts.Build.Inventory.Cities = nil
	facts.Build.Elements = nil
	facts.Build.City.TransportProductionLevel = 0
	facts.Build.City.SettlerProductionLevel = 0
	facts.Build.City.Robot = true
	raw, err := json.Marshal(facts)
	if err != nil {
		return nil, err
	}
	var owned GovernorBuildCityFacts
	if err := json.Unmarshal(raw, &owned); err != nil {
		return nil, err
	}
	return &owned, nil
}

// NextNormalGovernorBuild advances ONE source city/pure step. Caller batches
// pure steps with the next real ordinary command. A pending body MUST resolve
// through accepted insertion history or positive rejection before another city.
// Economic/rank/buildability facts remain explicit bound producer inputs.
func NextNormalGovernorBuild(ctx context.Context, input ControllerInput, ledger GovernorBuildLedger, facts *GovernorBuildCityFacts, commandID string) (NormalGovernorBuildStep, error) {
	if ledger.CityPass == nil || ledger.CityPass.Version != GovernorCityPassVersion {
		return NormalGovernorBuildStep{}, fmt.Errorf("normal entry requires its non-replacing source pass")
	}
	return nextGovernorCityBuild(ctx, input, ledger, facts, commandID)
}
func nextGovernorCityBuild(ctx context.Context, input ControllerInput, ledger GovernorBuildLedger, facts *GovernorBuildCityFacts, commandID string) (NormalGovernorBuildStep, error) {
	if err := validateGovernorBuildLedger(ctx, input, ledger); err != nil {
		return NormalGovernorBuildStep{}, err
	}
	if ledger.CityPass == nil {
		return NormalGovernorBuildStep{}, fmt.Errorf("source normal governor pass not established")
	}
	copy, err := cloneGovernorBuildLedger(ledger)
	if err != nil {
		return NormalGovernorBuildStep{}, err
	}
	result := NormalGovernorBuildStep{Ledger: copy}
	resolved, err := resolvedGovernorBuildRequests(ledger)
	if err != nil {
		return NormalGovernorBuildStep{}, err
	}
	if resolved != len(ledger.Requests) || ledger.Draining || !governorRejectionsCurrent(input, ledger) || ledger.Cursor != (ProductionHistoryCursor{Sequence: input.EventSequence, ActorOrdinal: -1}) {
		result.Known = true
		result.Waiting = true
		return result, nil
	}
	pass := copy.CityPass
	if len(pass.Visits) == len(pass.CityIDs) {
		result.Known = true
		result.Complete = true
		return result, nil
	}
	cityID := pass.CityIDs[len(pass.Visits)]
	var owner string
	busy := false
	found := false
	for _, city := range input.Projection.Cities {
		if err := ctx.Err(); err != nil {
			return NormalGovernorBuildStep{}, err
		}
		if city.ID != cityID {
			continue
		}
		if found {
			return NormalGovernorBuildStep{}, fmt.Errorf("duplicate source governor city")
		}
		found = true
		owner = city.OwnerID
		if city.Stale {
			return result, nil
		}
		busy = len(city.Queue) > 0
	}
	kind := ""
	if !found || owner != input.Projection.ViewerPlayerID {
		kind = "lost"
	} else if busy && pass.Version != GovernorFirstWarPassVersion {
		kind = "busy"
	}
	if kind != "" {
		pass.Visits = append(pass.Visits, GovernorCityVisit{CityID: cityID, Kind: kind, RequestIndex: -1})
		pass.LastFacts = nil
		result.Known = true
		if err := validateGovernorBuildLedger(ctx, input, copy); err != nil {
			return NormalGovernorBuildStep{}, err
		}
		result.Ledger = copy
		return result, nil
	}
	if facts == nil || !facts.Known {
		return result, nil
	}
	if facts.Identity != input.Identity() || facts.Revision != input.Projection.Revision || facts.Turn != input.Projection.Turn || facts.CityID != cityID {
		return NormalGovernorBuildStep{}, fmt.Errorf("stale/foreign/non-current normal governor city facts")
	}
	ownedFacts, err := canonicalGovernorCityFacts(*facts)
	if err != nil {
		return NormalGovernorBuildStep{}, err
	}
	policy, err := restoreGovernorCityPolicy(pass.Policy)
	if err != nil {
		return NormalGovernorBuildStep{}, err
	}
	build := ownedFacts.Build
	build.Demand, err = ledger.Demand()
	if err != nil {
		return NormalGovernorBuildStep{}, err
	}
	decision, err := policy.ChooseCityBuild(build, ownedFacts.Ranks)
	if err != nil {
		return NormalGovernorBuildStep{}, err
	}
	var replacement *GovernorReplacementQuote
	var command OwnedGovernorProductionDecision
	if busy && pass.Version == GovernorFirstWarPassVersion {
		if decision.Choice.Kind == "" {
			ownedFacts.Replacement = nil
			command.Known = true
		} else {
			if ownedFacts.Replacement == nil {
				return result, nil
			}
			replacement = ownedFacts.Replacement
			command, err = PlanOwnedGovernorReplacement(ctx, input, cityID, decision, *replacement)
		}
	} else {
		ownedFacts.Replacement = nil
		command, err = PlanOwnedGovernorProduction(ctx, input, cityID, decision)
	}
	if err != nil {
		return NormalGovernorBuildStep{}, err
	}
	if !command.Known {
		return result, nil
	}
	if command.Command == nil {
		kind = "unavailable"
		if decision.Choice.Kind == "" {
			kind = "no-choice"
		}
		pass.Visits = append(pass.Visits, GovernorCityVisit{CityID: cityID, Kind: kind, RequestIndex: -1})
		pass.LastFacts = ownedFacts
		result.Known = true
		result.Ledger = copy
		if err := validateGovernorBuildLedger(ctx, input, copy); err != nil {
			return NormalGovernorBuildStep{}, err
		}
		return result, nil
	}
	visit := GovernorCityVisit{CityID: cityID, Kind: "request", RequestIndex: len(copy.Requests)}
	next, err := trackGovernorBuildRequest(ctx, input, copy, cityID, commandID, decision, &visit, ownedFacts, replacement)
	if err != nil {
		return NormalGovernorBuildStep{}, err
	}
	return NormalGovernorBuildStep{Ledger: next, Command: command.Command, Known: true}, nil
}
func replayGovernorCityStep(ctx context.Context, input ControllerInput, previous, next GovernorBuildLedger) (GovernorBuildLedger, error) {
	if !sameGovernorCityPassHeader(previous.CityPass, next.CityPass) || len(next.CityPass.Visits) != len(previous.CityPass.Visits)+1 {
		return GovernorBuildLedger{}, fmt.Errorf("native city pass policy/cohort/cursor rebound")
	}
	visit := next.CityPass.Visits[len(next.CityPass.Visits)-1]
	commandID := ""
	if visit.Kind == "request" {
		if visit.RequestIndex < 0 || visit.RequestIndex >= len(next.Requests) {
			return GovernorBuildLedger{}, fmt.Errorf("native city step references missing request")
		}
		commandID = next.Requests[visit.RequestIndex].CommandID
	}
	step, err := nextGovernorCityBuild(ctx, input, previous, next.CityPass.LastFacts, commandID)
	if err != nil {
		return GovernorBuildLedger{}, err
	}
	if !step.Known || step.Waiting || len(step.Ledger.CityPass.Visits) != len(next.CityPass.Visits) {
		return GovernorBuildLedger{}, fmt.Errorf("native city step lacks current known source outcome")
	}
	return step.Ledger, nil
}
func sameGovernorCityPassHeader(a, b *GovernorCityPass) bool {
	return a != nil && b != nil && a.Version == b.Version && reflect.DeepEqual(a.WarBoundary, b.WarBoundary) && reflect.DeepEqual(a.Policy, b.Policy) && reflect.DeepEqual(a.CityIDs, b.CityIDs)
}
