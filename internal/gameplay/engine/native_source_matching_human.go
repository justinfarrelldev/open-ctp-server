package engine

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/replaycache"
)

// Human matching has no ExecutionTask or execution receipt. Allocate is the
// shared retail Match_Resources(false) kernel, including undercommit release.
// Retained bytes are replayable DATA, never permission to execute an order.
type nativeSourceHumanAllocation struct {
	Identity   retail.ScheduleIdentity `json:"identity"`
	Input      retail.AllocationInput  `json:"input"`
	Allocation retail.Allocation       `json:"allocation"`
}

func newNativeSourceHumanMatching(ctx context.Context, identity retail.ScheduleIdentity, input retail.AllocationInput, ref NativeSourceCallbackReference) (*NativeSourceMatchingPass, error) {
	allocation, err := retail.Allocate(ctx, input)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(nativeSourceHumanAllocation{Identity: identity, Input: input, Allocation: allocation})
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	return &NativeSourceMatchingPass{Human: true, Callback: ref, Checkpoint: freezePassCheckpoint(raw), Digest: hex.EncodeToString(sum[:])}, nil
}

func decodeNativeSourceHumanMatching(ctx context.Context, p *NativeSourceMatchingPass, identity retail.ScheduleIdentity) (nativeSourceHumanAllocation, error) {
	read, err := readHumanMatching(ctx, p, identity)
	return read.owned(), err
}

// A cache hit is immutable. Observers can test historical facts without
// receiving writable slices; owned detaches it for mutable consumers.
type humanAllocationRead struct {
	replay nativeSourceHumanAllocation
	cached bool
}

func (h humanAllocationRead) owned() nativeSourceHumanAllocation {
	if h.cached {
		return cloneHumanAllocation(h.replay)
	}
	return h.replay
}

func (h humanAllocationRead) emptyPredecessor() bool {
	in := h.replay.Input
	return len(in.Initial) == 0 && len(in.Previous) == 0 && in.PriorDemand == nil && !in.ResetPrior
}
func (h humanAllocationRead) sameInput(in retail.AllocationInput) bool {
	return equalSortAllocationInput(h.replay.Input, in)
}

func readHumanMatching(ctx context.Context, p *NativeSourceMatchingPass, identity retail.ScheduleIdentity) (humanAllocationRead, error) {
	if p == nil || !p.Human || p.Move != nil || p.ClearOnly != nil || p.Founding != nil || p.Completion != nil || p.NoActionTail != nil {
		return humanAllocationRead{}, ErrNativeSourceFrameUnavailable
	}
	// Only non-cancellable validation replays may reuse a result. Live
	// contexts still observe every kernel cancellation checkpoint.
	cacheable := ctx == context.Background() && replaycache.EligibleTiered(p.Checkpoint.bytes(), p.Digest)
	if cacheable {
		if cached, ok := replaycache.LookupTiered(&humanAllocationReplays, p.Checkpoint.raw, p.Digest); ok && cached.Identity == identity {
			return humanAllocationRead{replay: cached, cached: true}, nil
		}
	}
	cp, err := decodeHumanMatchingMiss(ctx, p, identity, cacheable)
	return humanAllocationRead{replay: cp}, err
}

func decodeHumanMatchingMiss(ctx context.Context, p *NativeSourceMatchingPass, identity retail.ScheduleIdentity, cacheable bool) (nativeSourceHumanAllocation, error) {
	var cp nativeSourceHumanAllocation
	if err := decodeNativeGenesisObject(p.Checkpoint.bytes(), &cp); err != nil {
		return cp, err
	}
	canonical, err := json.Marshal(cp)
	if err != nil {
		return cp, err
	}
	sum := sha256.Sum256(canonical)
	if cp.Identity != identity || !bytes.Equal(canonical, p.Checkpoint.bytes()) || hex.EncodeToString(sum[:]) != p.Digest {
		return cp, ErrNativeSourceFrameUnavailable
	}
	allocation, err := retail.Allocate(ctx, cp.Input)
	if err != nil {
		return cp, err
	}
	if !reflect.DeepEqual(allocation, cp.Allocation) {
		return cp, ErrNativeSourceFrameUnavailable
	}
	if cacheable {
		rememberHumanAllocation(p, cp)
	}
	return cp, nil
}

// Current owner/invocation only: subsequent ProcessMatches cycles classify
// squads but must not discard the already committed resources or execute them.
func nativeSourceHumanMatchingCycles(state State, actor string, w *NativeSourceSchedulerWork, ref NativeSourceCallbackReference) bool {
	p, known := playerByIDValue(state, actor)
	if !known || p.Controller != ControllerHuman || w == nil || w.Matching == nil || !w.Matching.Human {
		return false
	}
	old := w.Matching.Callback
	return old.Actor == actor && old.EventActor == actor && ref.Actor == actor && ref.EventActor == actor && ref.Version == old.Version && ref.FrameStage == NativeSourceStageCallback && ref.SubjectID == "" && ref.EventSerial > old.EventSerial && ref.PlayerRound == old.PlayerRound && ref.ParticipantInvocation == old.ParticipantInvocation && ref.FrameTurn == old.FrameTurn && ref.NativeIdentityHash == old.NativeIdentityHash && ref.RulesHash == old.RulesHash && ref.ProgramHash == old.ProgramHash && ref.MatchCycle > old.MatchCycle && ref.FrameGeneration > old.FrameGeneration && ref.EventKind == NativeSourceEventProcessMatches && ((ref.Callback == NativeSourceCallbackMatchResources && ref.CallbackOrdinal == 1) || (ref.Callback == NativeSourceCallbackProcessSquadChanges && ref.CallbackOrdinal == 0))
}

// The kernel encodes no plans as nil; live scheduler work distinguishes a
// known-empty list from missing work. Keep archived kernel bytes unchanged.
func nativeSourceKnownPlans(plans []retail.AllocationPlan) []retail.AllocationPlan {
	if plans == nil {
		return []retail.AllocationPlan{}
	}
	return plans
}

// Publish only actual shared-kernel writes. Strength stays constructor-zero for
// squads that never reached a commit attempt; no execution flags are changed.
func publishNativeSourceAllocation(work *NativeSourceSchedulerWork, input retail.AllocationInput, allocation retail.Allocation) error {
	work.Matches = nativeSourceKnownPlans(allocation.Plans)
	work.CommittedAgents = int32(len(allocation.Committed))
	for _, id := range allocation.PrunedGoalIDs {
		for _, g := range input.Goals {
			if g.ID == id {
				work.PrunedCounts[g.TypeID]++
			}
		}
	}
	for _, write := range allocation.StrengthWrites {
		for i := range work.Squads {
			for j := range work.Squads[i].Agents {
				a := &work.Squads[i].Agents[j]
				if a.ID == write.AgentID {
					if a.Strength != write.Before {
						return ErrNativeSourceFrameUnavailable
					}
					a.Strength = write.After
				}
			}
		}
	}
	return nil
}

func nativeSourceHumanMatchingCurrent(state State, actor string, w *NativeSourceSchedulerWork, ref NativeSourceCallbackReference) bool {
	if nativeSourceHumanMatchingCycles(state, actor, w, ref) {
		return true
	}
	p, known := playerByIDValue(state, actor)
	return known && p.Controller == ControllerHuman && w != nil && w.Matching != nil && w.Matching.Human && w.Matching.Callback == ref
}
