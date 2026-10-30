package ai

import (
	"context"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

// InitializeSettlementRuntimeHistory is an explicit empty-own baseline, not a
// migration or reconstruction of earlier unjournaled cities. Its draft must be
// attached to the next real ordinary action through the original work CAS.
func InitializeSettlementRuntimeHistory(ctx context.Context, batch *ControllerWorkBatch) error {
	if batch == nil {
		return fmt.Errorf("settlement baseline requires work batch")
	}
	in := batch.Input()
	if err := validateOwnedTransportInput(ctx, in); err != nil {
		return err
	}
	old, err := SettlementHistoryFromWork(ctx, in)
	if err != nil || old != nil {
		return err
	}
	if in.Projection.Contract == nil || in.Projection.Contract.Version != 2 {
		return fmt.Errorf("settlement baseline lacks complete own DTO")
	}
	for _, c := range in.Projection.Cities {
		if c.OwnerID == in.Projection.ViewerPlayerID {
			return fmt.Errorf("nonempty native settlement history needs genuine earlier baseline")
		}
	}
	plan, err := PlanObservedSettlement(ctx, in, nil, retail.SettlementPolicy{})
	if err != nil {
		return err
	}
	history, err := BeginOrderedSettlementCityHistory(ctx, in, plan.Memory)
	if err != nil {
		return err
	}
	history.FoundingVersion = in.Projection.Rules.FoundingHistoryVersion
	transition, err := PrepareSettlementHistoryCheckpoint(ctx, in, history)
	if err != nil {
		return err
	}
	return batch.Append(ctx, transition)
}

// DrainSettlementRuntimeHistory consumes the real actor-history reader. It never
// fills intermediate chronology from a current snapshot or bookkeeping command.
func DrainSettlementRuntimeHistory(ctx context.Context, batch *ControllerWorkBatch, source CityHistorySource) error {
	if batch == nil || source == nil {
		return fmt.Errorf("settlement history requires batch/authorized source")
	}
	for pages := 0; pages < 4096; pages++ {
		in := batch.Input()
		memory, err := SettlementHistoryFromWork(ctx, in)
		if err != nil {
			return err
		}
		if memory == nil {
			return fmt.Errorf("settlement history baseline unavailable")
		}
		if !memory.Draining && memory.Cursor == (CityHistoryCursor{Sequence: in.EventSequence, ActorOrdinal: -1}) {
			return nil
		}
		page, err := source.CityObservationHistory(ctx, in.GameID, in.Projection.ViewerPlayerID, in.EventSequence, memory.Cursor, MaxCityHistoryPageEntries)
		if err != nil {
			return err
		}
		next, err := ReplaySettlementCityHistory(ctx, in, *memory, page)
		if err != nil {
			return err
		}
		transition, err := PrepareSettlementHistoryCheckpoint(ctx, in, next)
		if err != nil {
			return err
		}
		if err := batch.Append(ctx, transition); err != nil {
			return err
		}
	}
	return fmt.Errorf("settlement history drain exceeds source work bound")
}
