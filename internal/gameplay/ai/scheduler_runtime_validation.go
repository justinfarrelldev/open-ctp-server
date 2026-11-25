package ai

import (
	"context"
	"fmt"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

// validateSchedulerGoalHeader is structural, NOT program/priority/birth semantic
// admission. It is safe for the parent's generic root gate without a registry.
func validateSchedulerGoalHeader(ctx context.Context, in ControllerInput, r SchedulerRuntime) error {
	g := r.Goals
	w := in.Projection.World
	if !controllerHashValid(r.PolicyHash) || w == nil || g.Schema != GoalMemoryVersion || g.Identity != in.Identity() || g.LastRevision != r.CreatedRevision || g.LastTurn != r.CreatedTurn || g.Grid != (retail.AnalysisGridConfig{Width: w.Width, Height: w.Height, Resolution: 1, WrapX: w.WrapX, WrapY: w.WrapY}) || g.OriginX != w.MinX || g.OriginY != w.MinY || len(g.Live) > MaxPersistentGoals || len(g.Pending) > MaxPersistentGoals-len(g.Live) {
		return fmt.Errorf("invalid embedded scheduler goal birth/header")
	}
	if err := retail.ValidateAnalysisGridConfig(g.Grid); err != nil {
		return err
	}
	ids := map[string]bool{}
	sequences := map[uint64]bool{}
	previousType := uint32(0)
	maxLive, previousPending := uint64(0), uint64(0)
	for collection, goals := range [][]GoalInstance{g.Live, g.Pending} {
		for index, goal := range goals {
			if err := ctx.Err(); err != nil {
				return err
			}
			t := goal.Target
			if goal.ID != goalInstanceID(goal.Sequence) || goal.Sequence == 0 || goal.Sequence > g.LastSequence || !ownObservationID(goal.DefinitionID) || ids[goal.ID] || sequences[goal.Sequence] || t.Kind != retail.MapGoalSettle || !t.PositionKnown || t.X < 0 || t.X >= g.Grid.Width || t.Y < 0 || t.Y >= g.Grid.Height || t.CityID != "" || t.ArmyID != "" || t.UnitID != "" {
				return fmt.Errorf("invalid embedded source goal identity/target")
			}
			ids[goal.ID] = true
			sequences[goal.Sequence] = true
			if collection == 0 {
				if index > 0 && goal.TypeOrder < previousType {
					return fmt.Errorf("embedded source goal order changed")
				}
				previousType = goal.TypeOrder
				maxLive = max(maxLive, goal.Sequence)
			} else {
				if goal.Sequence <= maxLive || goal.Sequence <= previousPending {
					return fmt.Errorf("embedded callback birth order changed")
				}
				previousPending = goal.Sequence
			}
		}
	}
	centers := map[string]bool{}
	for _, c := range r.Centers {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !c.Estimated || c.Complete || !ownObservationID(c.PlayerID) || c.PlayerID == in.Projection.ViewerPlayerID || centers[c.PlayerID] || c.Bounds.Grid != g.Grid {
			return fmt.Errorf("invalid observed foreign center header")
		}
		if _, err := retail.RestoreEmpireBounds(c.Bounds); err != nil {
			return err
		}
		centers[c.PlayerID] = true
	}
	return nil
}

// ValidateSettlementSchedulerDraft is the parent's structural anti-laundering
// gate for original/final SAME-snapshot root drafts. It preserves immutable
// generation births and tombstones; it does NOT certify source outcomes/bids.
// Production callers MUST ALSO compile the pinned retained active policy and
// use PrepareSettlementSchedulerCheckpoint (exact source-step reexecution).
func ValidateSettlementSchedulerDraft(ctx context.Context, before, after ControllerInput) error {
	if ctx == nil {
		return fmt.Errorf("scheduler draft requires context")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if before.Identity() != after.Identity() || before.EventSequence != after.EventSequence || before.Projection.Revision != after.Projection.Revision || before.Projection.Turn != after.Projection.Turn {
		return fmt.Errorf("scheduler draft changed observed frame")
	}
	old, err := SettlementSchedulerFromWork(ctx, before, nil)
	if err != nil {
		return err
	}
	next, err := SettlementSchedulerFromWork(ctx, after, nil)
	if err != nil {
		return err
	}
	if next == nil {
		if old != nil {
			return fmt.Errorf("scheduler birth/tombstones cannot disappear")
		}
		return nil
	}
	if err := validateSettlementSchedulerExternalResources(ctx, after, *next); err != nil {
		return err
	}
	if err := normalizeSchedulerCoastalTransportBirth(old, next, after); err != nil {
		return err
	}
	if old == nil {
		if next.Generation != 1 || next.CreatedTurn != after.Projection.Turn || next.CreatedRevision != after.Projection.Revision {
			return fmt.Errorf("scheduler first birth was backdated")
		}
		return nil
	}
	if err := validateGoalCheckpointProgress(ctx, old.Goals, next.Goals); err != nil {
		return err
	}
	if next.Generation != old.Generation {
		if old.Generation == ^uint64(0) || next.Generation != old.Generation+1 || !old.Schedule.Done || next.CreatedTurn <= old.CreatedTurn || next.CreatedTurn != after.Projection.Turn || next.CreatedRevision != after.Projection.Revision {
			return fmt.Errorf("scheduler generation rewound/advanced before source pass boundary")
		}
		return nil
	}
	oldBirth, newBirth := *old, *next
	oldBirth.Schedule = retail.ScheduleCheckpoint{}
	newBirth.Schedule = retail.ScheduleCheckpoint{}
	oldBirth.Body = nil
	newBirth.Body = nil
	oldBirth.Transport, newBirth.Transport = nil, nil
	oldBirth.TransportAction, newBirth.TransportAction = nil, nil
	if !reflect.DeepEqual(oldBirth, newBirth) {
		return fmt.Errorf("scheduler immutable goal/cohort/observation birth rebound")
	}
	if next.Schedule.Serial < old.Schedule.Serial {
		return fmt.Errorf("scheduler task birth counter rewound")
	}
	// Only native execution availability and completion may change within this
	// pass's allocation input; no caller-repriced priorities/bids/recruitment.
	a, b := old.Schedule.Input, next.Schedule.Input
	if len(a.Goals) != len(b.Goals) || len(a.Squads) != len(b.Squads) {
		return fmt.Errorf("scheduler allocation birth roster changed")
	}
	for i := range a.Goals {
		if a.Goals[i].Complete && !b.Goals[i].Complete {
			return fmt.Errorf("scheduler completed source goal resurrected")
		}
		a.Goals[i].Complete = false
		b.Goals[i].Complete = false
	}
	for i := range a.Squads {
		if len(a.Squads[i].Agents) != len(b.Squads[i].Agents) {
			return fmt.Errorf("scheduler source squad birth changed")
		}
		for j := range a.Squads[i].Agents {
			if !a.Squads[i].Agents[j].Executable && b.Squads[i].Agents[j].Executable {
				return fmt.Errorf("scheduler spent source army reenabled within pass")
			}
			a.Squads[i].Agents[j].Executable = false
			b.Squads[i].Agents[j].Executable = false
		}
	}
	if !reflect.DeepEqual(a, b) {
		return fmt.Errorf("scheduler immutable priority/bid/class/force birth rebound")
	}
	return nil
}
