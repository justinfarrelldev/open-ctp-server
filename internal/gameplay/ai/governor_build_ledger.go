package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

const GovernorBuildLedgerVersion = "ctp2-source-accepted-build-ledger-v1"
const MaxGovernorBuildRequests = 65536

type GovernorBuildRequest struct {
	CommandID   string                        `json:"command_id"`
	Operation   string                        `json:"operation,omitempty"`
	Replacement *GovernorReplacementQuote     `json:"replacement,omitempty"`
	CityID      string                        `json:"city_id"`
	Revision    int64                         `json:"revision"`
	Turn        int                           `json:"turn"`
	Decision    OriginalGovernorBuildDecision `json:"decision"`
	Item        engine.ProductionItem         `json:"item"`
}
type GovernorBuildReceipt struct {
	RequestIndex int                    `json:"request_index"`
	Entry        ProductionHistoryEntry `json:"entry"`
}
type GovernorBuildLedger struct {
	Schema           string                    `json:"schema"`
	OutcomeVersion   string                    `json:"outcome_version,omitempty"`
	RejectionHistory *GovernorRejectionHistory `json:"rejection_history,omitempty"`
	Identity         ControllerIdentity        `json:"identity"`
	Generation       uint64                    `json:"generation"`
	CreatedRevision  int64                     `json:"created_revision"`
	CreatedTurn      int                       `json:"created_turn"`
	BaseDemand       retail.GovernorDemand     `json:"base_demand"`
	Baseline         ProductionHistoryCursor   `json:"baseline"`
	Cursor           ProductionHistoryCursor   `json:"cursor"`
	ThroughSequence  int64                     `json:"through_sequence"`
	Draining         bool                      `json:"draining"`
	LastRevision     int64                     `json:"last_revision"`
	LastTurn         int                       `json:"last_turn"`
	Requests         []GovernorBuildRequest    `json:"requests,omitempty"`
	Receipts         []GovernorBuildReceipt    `json:"receipts,omitempty"`
	Failures         []GovernorBuildFailure    `json:"failures,omitempty"`
	LastPage         *ProductionHistoryPage    `json:"last_page,omitempty"`
	CityPass         *GovernorCityPass         `json:"city_pass,omitempty"`
}

func cloneGovernorBuildLedger(ledger GovernorBuildLedger) (GovernorBuildLedger, error) {
	raw, err := json.Marshal(ledger)
	if err != nil {
		return GovernorBuildLedger{}, err
	}
	var copy GovernorBuildLedger
	err = json.Unmarshal(raw, &copy)
	return copy, err
}

// Demand is derived, not independently mutable. FillEmptyBuildQueues changes
// ONLY the accepted item's desired role count; current inventory/support and
// garrison snapshots remain at their source assessment boundary.
func (ledger GovernorBuildLedger) Demand() (retail.GovernorDemand, error) {
	if _, err := resolvedGovernorBuildRequests(ledger); err != nil {
		return retail.GovernorDemand{}, err
	}
	copy, err := cloneGovernorBuildLedger(GovernorBuildLedger{BaseDemand: ledger.BaseDemand})
	if err != nil {
		return retail.GovernorDemand{}, err
	}
	demand := copy.BaseDemand
	for _, receipt := range ledger.Receipts {
		choice := ledger.Requests[receipt.RequestIndex].Decision.Choice
		if choice.Kind != engine.ProductionUnit {
			continue
		}
		if choice.Role < 0 || choice.Role >= retail.UnitRoleCount || demand.Roles[choice.Role].Desired == math.MinInt64 {
			return retail.GovernorDemand{}, fmt.Errorf("invalid/overflowing source accepted build role")
		}
		demand.Roles[choice.Role].Desired--
	}
	return demand, nil
}
func BeginGovernorBuildLedger(ctx context.Context, input ControllerInput, demand retail.GovernorDemand) (*GovernorBuildLedger, error) {
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return nil, err
	}
	root, err := controllerWorkRoot(ctx, input)
	if err != nil {
		return nil, err
	}
	work, err := readGovernorBuildWork(ctx, input, root)
	if err != nil {
		return nil, err
	}
	if work.Ledger != nil || work.Generation == math.MaxUint64 {
		return nil, fmt.Errorf("source build ledger already active/exhausted")
	}
	baseline := ProductionHistoryCursor{Sequence: input.EventSequence, ActorOrdinal: -1}
	ledger, err := cloneGovernorBuildLedger(GovernorBuildLedger{Schema: GovernorBuildLedgerVersion, OutcomeVersion: GovernorBuildOutcomeVersion, Identity: input.Identity(), Generation: work.Generation + 1, CreatedRevision: input.Projection.Revision, CreatedTurn: input.Projection.Turn, BaseDemand: demand, Baseline: baseline, Cursor: baseline, ThroughSequence: input.EventSequence, LastRevision: input.Projection.Revision, LastTurn: input.Projection.Turn})
	if err != nil {
		return nil, err
	}
	if err := validateGovernorBuildLedger(ctx, input, ledger); err != nil {
		return nil, err
	}
	return &ledger, nil
}
func TrackGovernorBuildRequest(ctx context.Context, input ControllerInput, ledger GovernorBuildLedger, cityID, commandID string, decision OriginalGovernorBuildDecision) (GovernorBuildLedger, error) {
	return trackGovernorBuildRequest(ctx, input, ledger, cityID, commandID, decision, nil, nil, nil)
}
func TrackGovernorReplacementRequest(ctx context.Context, input ControllerInput, ledger GovernorBuildLedger, cityID, commandID string, decision OriginalGovernorBuildDecision, quote GovernorReplacementQuote) (GovernorBuildLedger, error) {
	return trackGovernorBuildRequest(ctx, input, ledger, cityID, commandID, decision, nil, nil, &quote)
}
func trackGovernorBuildRequest(ctx context.Context, input ControllerInput, ledger GovernorBuildLedger, cityID, commandID string, decision OriginalGovernorBuildDecision, visit *GovernorCityVisit, facts *GovernorBuildCityFacts, replacement *GovernorReplacementQuote) (GovernorBuildLedger, error) {
	if err := validateGovernorBuildLedger(ctx, input, ledger); err != nil {
		return GovernorBuildLedger{}, err
	}
	resolved, err := resolvedGovernorBuildRequests(ledger)
	if err != nil {
		return GovernorBuildLedger{}, err
	}
	if len(ledger.Requests) != resolved || ledger.Draining || !governorRejectionsCurrent(input, ledger) || ledger.Cursor != (ProductionHistoryCursor{Sequence: input.EventSequence, ActorOrdinal: -1}) || !ownObservationID(commandID) || len(ledger.Requests) >= MaxGovernorBuildRequests {
		return GovernorBuildLedger{}, fmt.Errorf("source build needs resolved prior body/current drained histories/command identity")
	}
	for _, request := range ledger.Requests {
		if request.CommandID == commandID || request.CityID == cityID {
			return GovernorBuildLedger{}, fmt.Errorf("source build repeats command/city within pass")
		}
	}
	var step OwnedGovernorProductionDecision
	if replacement == nil {
		step, err = PlanOwnedGovernorProduction(ctx, input, cityID, decision)
	} else {
		step, err = PlanOwnedGovernorReplacement(ctx, input, cityID, decision, *replacement)
	}
	if err != nil {
		return GovernorBuildLedger{}, err
	}
	if !step.Known || step.Command == nil {
		return GovernorBuildLedger{}, fmt.Errorf("source build request has no current ordinary insertion")
	}
	next, err := cloneGovernorBuildLedger(ledger)
	if err != nil {
		return next, err
	}
	request := GovernorBuildRequest{CommandID: commandID, CityID: cityID, Revision: input.Projection.Revision, Turn: input.Projection.Turn, Decision: decision, Item: step.item}
	if replacement != nil {
		request.Operation = "edit"
		quote := *replacement
		options := *replacement.Options
		options.Items = []engine.ProductionItem{step.item}
		quote.Options = &options
		request.Replacement = &quote
	}
	raw, err := json.Marshal(request)
	if err != nil {
		return GovernorBuildLedger{}, err
	}
	var owned GovernorBuildRequest
	if err := json.Unmarshal(raw, &owned); err != nil {
		return GovernorBuildLedger{}, err
	}
	next.Requests = append(next.Requests, owned)
	if next.CityPass != nil {
		if visit == nil {
			return GovernorBuildLedger{}, fmt.Errorf("ordered native pass request bypassed its city step")
		}
		next.CityPass.Visits = append(next.CityPass.Visits, *visit)
		next.CityPass.LastFacts = facts
	} else if visit != nil {
		return GovernorBuildLedger{}, fmt.Errorf("native city visit lacks source pass")
	}
	if err := validateGovernorBuildLedger(ctx, input, next); err != nil {
		return GovernorBuildLedger{}, err
	}
	return next, nil
}
func validProductionCursor(cursor ProductionHistoryCursor) bool {
	return cursor.Sequence >= 0 && cursor.ActorOrdinal >= -1 && int64(cursor.ActorOrdinal) <= math.MaxInt32 && (cursor.Sequence != 0 || cursor.ActorOrdinal == -1)
}
func compareProductionCursor(a, b ProductionHistoryCursor) int {
	if a.Sequence < b.Sequence {
		return -1
	}
	if a.Sequence > b.Sequence {
		return 1
	}
	ordinal := func(value int) int64 {
		if value == -1 {
			return math.MaxInt64
		}
		return int64(value)
	}
	aa, bb := ordinal(a.ActorOrdinal), ordinal(b.ActorOrdinal)
	if aa < bb {
		return -1
	}
	if aa > bb {
		return 1
	}
	return 0
}
func admitGovernorProductionPage(input ControllerInput, ledger GovernorBuildLedger, page ProductionHistoryPage) error {
	if page.Schema != ProductionHistoryPageVersion || page.GameID != ledger.Identity.GameID || page.PlayerID != ledger.Identity.PlayerID || page.RulesHash != ledger.Identity.RulesHash || page.CatalogHash != ledger.Identity.AIHash || page.From != ledger.Cursor || !validProductionCursor(page.Next) || page.ThroughSequence < page.From.Sequence || page.ThroughSequence > input.EventSequence || page.Next.Sequence > page.ThroughSequence || len(page.Production) > MaxCityHistoryPageEntries || ledger.Draining && page.ThroughSequence != ledger.ThroughSequence {
		return fmt.Errorf("foreign/unbound/changed production replay frontier")
	}
	complete := page.Next.Sequence == page.ThroughSequence && page.Next.ActorOrdinal == -1
	progress := compareProductionCursor(page.Next, page.From)
	if page.From.ActorOrdinal >= 0 && (len(page.Production) == 0 || page.Production[0].Sequence != page.From.Sequence) {
		return fmt.Errorf("%w: known accepted-build parent remainder missing", ErrProductionHistoryGap)
	}
	if page.Complete != complete || progress < 0 || !page.Complete && progress == 0 || len(page.Production) == 0 && page.Next.ActorOrdinal >= 0 {
		return fmt.Errorf("inconsistent/gapped production replay continuation")
	}
	return nil
}
func validateLedgerProductionFact(input ControllerInput, entry ProductionHistoryEntry) error {
	fact := entry.Observation
	if fact.Operation != "" && fact.Operation != "edit" {
		return fmt.Errorf("unsupported accepted production operation")
	}
	if fact.PlayerID != input.Projection.ViewerPlayerID || fact.Ordinal < 0 || !validProductionCursor(ProductionHistoryCursor{Sequence: entry.Sequence, ActorOrdinal: fact.Ordinal}) || entry.Sequence < 1 || entry.Sequence > input.EventSequence || entry.Revision < 1 || entry.Revision > input.Projection.Revision || fact.Turn < 0 || fact.Turn > input.Projection.Turn || fact.Cost < 0 || int64(fact.Cost) > math.MaxInt32 || fact.Position < 0 || fact.Position >= engine.MaxProductionQueueEntries {
		return fmt.Errorf("invalid accepted production fact bounds/actor")
	}
	for _, id := range []string{fact.CommandID, fact.CityID, fact.EntryID, fact.ItemID} {
		if !ownObservationID(id) {
			return fmt.Errorf("accepted production fact lacks actual references")
		}
	}
	switch fact.ItemKind {
	case engine.ProductionUnit, engine.ProductionBuilding, engine.ProductionWonder, engine.ProductionCapitalization, engine.ProductionInfrastructure:
	default:
		return fmt.Errorf("unsupported accepted production kind")
	}
	return nil
}
func matchesGovernorBuildRequest(request GovernorBuildRequest, entry ProductionHistoryEntry) bool {
	fact := entry.Observation
	return fact.Operation == request.Operation && fact.CommandID == request.CommandID && fact.CityID == request.CityID && strings.EqualFold(fact.ItemID, request.Item.ID) && fact.ItemKind == request.Item.Kind && fact.Cost == request.Item.Cost && fact.Position == 0 && entry.Revision > request.Revision && fact.Turn >= request.Turn
}

// ReadGovernorBuildHistory fetches at most one bounded authorized page. New
// snapshots never widen a frontier already being drained. The caller persists
// returned progress only with its next real ordinary command/work CAS.
func ReadGovernorBuildHistory(ctx context.Context, input ControllerInput, ledger GovernorBuildLedger, source ProductionHistorySource, limit int) (GovernorBuildLedger, error) {
	if err := validateGovernorBuildLedger(ctx, input, ledger); err != nil {
		return GovernorBuildLedger{}, err
	}
	if source == nil || limit < 1 || limit > MaxCityHistoryPageEntries {
		return GovernorBuildLedger{}, fmt.Errorf("accepted build needs bounded authorized production history")
	}
	through := input.EventSequence
	if ledger.Draining {
		through = ledger.ThroughSequence
	}
	page, err := source.ProductionObservationHistory(ctx, ledger.Identity.GameID, ledger.Identity.PlayerID, through, ledger.Cursor, limit)
	if err != nil {
		return GovernorBuildLedger{}, err
	}
	if page.ThroughSequence != through || len(page.Production) > limit {
		return GovernorBuildLedger{}, fmt.Errorf("accepted history source changed requested bound/frontier")
	}
	return ReplayGovernorBuildHistory(ctx, input, ledger, page)
}

// Replay consumes actual actor history only. Unknown/queued/rejected commands
// have no insertion receipt and never debit demand or silently finish pending
// work. Full failed-command/cancel/war replacement orchestration is separate.
func ReplayGovernorBuildHistory(ctx context.Context, input ControllerInput, ledger GovernorBuildLedger, page ProductionHistoryPage) (GovernorBuildLedger, error) {
	if err := validateGovernorBuildLedger(ctx, input, ledger); err != nil {
		return GovernorBuildLedger{}, err
	}
	if err := admitGovernorProductionPage(input, ledger, page); err != nil {
		return GovernorBuildLedger{}, err
	}
	next, err := cloneGovernorBuildLedger(ledger)
	if err != nil {
		return next, err
	}
	cursor := page.From
	revision, turn := next.LastRevision, next.LastTurn
	byCommand := make(map[string]int, len(next.Requests))
	for i, request := range next.Requests {
		byCommand[request.CommandID] = i
	}
	for _, entry := range page.Production {
		if err := ctx.Err(); err != nil {
			return GovernorBuildLedger{}, err
		}
		if err := validateLedgerProductionFact(input, entry); err != nil {
			return GovernorBuildLedger{}, err
		}
		fact := entry.Observation
		current := ProductionHistoryCursor{Sequence: entry.Sequence, ActorOrdinal: fact.Ordinal}
		if compareProductionCursor(current, cursor) <= 0 || entry.Sequence > page.Next.Sequence || entry.Revision < revision || fact.Turn < turn {
			return GovernorBuildLedger{}, fmt.Errorf("unordered/rewound accepted production fact")
		}
		if entry.Sequence == cursor.Sequence {
			if cursor.ActorOrdinal < 0 || fact.Ordinal != cursor.ActorOrdinal+1 || entry.Revision != revision {
				return GovernorBuildLedger{}, fmt.Errorf("production partial-parent ordinal/revision discontinuity")
			}
		} else if fact.Ordinal != 0 {
			return GovernorBuildLedger{}, fmt.Errorf("production parent did not start at own ordinal0")
		}
		if index, tracked := byCommand[fact.CommandID]; tracked {
			resolved, err := resolvedGovernorBuildRequests(next)
			if err != nil {
				return GovernorBuildLedger{}, err
			}
			if index != resolved || !matchesGovernorBuildRequest(next.Requests[index], entry) {
				return GovernorBuildLedger{}, fmt.Errorf("duplicate/substituted accepted source build receipt")
			}
			next.Receipts = append(next.Receipts, GovernorBuildReceipt{RequestIndex: index, Entry: entry})
		}
		cursor = current
		revision = entry.Revision
		turn = fact.Turn
	}
	if len(page.Production) > 0 && (compareProductionCursor(page.Next, cursor) < 0 || page.Next.ActorOrdinal >= 0 && page.Next != cursor) {
		return GovernorBuildLedger{}, fmt.Errorf("production cursor differs from accepted fact prefix")
	}
	next.Cursor = page.Next
	next.ThroughSequence = page.ThroughSequence
	next.Draining = !page.Complete
	next.LastRevision = revision
	next.LastTurn = turn
	ownedPage, err := json.Marshal(page)
	if err != nil {
		return GovernorBuildLedger{}, err
	}
	var copied ProductionHistoryPage
	if err := json.Unmarshal(ownedPage, &copied); err != nil {
		return GovernorBuildLedger{}, err
	}
	next.LastPage = &copied
	if _, err := next.Demand(); err != nil {
		return GovernorBuildLedger{}, err
	}
	if err := validateGovernorBuildLedger(ctx, input, next); err != nil {
		return GovernorBuildLedger{}, err
	}
	return next, nil
}
