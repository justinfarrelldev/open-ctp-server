package ai

import (
	"context"
	"fmt"
	"reflect"
	"sort"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

const EarlyCadenceVersionV2 = "ctp2-source-early-cadence-v2"
const EarlyCadenceReconciliationVersion = "ctp2-source-early-reconciliation-v1"

// Invocation snapshots exclude administrative reconciliation history, preventing
// recursive archives. All source invocation fields, including exact pending
// birth/token/turn/pins and actually retained strategy, remain immutable.
type EarlyCadenceInvocation StrategicCheckpoint

type EarlyCadenceArchive struct {
	Generation  uint64                 `json:"generation"`
	Disposition string                 `json:"disposition"`
	Invocation  EarlyCadenceInvocation `json:"invocation"`
}
type EarlyCadenceReference struct {
	Identity      ControllerIdentity  `json:"identity"`
	Generation    uint64              `json:"generation"`
	Turn          int                 `json:"turn"`
	StartRevision int64               `json:"start_revision"`
	StartSequence int64               `json:"start_sequence"`
	Pending       EarlyCadencePending `json:"pending"`
}
type EarlyCadenceSettlement struct {
	Reference   EarlyCadenceReference `json:"reference"`
	Disposition string                `json:"disposition"`
	Revision    int64                 `json:"revision"`
	Sequence    int64                 `json:"sequence"`
	Outcome     *EarlyCadenceOutcome  `json:"outcome,omitempty"`
}

// EarlyCadenceReconciliation retains one nonrecursive invocation snapshot and
// exact live origins. UnknownCount conserves compacted UNKNOWN retirements; it
// never represents completed callbacks or inferred failures.
type EarlyCadenceReconciliation struct {
	Version      string                   `json:"version"`
	Generation   uint64                   `json:"generation"`
	HighWater    uint64                   `json:"highwater"`
	UnknownCount uint64                   `json:"unknown_count"`
	LastArchive  *EarlyCadenceArchive     `json:"last_archive,omitempty"`
	Outstanding  []EarlyCadenceReference  `json:"outstanding"`
	Settled      []EarlyCadenceSettlement `json:"settled"`
}

func earlyCadenceReference(m StrategicCheckpoint) EarlyCadenceReference {
	return EarlyCadenceReference{Identity: m.Identity, Generation: m.Reconciliation.Generation, Turn: m.Turn, StartRevision: m.StartRevision, StartSequence: m.StartSequence, Pending: *m.Pending}
}
func earlyCadenceReferenceFrame(m StrategicCheckpoint, r EarlyCadenceReference) StrategicCheckpoint {
	return StrategicCheckpoint{Schema: EarlyCadenceVersionV2, Identity: r.Identity, Constructor: m.Constructor, Turn: r.Turn, StartRevision: r.StartRevision, StartSequence: r.StartSequence, Reconciliation: &EarlyCadenceReconciliation{Version: EarlyCadenceReconciliationVersion, Generation: r.Generation}}
}
func earlyCadencePhaseOutstanding(m StrategicCheckpoint, phase EarlyCadencePhase) bool {
	if m.Reconciliation != nil {
		for _, r := range m.Reconciliation.Outstanding {
			if r.Pending.Phase == phase {
				return true
			}
		}
	}
	return false
}

// This readonly DTO is planning evidence only. The final strict command gateway
// independently checks actual canonical membership in the same locked CAS.
func earlyCadenceQueueMembership(in ControllerInput, id string) (known, present bool) {
	q := in.Projection.OwnCommandQueue
	if q == nil || q.Version != engine.OwnCommandQueueVersion || !q.Complete || q.CommandIDs == nil || q.GameID != in.GameID || q.PlayerID != in.Projection.ViewerPlayerID || q.RulesHash != in.RulesHash || q.CatalogHash != in.CatalogHash || q.Revision != in.Projection.Revision || q.Sequence != in.EventSequence || q.Turn != in.Projection.Turn {
		return false, false
	}
	budget := engine.MaxOwnCommandQueueBytes - 1024
	for n, value := range q.CommandIDs {
		if value == "" || len(value) > (budget-3)/6 || (n > 0 && value <= q.CommandIDs[n-1]) {
			return false, false
		}
		budget -= len(value)*6 + 3
	}
	index := sort.SearchStrings(q.CommandIDs, id)
	return true, index < len(q.CommandIDs) && q.CommandIDs[index] == id
}
func reconcileEarlyCadence(ctx context.Context, in ControllerInput, m *StrategicCheckpoint, outcomes []EarlyCadenceOutcome) error {
	meta := m.Reconciliation
	if m.Turn < in.Projection.Turn {
		if meta.Generation == ^uint64(0) {
			return fmt.Errorf("early generation exhausted")
		}
		snapshot := EarlyCadenceInvocation(*m)
		snapshot.Reconciliation = nil
		if m.Pending != nil {
			meta.Outstanding = append(meta.Outstanding, earlyCadenceReference(*m))
		}
		meta.LastArchive = &EarlyCadenceArchive{Generation: meta.Generation, Disposition: "EXPIRED", Invocation: snapshot}
		meta.HighWater = meta.Generation
		meta.Generation++
		meta.Settled = []EarlyCadenceSettlement{}
		m.Turn = in.Projection.Turn
		m.StartRevision = in.Projection.Revision
		m.StartSequence = in.EventSequence
		m.Previous = m.Current
		m.PreviousPolicy = m.CurrentPolicy
		m.Phase = EarlyCadenceGovernment
		m.Completed = []earlyCadenceCompletion{}
		m.Pending = nil
	}
	outstanding := make([]EarlyCadenceReference, 0, len(meta.Outstanding))
	for _, r := range meta.Outstanding {
		if err := ctx.Err(); err != nil {
			return err
		}
		outcome, err := matchEarlyCadenceOutcome(in, r.Pending, outcomes)
		if err != nil {
			return err
		}
		known, present := earlyCadenceQueueMembership(in, r.Pending.CommandID)
		if present || (!known && outcome == nil) {
			outstanding = append(outstanding, r)
			continue
		}
		disposition := "UNKNOWN"
		if outcome != nil {
			disposition = "SUCCEEDED"
			if outcome.Rejection != nil {
				disposition = "REJECTED"
			}
		} else {
			meta.UnknownCount++
		}
		meta.Settled = append(meta.Settled, EarlyCadenceSettlement{Reference: r, Disposition: disposition, Revision: in.Projection.Revision, Sequence: in.EventSequence, Outcome: outcome})
	}
	meta.Outstanding = outstanding
	return nil
}

func validateEarlyCadenceReconciliation(ctx context.Context, in ControllerInput, m StrategicCheckpoint) error {
	if m.Schema == EarlyCadenceVersion {
		if m.Reconciliation != nil {
			return fmt.Errorf("v1 cannot acquire reconciliation metadata")
		}
		return nil
	}
	r := m.Reconciliation
	if m.Schema != EarlyCadenceVersionV2 || r == nil || r.Version != EarlyCadenceReconciliationVersion || r.Generation == 0 || r.HighWater != r.Generation-1 || r.UnknownCount > r.HighWater || r.Outstanding == nil || r.Settled == nil || len(r.Outstanding)+len(r.Settled) > 5 {
		return fmt.Errorf("invalid early reconciliation version/generation/bounds")
	}
	if (r.Generation == 1) != (r.LastArchive == nil) {
		return fmt.Errorf("early archive/highwater missing")
	}
	if r.LastArchive != nil {
		a := r.LastArchive
		snapshot := StrategicCheckpoint(a.Invocation)
		if a.Generation != r.HighWater || a.Disposition != "EXPIRED" || snapshot.Schema != EarlyCadenceVersionV2 || snapshot.Reconciliation != nil || snapshot.Turn >= m.Turn || !reflect.DeepEqual(snapshot.Constructor, m.Constructor) {
			return fmt.Errorf("invalid/recursive early invocation archive")
		}
		snapshot.Reconciliation = &EarlyCadenceReconciliation{Version: EarlyCadenceReconciliationVersion, Generation: a.Generation}
		if err := validateStrategicInvocation(ctx, in, snapshot); err != nil {
			return err
		}
	}
	phases := map[EarlyCadencePhase]bool{}
	generations := map[uint64]bool{}
	validateRef := func(ref EarlyCadenceReference) error {
		if ref.Identity != m.Identity || ref.Generation == 0 || ref.Generation > r.HighWater || ref.Turn < m.Constructor.Turn || ref.Turn >= m.Turn || ref.StartRevision < m.Constructor.Revision || ref.StartSequence < m.Constructor.Sequence || phases[ref.Pending.Phase] || generations[ref.Generation] {
			return fmt.Errorf("invalid/duplicate early outstanding origin")
		}
		phases[ref.Pending.Phase] = true
		generations[ref.Generation] = true
		return validateEarlyCadencePending(in, earlyCadenceReferenceFrame(m, ref), ref.Pending)
	}
	for n, ref := range r.Outstanding {
		if n > 0 && r.Outstanding[n-1].Generation >= ref.Generation {
			return fmt.Errorf("early references unsorted")
		}
		if err := validateRef(ref); err != nil {
			return err
		}
	}
	for _, settled := range r.Settled {
		if err := validateRef(settled.Reference); err != nil {
			return err
		}
		if settled.Revision <= settled.Reference.Pending.Revision || settled.Revision > in.Projection.Revision || settled.Sequence <= settled.Reference.Pending.Sequence || settled.Sequence > in.EventSequence {
			return fmt.Errorf("early settlement lost observer clock")
		}
		switch settled.Disposition {
		case "UNKNOWN":
			if settled.Outcome != nil {
				return fmt.Errorf("unknown retirement cannot claim result")
			}
		case "SUCCEEDED", "REJECTED":
			if settled.Outcome == nil || settled.Outcome.Revision > settled.Revision || settled.Outcome.Sequence > settled.Sequence || (settled.Disposition == "REJECTED") != (settled.Outcome.Rejection != nil) {
				return fmt.Errorf("early settlement result substitution")
			}
			if err := validateEarlyCadenceOutcome(in, settled.Reference.Pending, *settled.Outcome); err != nil {
				return err
			}
		default:
			return fmt.Errorf("invalid early settlement disposition")
		}
	}
	if m.Pending != nil && earlyCadencePhaseOutstanding(m, m.Pending.Phase) {
		return fmt.Errorf("new body conflicts with still executable old phase")
	}
	return ctx.Err()
}

func validateEarlyCadenceReconciliationDraft(ctx context.Context, in ControllerInput, before, after *StrategicCheckpoint) error {
	a := after.Reconciliation
	if after.Schema != EarlyCadenceVersionV2 || a == nil || before != nil && before.Schema != EarlyCadenceVersionV2 {
		return fmt.Errorf("saved early version cannot migrate")
	}
	if before == nil {
		if a.Generation != 1 || a.HighWater != 0 || a.UnknownCount != 0 || a.LastArchive != nil || len(a.Outstanding) != 0 || len(a.Settled) != 0 {
			return fmt.Errorf("new constructor cannot claim archived generations")
		}
		return validateEarlyCadenceInvocationDraft(ctx, in, nil, after)
	}
	if after.Turn != in.Projection.Turn {
		return fmt.Errorf("old v2 invocation must expire before changed callbacks")
	}
	b := before.Reconciliation
	pool := append([]EarlyCadenceReference{}, b.Outstanding...)
	settledStart := len(b.Settled)
	coreBefore := before
	if before.Turn != after.Turn {
		snapshot := EarlyCadenceInvocation(*before)
		snapshot.Reconciliation = nil
		want := &EarlyCadenceArchive{Generation: b.Generation, Disposition: "EXPIRED", Invocation: snapshot}
		if b.Generation == ^uint64(0) || a.Generation != b.Generation+1 || a.HighWater != b.Generation || after.Turn != in.Projection.Turn || after.Turn <= before.Turn || !reflect.DeepEqual(a.LastArchive, want) || after.StartRevision != in.Projection.Revision || after.StartSequence != in.EventSequence || !reflect.DeepEqual(before.Current, after.Previous) || !reflect.DeepEqual(before.CurrentPolicy, after.PreviousPolicy) {
			return fmt.Errorf("expired invocation/strategy/generation substituted")
		}
		if before.Pending != nil {
			pool = append(pool, earlyCadenceReference(*before))
		}
		settledStart = 0
		baseline := *after
		baseline.Completed = []earlyCadenceCompletion{}
		baseline.Pending = nil
		baseline.Phase = EarlyCadenceGovernment
		baseline.Current = after.Previous
		baseline.CurrentPolicy = after.PreviousPolicy
		coreBefore = &baseline
	} else if a.Generation != b.Generation || a.HighWater != b.HighWater || !reflect.DeepEqual(a.LastArchive, b.LastArchive) || len(a.Settled) < settledStart || !reflect.DeepEqual(a.Settled[:settledStart], b.Settled) {
		return fmt.Errorf("immutable archive/settlement prefix changed")
	}
	if len(a.Settled) < settledStart {
		return fmt.Errorf("early settlement prefix rewound")
	}
	remaining := append([]EarlyCadenceReference{}, pool...)
	unknown := b.UnknownCount
	for _, s := range a.Settled[settledStart:] {
		if s.Revision != in.Projection.Revision || s.Sequence != in.EventSequence {
			return fmt.Errorf("new retirement not current observer snapshot")
		}
		index := -1
		for n, ref := range remaining {
			if reflect.DeepEqual(ref, s.Reference) {
				index = n
				break
			}
		}
		if index < 0 {
			return fmt.Errorf("unissued/compacted early reference resurrected")
		}
		known, present := earlyCadenceQueueMembership(in, s.Reference.Pending.CommandID)
		if present || s.Disposition == "UNKNOWN" && !known {
			return fmt.Errorf("retirement lacks complete scoped own queue absence")
		}
		if s.Disposition == "UNKNOWN" {
			unknown++
		}
		remaining = append(remaining[:index], remaining[index+1:]...)
	}
	if !reflect.DeepEqual(remaining, a.Outstanding) || a.UnknownCount != unknown {
		return fmt.Errorf("live early reference discarded or unknown credit changed")
	}
	return validateEarlyCadenceInvocationDraft(ctx, in, coreBefore, after)
}
