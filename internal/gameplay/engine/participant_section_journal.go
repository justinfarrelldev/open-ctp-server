package engine

import (
	"bytes"
	"context"
	"errors"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/service/actorbatch"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/stateparts"
)

// LockedParticipantPublication holds the accepted result until the synchronous
// visibility writer replaces Fog. No replacement world can be supplied at
// preparation. Only the private gateway can pair a decision with its frontier.
type LockedParticipantPublication struct {
	accepted *State
	writes   *participantPublication
}

type participantPublication struct {
	writer      *LockedActorWriter
	base        *BatchStateSnapshot
	retailDrawn bool
	recordHits  map[string]*stateparts.Section
}

// ApplyLocked lends the accepted graph to the synchronous observer for reading
// only. The observer supplies its replacement Fog to PrepareObserved; it must
// not edit shared slices or pointers in the returned State.
func (p *LockedParticipantPublication) ApplyLocked(ctx context.Context, owner actorbatch.Owner, decision *LockedNativeDecision, fog []FogObservation, cmd Command, pin RulesPin, sources Sources, verify func(AIEvidenceRequest) error) (State, []Event, Result, error) {
	return p.recordApply(ctx, decision, sources, func() (State, []Event, Result, error) {
		return decision.ApplyLocked(ctx, owner, fog, cmd, pin, sources, verify)
	})
}

func (p *LockedParticipantPublication) recordApply(ctx context.Context, decision *LockedNativeDecision, sources Sources, execute func() (State, []Event, Result, error)) (State, []Event, Result, error) {
	*p = LockedParticipantPublication{}
	base, writer := decision.frontier, decision.writer
	eligible := base != nil && ctx == context.Background() && writer != nil && !sources.hasNativePolicyFactory() && sources.VerifyAIEvidence == nil && decision.root.RetailRNG != nil
	var calls uint64
	if eligible {
		calls = decision.root.RetailRNG.Calls
	}
	next, events, result, err := execute()
	if err == nil {
		p.accepted = &next
		if eligible && !decision.executionEscaped && next.RetailRNG != nil {
			p.writes = &participantPublication{writer: writer, base: base, retailDrawn: next.RetailRNG.Calls != calls}
		}
	}
	return next, events, result, err
}
func (p *LockedParticipantPublication) PrepareObserved(sequence *BatchSnapshotSequence, fog []FogObservation) (*BatchStateSnapshot, error) {
	state, writes := p.accepted, p.writes
	*p = LockedParticipantPublication{}
	if state == nil {
		return nil, errors.New("missing accepted participant publication")
	}
	state.Fog = fog
	frontier, err := sequence.prepare(*state, writes)
	if err == nil && writes != nil && writes.writer != nil {
		writes.writer.decisionFrontier = frontier
	}
	return frontier, err
}

// Construction owns the setup fields. The command clone and source lifecycle
// normalization preserve their canonical field bytes. Genesis is NOT setup-
// only (identity birth appends entries). All unclassified fields stay cold.
// Raw increments Calls at the write, and Apply verified the entire continuation
// before issuing the delta, including zero draws. No command kind is evidence.
func (p *participantPublication) classify(name string) (tracked, dirty bool) {
	if p == nil {
		return false, false
	}
	switch name {
	case "rules", "generation", "topology", "native_good_values":
		return true, false
	case "retail_rng":
		return true, p.retailDrawn
	}
	return false, false
}

// Only a codec fixed point owned by the predecessor can supply both the
// local read and the decoded publication. Omit those fields from both copies;
// restore them after (field-local) normalization. Validate the full input first.
func (p *participantPublication) withoutInherited(state State) (State, []int) {
	if p == nil || p.base == nil || len(p.base.sections) == 0 {
		return state, nil
	}
	p.recordHits = nil
	var inherited []int
	dst, prior := reflect.ValueOf(&state).Elem(), reflect.ValueOf(p.base.state)
	for _, f := range batchFields {
		if sec := p.base.sections[f.name]; sec != nil && f.recordCollection() && samePhysicalValue(dst.Field(f.index), prior.Field(f.index)) {
			if p.recordHits == nil {
				p.recordHits = make(map[string]*stateparts.Section)
			}
			p.recordHits[f.name] = sec
		}
		if p.inherited(f.name) != nil {
			dst.Field(f.index).SetZero()
			inherited = append(inherited, f.index)
		}
	}
	return state, inherited
}
func (p *participantPublication) restoreInherited(state *State, indices []int) {
	if len(indices) == 0 {
		return
	}
	dst, src := reflect.ValueOf(state).Elem(), reflect.ValueOf(&p.base.state).Elem()
	for _, i := range indices {
		dst.Field(i).Set(src.Field(i))
	}
}
func (p *participantPublication) inherited(name string) *stateparts.Section {
	if p != nil && p.recordHits[name] != nil {
		return p.recordHits[name]
	}
	tracked, dirty := p.classify(name)
	if !tracked || dirty || p.base == nil {
		return nil
	}
	return p.base.sections[name]
}

// Omitted, oversized and repaired fields retain their original codec path.
func (p *participantPublication) field(f batchField, v reflect.Value) (*stateparts.Section, error) {
	tracked, _ := p.classify(f.name)
	if !tracked && (p == nil || !f.recordCollection()) {
		return nil, nil
	}
	if previous := p.inherited(f.name); previous != nil {
		return previous, nil
	}
	raw, err := f.encode(v)
	if err != nil {
		return nil, err
	}
	if len(raw) <= 2 {
		return &stateparts.Section{}, nil
	}
	field := raw[1 : len(raw)-1]
	if len(field) > 2<<20 || bytes.Contains(field, []byte(`\ufffd`)) {
		return &stateparts.Section{Name: f.name, Field: field}, nil
	}
	sec := stateparts.FreezeSection(f.name, field)
	return &sec, nil
}
