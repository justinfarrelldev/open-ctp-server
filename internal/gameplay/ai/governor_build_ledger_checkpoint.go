package ai

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

const governorBuildWorkKey = "governor_build"
const governorBuildWorkVersion = "ctp2-source-accepted-build-work-v1"
const MaxGovernorBuildWorkBytes = 4 << 20

type governorBuildWork struct {
	Schema     string               `json:"schema"`
	Identity   ControllerIdentity   `json:"identity"`
	Generation uint64               `json:"generation"`
	Ledger     *GovernorBuildLedger `json:"ledger,omitempty"`
}

func validateGovernorBuildLedger(ctx context.Context, input ControllerInput, ledger GovernorBuildLedger) error {
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return err
	}
	resolved, err := resolvedGovernorBuildRequests(ledger)
	if err != nil {
		return err
	}
	if ledger.Schema != GovernorBuildLedgerVersion || ledger.Identity != input.Identity() || ledger.Generation == 0 || ledger.CreatedRevision < 0 || ledger.CreatedRevision > input.Projection.Revision || ledger.CreatedTurn < 0 || ledger.CreatedTurn > input.Projection.Turn || ledger.Baseline.ActorOrdinal != -1 || !validProductionCursor(ledger.Baseline) || !validProductionCursor(ledger.Cursor) || compareProductionCursor(ledger.Cursor, ledger.Baseline) < 0 || ledger.ThroughSequence < ledger.Cursor.Sequence || ledger.ThroughSequence > input.EventSequence || ledger.LastRevision < ledger.CreatedRevision || ledger.LastRevision > input.Projection.Revision || ledger.LastTurn < ledger.CreatedTurn || ledger.LastTurn > input.Projection.Turn || ledger.Draining == (ledger.Cursor.Sequence == ledger.ThroughSequence && ledger.Cursor.ActorOrdinal == -1) || len(ledger.Requests) > MaxGovernorBuildRequests || len(ledger.Receipts) > len(ledger.Requests) || len(ledger.Requests)-resolved > 1 {
		return fmt.Errorf("invalid/foreign source accepted-build ledger")
	}
	if err := validateGovernorCityPass(ctx, input, ledger); err != nil {
		return err
	}
	commands, cities := make(map[string]bool), make(map[string]bool)
	lastRevision, lastTurn := ledger.CreatedRevision, ledger.CreatedTurn
	for _, request := range ledger.Requests {
		if err := ctx.Err(); err != nil {
			return err
		}
		choice := request.Decision.Choice
		if err := validateGovernorReplacementRequest(ledger, request); err != nil {
			return err
		}
		if !ownObservationID(request.CommandID) || request.Operation != "" && request.Operation != "edit" || !ownObservationID(request.CityID) || commands[request.CommandID] || cities[request.CityID] || request.Revision < lastRevision || request.Revision > input.Projection.Revision || request.Turn < lastTurn || request.Turn > input.Projection.Turn || request.Decision.CatalogHash != input.CatalogHash || !ownObservationID(request.Decision.SequenceID) || request.Decision.SequenceOrdinal < 0 || request.Item.ID == "" || request.Item.EntryID != "" || request.Item.Cost < 0 || request.Item.Kind != choice.Kind {
			return fmt.Errorf("invalid/rebound source build request")
		}
		if choice.Kind == engine.ProductionUnit {
			if choice.Role < 0 || choice.Role >= retail.UnitRoleCount || !strings.EqualFold(choice.ItemID, request.Item.ID) {
				return fmt.Errorf("source accepted unit lacks own typed role")
			}
		} else {
			if choice.Role != retail.UnitRoleCount {
				return fmt.Errorf("nonunit source request acquired unit debit role")
			}
			switch choice.Kind {
			case engine.ProductionBuilding, engine.ProductionWonder:
				if !strings.EqualFold(choice.ItemID, request.Item.ID) {
					return fmt.Errorf("source city item rebound")
				}
			case engine.ProductionCapitalization, engine.ProductionInfrastructure:
			default:
				return fmt.Errorf("invalid source production request kind")
			}
		}
		commands[request.CommandID] = true
		cities[request.CityID] = true
		lastRevision = request.Revision
		lastTurn = request.Turn
	}
	seenEntries := make(map[string]bool)
	previous := ledger.Baseline
	revision := ledger.CreatedRevision
	turn := ledger.CreatedTurn
	for _, receipt := range ledger.Receipts {
		if err := validateLedgerProductionFact(input, receipt.Entry); err != nil {
			return err
		}
		entry := receipt.Entry
		cursor := ProductionHistoryCursor{Sequence: entry.Sequence, ActorOrdinal: entry.Observation.Ordinal}
		if !matchesGovernorBuildRequest(ledger.Requests[receipt.RequestIndex], entry) || compareProductionCursor(cursor, previous) <= 0 || compareProductionCursor(cursor, ledger.Cursor) > 0 || entry.Revision < revision || entry.Observation.Turn < turn || seenEntries[entry.Observation.EntryID] {
			return fmt.Errorf("invalid/duplicate source accepted build receipt")
		}
		previous = cursor
		revision = entry.Revision
		turn = entry.Observation.Turn
		seenEntries[entry.Observation.EntryID] = true
		if receipt.RequestIndex+1 < len(ledger.Requests) && ledger.Requests[receipt.RequestIndex+1].Revision < entry.Revision {
			return fmt.Errorf("next source request predates actual accepted body")
		}
	}
	if err := validateGovernorRejectionHistory(input, ledger); err != nil {
		return err
	}
	if err := validateGovernorBuildFailures(ctx, input, ledger); err != nil {
		return err
	}
	if ledger.LastPage != nil {
		page := ledger.LastPage
		if page.Schema != ProductionHistoryPageVersion || page.GameID != input.GameID || page.PlayerID != input.Projection.ViewerPlayerID || page.RulesHash != input.RulesHash || page.CatalogHash != input.CatalogHash || page.Next != ledger.Cursor || page.ThroughSequence != ledger.ThroughSequence || page.Complete == ledger.Draining || len(page.Production) > MaxCityHistoryPageEntries {
			return fmt.Errorf("invalid last accepted history page binding")
		}
	} else if ledger.Cursor != ledger.Baseline || ledger.Draining || len(ledger.Receipts) > 0 {
		return fmt.Errorf("source build ledger progress has no history page")
	}
	if _, err := ledger.Demand(); err != nil {
		return err
	}
	return ctx.Err()
}
func readGovernorBuildWork(ctx context.Context, input ControllerInput, root map[string]json.RawMessage) (governorBuildWork, error) {
	work := governorBuildWork{Schema: governorBuildWorkVersion, Identity: input.Identity()}
	raw, present := root[governorBuildWorkKey]
	if !present {
		return work, nil
	}
	if err := decodeCanonicalControllerEnvelope(ctx, raw, MaxGovernorBuildWorkBytes, &work); err != nil {
		return work, err
	}
	if work.Schema != governorBuildWorkVersion || work.Identity != input.Identity() {
		return work, fmt.Errorf("foreign/unsupported accepted build work")
	}
	if work.Ledger != nil {
		if work.Ledger.Generation != work.Generation {
			return work, fmt.Errorf("accepted build generation mismatch")
		}
		if err := validateGovernorBuildLedger(ctx, input, *work.Ledger); err != nil {
			return work, err
		}
		if err := validateControllerComponentTurn(input, work.Ledger.CreatedTurn); err != nil {
			return work, err
		}
	}
	return work, ctx.Err()
}
func governorBuildLedgerFromRoot(ctx context.Context, input ControllerInput, root map[string]json.RawMessage) (*GovernorBuildLedger, error) {
	work, err := readGovernorBuildWork(ctx, input, root)
	return work.Ledger, err
}
func GovernorBuildLedgerFromWork(ctx context.Context, input ControllerInput) (*GovernorBuildLedger, error) {
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return nil, err
	}
	root, err := controllerWorkRoot(ctx, input)
	if err != nil {
		return nil, err
	}
	return governorBuildLedgerFromRoot(ctx, input, root)
}
func sameGovernorLedger(a, b *GovernorBuildLedger) bool {
	left, err := json.Marshal(a)
	if err != nil {
		return false
	}
	right, err := json.Marshal(b)
	return err == nil && bytes.Equal(left, right)
}
func PrepareGovernorBuildLedgerCheckpoint(ctx context.Context, input ControllerInput, next *GovernorBuildLedger) (*engine.AIWorkTransition, error) {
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
	previous := work.Ledger
	if next == nil {
		if previous == nil {
			return nil, nil
		}
		resolved, err := resolvedGovernorBuildRequests(*previous)
		if err != nil {
			return nil, err
		}
		if previous.Draining || !governorRejectionsCurrent(input, *previous) || len(previous.Requests) != resolved || previous.CityPass != nil && len(previous.CityPass.Visits) != len(previous.CityPass.CityIDs) {
			return nil, fmt.Errorf("source build ledger cannot clear pending/unconsumed work")
		}
	} else {
		if err := validateGovernorBuildLedger(ctx, input, *next); err != nil {
			return nil, err
		}
		if previous == nil {
			born, err := BeginGovernorBuildLedger(ctx, input, next.BaseDemand)
			if next.CityPass != nil {
				born, err = beginGovernorCityPass(ctx, input, next.CityPass.Policy, next.BaseDemand, next.CityPass.WarBoundary)
			}
			if err != nil {
				return nil, err
			}
			if next.RejectionHistory != nil {
				enabled, enableErr := EnableGovernorBuildRejectionHistory(ctx, input, *born)
				if enableErr != nil {
					return nil, enableErr
				}
				born = &enabled
			}
			if !sameGovernorLedger(born, next) {
				if next.CityPass != nil {
					expected, err := replayGovernorCityStep(ctx, input, *born, *next)
					if err != nil {
						return nil, err
					}
					if !sameGovernorLedger(&expected, next) {
						return nil, fmt.Errorf("native city pass birth lacks current ordered step")
					}
				} else {
					if len(next.Requests) != 1 || len(next.Receipts) != 0 || len(next.Failures) != 0 {
						return nil, fmt.Errorf("source ledger birth borrowed past receipts")
					}
					request := next.Requests[0]
					tracked, err := replayGovernorBuildRequest(ctx, input, *born, request)
					if err != nil {
						return nil, err
					}
					if !sameGovernorLedger(&tracked, next) {
						return nil, fmt.Errorf("source ledger is not current birth/request")
					}
				}
			}
		} else if !sameGovernorLedger(previous, next) {
			if previous.Schema != next.Schema || previous.OutcomeVersion != next.OutcomeVersion || previous.Identity != next.Identity || previous.Generation != next.Generation || previous.CreatedRevision != next.CreatedRevision || previous.CreatedTurn != next.CreatedTurn || previous.Baseline != next.Baseline || !reflect.DeepEqual(previous.BaseDemand, next.BaseDemand) {
				return nil, fmt.Errorf("source build demand/baseline/birth rebound")
			}
			if (previous.RejectionHistory == nil) != (next.RejectionHistory == nil) || previous.RejectionHistory != nil && (previous.RejectionHistory.Schema != next.RejectionHistory.Schema || previous.RejectionHistory.Baseline != next.RejectionHistory.Baseline) {
				return nil, fmt.Errorf("source rejection outcome policy/baseline rebound")
			}
			var expected GovernorBuildLedger
			if !reflect.DeepEqual(previous.RejectionHistory, next.RejectionHistory) {
				if next.RejectionHistory == nil || next.RejectionHistory.LastPage == nil {
					return nil, fmt.Errorf("source rejection progress lacks bounded evidence")
				}
				expected, err = ReplayGovernorBuildRejections(ctx, input, *previous, *next.RejectionHistory.LastPage)
			} else if !reflect.DeepEqual(previous.CityPass, next.CityPass) {
				expected, err = replayGovernorCityStep(ctx, input, *previous, *next)
			} else if !reflect.DeepEqual(previous.LastPage, next.LastPage) {
				if next.LastPage == nil {
					return nil, fmt.Errorf("source accepted evidence disappeared")
				}
				expected, err = ReplayGovernorBuildHistory(ctx, input, *previous, *next.LastPage)
			} else if len(next.Failures) == len(previous.Failures)+1 {
				var known bool
				expected, known, err = RejectGovernorBuildRequest(ctx, input, *previous)
				if err == nil && !known {
					return nil, fmt.Errorf("source failure lacks actual current owner notification")
				}
			} else if len(next.Requests) == len(previous.Requests)+1 {
				request := next.Requests[len(next.Requests)-1]
				expected, err = replayGovernorBuildRequest(ctx, input, *previous, request)
			} else {
				return nil, fmt.Errorf("source demand changed without request/accepted-page transition")
			}
			if err != nil {
				return nil, err
			}
			if !sameGovernorLedger(&expected, next) {
				return nil, fmt.Errorf("source requests/receipts/cursor lack exact accepted transition")
			}
		}
		work.Generation = next.Generation
	}
	work.Ledger = next
	raw, err := json.Marshal(work)
	if err != nil {
		return nil, err
	}
	if len(raw) > MaxGovernorBuildWorkBytes {
		return nil, fmt.Errorf("source accepted-build work exceeds bound")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	return prepareControllerComponentWork(input, root, governorBuildWorkKey, raw, hex.EncodeToString(sum[:]))
}
