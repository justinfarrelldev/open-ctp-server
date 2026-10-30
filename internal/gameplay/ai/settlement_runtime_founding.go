package ai

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// SettlementFoundingProof is retained PER immutable pending task/cohort. It is
// captured only from matching post-success owner history, never city presence.
// Source provenance must ALSO be authenticated by the parent's history gateway.
type SettlementFoundingProof struct {
	TaskID       string `json:"task_id"`
	Generation   uint64 `json:"generation"`
	Serial       uint64 `json:"serial"`
	CityID       string `json:"city_id"`
	TileID       string `json:"tile_id"`
	UnitID       string `json:"unit_id"`
	CommandID    string `json:"command_id"`
	Sequence     int64  `json:"sequence"`
	ActorOrdinal int    `json:"actor_ordinal"`
	Revision     int64  `json:"revision"`
	Turn         int    `json:"turn"`
}
type schedulerFoundingRequest struct {
	proof                          SettlementFoundingProof
	issuedRevision, issuedSequence int64
}

func schedulerFoundingCommandID(taskID string) string {
	return "source-found-" + strings.TrimPrefix(taskID, "retail-task-")
}

// This bounded v1 currently has one active native body. Return a task-indexed
// collection deliberately: a future multi-pending coordinator must supply ALL
// immutable outstanding bodies; an actor-global newest-only proof is forbidden.
func pendingSchedulerFoundings(ctx context.Context, in ControllerInput) ([]schedulerFoundingRequest, error) {
	runtime, err := SettlementSchedulerFromWork(ctx, in, nil)
	if err != nil || runtime == nil || runtime.Body == nil || runtime.Body.SettlerID == "" {
		return nil, err
	}
	b := runtime.Body
	return []schedulerFoundingRequest{{proof: SettlementFoundingProof{TaskID: b.TaskID, Generation: runtime.Generation, Serial: runtime.Schedule.Serial, CityID: b.CityID, TileID: b.TargetTileID, UnitID: b.SettlerID, CommandID: b.CommandID}, issuedRevision: b.IssuedRevision, issuedSequence: b.IssuedSequence}}, nil
}
func validateSettlementFoundingMemory(ctx context.Context, m SettlementEventMemory) error {
	if m.FoundingVersion == "" {
		if len(m.FoundingProofs) > 0 {
			return fmt.Errorf("legacy history cannot certify founding bodies")
		}
		return nil
	}
	if m.FoundingVersion != rules.OriginalFoundingHistoryVersion || m.CityOrderVersion != NativeCityOrderVersion || len(m.FoundingProofs) > MaxPersistentGoals {
		return fmt.Errorf("unsupported/unbounded founding proof history")
	}
	previous := ""
	for _, p := range m.FoundingProofs {
		if err := ctx.Err(); err != nil {
			return err
		}
		cursor := CityHistoryCursor{Sequence: p.Sequence, ActorOrdinal: p.ActorOrdinal}
		if !strings.HasPrefix(p.TaskID, "retail-task-") || !controllerHashValid(strings.TrimPrefix(p.TaskID, "retail-task-")) || p.TaskID <= previous || p.Generation == 0 || p.Serial == 0 || p.CityID != schedulerTaskCityID(p.TaskID) || p.CommandID != schedulerFoundingCommandID(p.TaskID) || !ownObservationID(p.UnitID) || !ownObservationID(p.TileID) || p.Sequence < 1 || p.ActorOrdinal < 0 || !validCityHistoryCursor(cursor) || compareCityHistoryCursor(cursor, m.Cursor) > 0 || p.Revision < 1 || p.Revision > m.State.LastRevision || p.Turn < 0 || p.Turn > m.State.LastTurn {
			return fmt.Errorf("invalid/rebound founding task proof")
		}
		previous = p.TaskID
	}
	return nil
}
func captureSettlementFoundingProofs(ctx context.Context, in ControllerInput, m *SettlementEventMemory, page CityHistoryPage) error {
	requests, err := pendingSchedulerFoundings(ctx, in)
	if err != nil {
		return err
	}
	proofs := make(map[string]SettlementFoundingProof, len(m.FoundingProofs))
	for _, proof := range m.FoundingProofs {
		proofs[proof.TaskID] = proof
	}
	for _, entry := range page.Cities {
		if err := ctx.Err(); err != nil {
			return err
		}
		fact := entry.Observation
		if fact.Founding == nil {
			continue
		}
		if fact.Kind != engine.AICityCreated || in.Projection.Rules == nil || in.Projection.Rules.FoundingHistoryVersion != rules.OriginalFoundingHistoryVersion {
			return fmt.Errorf("unbound founding body fact")
		}
		if err := fact.Founding.Validate(); err != nil {
			return err
		}
		if m.FoundingVersion == "" {
			continue
		}
		for _, request := range requests {
			p := request.proof
			if fact.CityID != p.CityID || fact.TileID != p.TileID || fact.Founding.CommandID != p.CommandID || fact.Founding.UnitID != p.UnitID {
				continue
			}
			if entry.Revision <= request.issuedRevision || entry.Sequence <= request.issuedSequence {
				return fmt.Errorf("founding body proof predates issued task")
			}
			p.Sequence, p.ActorOrdinal, p.Revision, p.Turn = entry.Sequence, fact.Ordinal, entry.Revision, fact.Turn
			if _, duplicate := proofs[p.TaskID]; duplicate {
				return fmt.Errorf("duplicate actual founding task result")
			}
			proofs[p.TaskID] = p
		}
	}
	if len(proofs) > MaxPersistentGoals {
		return fmt.Errorf("founding proof index exceeds bound")
	}
	m.FoundingProofs = make([]SettlementFoundingProof, 0, len(proofs))
	for _, p := range proofs {
		m.FoundingProofs = append(m.FoundingProofs, p)
	}
	sort.Slice(m.FoundingProofs, func(i, j int) bool { return m.FoundingProofs[i].TaskID < m.FoundingProofs[j].TaskID })
	return nil
}
func provedSchedulerFounding(ctx context.Context, in ControllerInput, r SchedulerRuntime) (bool, error) {
	if r.Body == nil || r.Body.SettlerID == "" {
		return false, nil
	}
	memory, err := SettlementHistoryFromWork(ctx, in)
	if err != nil || memory == nil {
		return false, err
	}
	if memory.FoundingVersion != rules.OriginalFoundingHistoryVersion || memory.Draining || memory.Cursor != (CityHistoryCursor{Sequence: in.EventSequence, ActorOrdinal: -1}) {
		return false, nil
	}
	b := r.Body
	for _, p := range memory.FoundingProofs {
		if p.TaskID == b.TaskID && p.Generation == r.Generation && p.Serial == r.Schedule.Serial && p.CityID == b.CityID && p.TileID == b.TargetTileID && p.UnitID == b.SettlerID && p.CommandID == b.CommandID && p.Sequence > b.IssuedSequence && p.Revision > b.IssuedRevision {
			return true, nil
		}
	}
	return false, nil
}
func schedulerFoundingTerminal(r *SchedulerRuntime, p SettlementFoundingProof) bool {
	return r != nil && (r.Generation > p.Generation || r.Generation == p.Generation && r.Schedule.Serial >= p.Serial && r.Schedule.LastReceipt != nil && (r.Body == nil || r.Body.TaskID != p.TaskID))
}
func validateSettlementFoundingCheckpoint(ctx context.Context, in ControllerInput, previous *SettlementEventMemory, next SettlementEventMemory) error {
	if previous == nil {
		if len(next.FoundingProofs) > 0 {
			return fmt.Errorf("founding baseline cannot invent body results")
		}
		return nil
	}
	if previous.FoundingVersion != next.FoundingVersion {
		return fmt.Errorf("founding proof policy cannot migrate/rebind saved history")
	}
	if next.FoundingVersion == "" {
		return nil
	}
	if previous.Cursor != next.Cursor {
		if next.CityOrderPage == nil {
			return fmt.Errorf("founding history progress requires actual owner page")
		}
		expected, err := ReplaySettlementCityHistory(ctx, in, *previous, *next.CityOrderPage)
		if err != nil {
			return err
		}
		if !slices.Equal(expected.FoundingProofs, next.FoundingProofs) {
			return fmt.Errorf("founding proofs differ from exact owner replay")
		}
		return nil
	}
	// Same-cursor changes may only discard a genuinely terminal task's proof.
	// No new result or replacement comes from an opaque checksum/current city.
	kept := map[string]SettlementFoundingProof{}
	for _, p := range next.FoundingProofs {
		kept[p.TaskID] = p
	}
	runtime, err := SettlementSchedulerFromWork(ctx, in, nil)
	if err != nil {
		return err
	}
	for _, old := range previous.FoundingProofs {
		if p, ok := kept[old.TaskID]; ok {
			if p != old {
				return fmt.Errorf("founding proof rebound")
			}
			delete(kept, old.TaskID)
		} else if !schedulerFoundingTerminal(runtime, old) {
			return fmt.Errorf("pending founding proof discarded before native terminal step")
		}
	}
	if len(kept) > 0 {
		return fmt.Errorf("founding proof invented without actor history")
	}
	return nil
}
func cleanupTerminalSettlementFoundings(ctx context.Context, batch *ControllerWorkBatch) error {
	in := batch.Input()
	memory, err := SettlementHistoryFromWork(ctx, in)
	if err != nil || memory == nil || len(memory.FoundingProofs) == 0 {
		return err
	}
	runtime, err := SettlementSchedulerFromWork(ctx, in, nil)
	if err != nil {
		return err
	}
	next := *memory
	next.FoundingProofs = make([]SettlementFoundingProof, 0, len(memory.FoundingProofs))
	for _, p := range memory.FoundingProofs {
		if !schedulerFoundingTerminal(runtime, p) {
			next.FoundingProofs = append(next.FoundingProofs, p)
		}
	}
	if len(next.FoundingProofs) == len(memory.FoundingProofs) {
		return nil
	}
	transition, err := PrepareSettlementHistoryCheckpoint(ctx, in, next)
	if err != nil {
		return err
	}
	return batch.Append(ctx, transition)
}
