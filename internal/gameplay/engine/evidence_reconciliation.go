package engine

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
)

const evidenceCadenceV2 = "ctp2-source-early-cadence-v2"
const evidenceReconciliationVersion = "ctp2-source-early-reconciliation-v1"

type evidenceArchive struct {
	Generation  uint64          `json:"generation"`
	Disposition string          `json:"disposition"`
	Invocation  json.RawMessage `json:"invocation"`
}
type evidenceReference struct {
	Identity      evidenceIdentity `json:"identity"`
	Generation    uint64           `json:"generation"`
	Turn          int              `json:"turn"`
	StartRevision int64            `json:"start_revision"`
	StartSequence int64            `json:"start_sequence"`
	Pending       evidencePending  `json:"pending"`
}
type evidenceSettlement struct {
	Reference   evidenceReference `json:"reference"`
	Disposition string            `json:"disposition"`
	Revision    int64             `json:"revision"`
	Sequence    int64             `json:"sequence"`
	Outcome     *evidenceOutcome  `json:"outcome,omitempty"`
}
type evidenceReconciliation struct {
	Version      string               `json:"version"`
	Generation   uint64               `json:"generation"`
	HighWater    uint64               `json:"highwater"`
	UnknownCount uint64               `json:"unknown_count"`
	LastArchive  *evidenceArchive     `json:"last_archive,omitempty"`
	Outstanding  []evidenceReference  `json:"outstanding"`
	Settled      []evidenceSettlement `json:"settled"`
}
type evidenceConstructor struct {
	Identity      evidenceIdentity `json:"identity"`
	Revision      int64            `json:"revision"`
	Sequence      int64            `json:"sequence"`
	Turn          int              `json:"turn"`
	PersonalityID string           `json:"personality_id"`
	Personality   json.RawMessage  `json:"personality"`
}

func evidenceV2Token(c *evidenceCheckpoint, generation uint64, phase string) (string, error) {
	var constructor evidenceConstructor
	if err := decodeEvidence(c.Constructor, &constructor); err != nil {
		return "", err
	}
	if constructor.Identity != c.Identity || constructor.Revision < 0 || constructor.Sequence < 0 || constructor.Turn < 1 || constructor.Turn > c.Turn {
		return "", fmt.Errorf("invalid v2 constructor scope")
	}
	// Hashing identifies future command identity only; it authenticates NO history.
	raw, _ := json.Marshal(struct {
		Version                                  string
		Identity                                 evidenceIdentity
		ConstructorRevision, ConstructorSequence int64
		ConstructorTurn, Turn                    int
		Generation                               uint64
		Phase                                    string
	}{evidenceReconciliationVersion, c.Identity, constructor.Revision, constructor.Sequence, constructor.Turn, c.Turn, generation, phase})
	sum := sha256.Sum256(raw)
	return "early-cadence:" + hex.EncodeToString(sum[:]), nil
}
func validateEvidenceV2Pending(c *evidenceCheckpoint, p evidencePending, generation uint64) error {
	token, err := evidenceV2Token(c, generation, p.Phase)
	if err != nil {
		return err
	}
	want := ""
	switch p.Phase {
	case "government":
		want = CommandSetGovernment
	case "public-works":
		want = CommandSetPublicWorksRate
	case "science":
		want = CommandSetScienceRate
	case "research":
		want = CommandSetResearch
	case "readiness":
		want = CommandSetReadiness
	}
	if want == "" || p.Command.Type != want || p.Command.EntityID != c.Identity.PlayerID || p.Command.Score != 0 || p.CommandID != token || p.Turn != c.Turn || p.Revision < c.StartRevision || p.Sequence < c.StartSequence {
		return fmt.Errorf("invalid v2 pending origin/token/family")
	}
	_, err = NormalizeAIEvidencePayload(p.Command.Type, p.Command.Payload)
	return err
}
func readEvidenceV2(c *evidenceCheckpoint, metadata bool) error {
	for _, field := range []struct {
		key  string
		dest any
	}{{"start_revision", &c.StartRevision}, {"start_sequence", &c.StartSequence}} {
		if raw, ok := c.Fields[field.key]; !ok || bytes.Equal(raw, []byte("null")) {
			return fmt.Errorf("missing v2 invocation clock")
		} else if err := json.Unmarshal(raw, field.dest); err != nil {
			return err
		}
	}
	if c.StartRevision < 0 || c.StartSequence < 0 {
		return fmt.Errorf("negative v2 birth")
	}
	var constructor evidenceConstructor
	if err := decodeEvidence(c.Constructor, &constructor); err != nil {
		return err
	}
	if constructor.Identity != c.Identity || constructor.Revision < 0 || constructor.Sequence < 0 || constructor.Turn < 1 || constructor.Turn > c.Turn || c.StartRevision < constructor.Revision || c.StartSequence < constructor.Sequence {
		return fmt.Errorf("v2 invocation lost exact constructor/birth scope")
	}
	if !metadata {
		return nil
	}
	raw, known := c.Fields["reconciliation"]
	if !known {
		return fmt.Errorf("missing v2 reconciliation")
	}
	if err := decodeEvidence(raw, &c.Reconciliation); err != nil {
		return err
	}
	r := c.Reconciliation
	if r == nil || r.Version != evidenceReconciliationVersion || r.Generation == 0 || r.HighWater != r.Generation-1 || r.UnknownCount > r.HighWater || r.Outstanding == nil || r.Settled == nil || len(r.Outstanding)+len(r.Settled) > 5 || (r.Generation == 1) != (r.LastArchive == nil) {
		return fmt.Errorf("invalid strict v2 generation/archive/bounds")
	}
	if c.Pending != nil {
		if err := validateEvidenceV2Pending(c, *c.Pending, r.Generation); err != nil {
			return err
		}
	}
	for _, raw := range c.Completed {
		var done evidenceCompletion
		if err := decodeEvidence(raw, &done); err != nil {
			return err
		}
		if done.Pending != nil {
			if err := validateEvidenceV2Pending(c, *done.Pending, r.Generation); err != nil {
				return err
			}
		}
	}
	if r.LastArchive != nil {
		snapshot, err := readEvidenceInvocation(r.LastArchive.Invocation, false)
		if err != nil {
			return err
		}
		if r.LastArchive.Generation != r.HighWater || r.LastArchive.Disposition != "EXPIRED" || snapshot.Schema != evidenceCadenceV2 || snapshot.Identity != c.Identity || snapshot.Turn >= c.Turn || !bytes.Equal(snapshot.Constructor, c.Constructor) {
			return fmt.Errorf("invalid strict expired invocation")
		}
		if snapshot.Pending != nil {
			if err := validateEvidenceV2Pending(snapshot, *snapshot.Pending, r.LastArchive.Generation); err != nil {
				return err
			}
		}
	}
	phases := map[string]bool{}
	generations := map[uint64]bool{}
	validateRef := func(ref evidenceReference) error {
		if ref.Identity != c.Identity || ref.Generation == 0 || ref.Generation > r.HighWater || ref.Turn < constructor.Turn || ref.Turn >= c.Turn || ref.StartRevision < constructor.Revision || ref.StartSequence < constructor.Sequence || phases[ref.Pending.Phase] || generations[ref.Generation] {
			return fmt.Errorf("invalid strict v2 reference")
		}
		phases[ref.Pending.Phase] = true
		generations[ref.Generation] = true
		frame := *c
		frame.Turn = ref.Turn
		frame.StartRevision = ref.StartRevision
		frame.StartSequence = ref.StartSequence
		return validateEvidenceV2Pending(&frame, ref.Pending, ref.Generation)
	}
	for n, ref := range r.Outstanding {
		if n > 0 && r.Outstanding[n-1].Generation >= ref.Generation {
			return fmt.Errorf("unordered v2 references")
		}
		if err := validateRef(ref); err != nil {
			return err
		}
		if c.Pending != nil && ref.Pending.Phase == c.Pending.Phase {
			return fmt.Errorf("new request overlaps outstanding phase")
		}
	}
	for _, s := range r.Settled {
		if err := validateRef(s.Reference); err != nil {
			return err
		}
		if s.Revision <= s.Reference.Pending.Revision || s.Sequence <= s.Reference.Pending.Sequence {
			return fmt.Errorf("invalid v2 settlement clock")
		}
		if s.Disposition == "UNKNOWN" {
			if s.Outcome != nil {
				return fmt.Errorf("unknown retirement claimed outcome")
			}
		} else if (s.Disposition != "SUCCEEDED" && s.Disposition != "REJECTED") || s.Outcome == nil || (s.Disposition == "REJECTED") != (s.Outcome.Rejection != nil) {
			return fmt.Errorf("invalid v2 settlement disposition")
		}
	}
	return nil
}
func evidenceInvocationFields(c *evidenceCheckpoint) map[string]json.RawMessage {
	fields := make(map[string]json.RawMessage, len(c.Fields))
	for key, value := range c.Fields {
		if key != "reconciliation" {
			fields[key] = value
		}
	}
	return fields
}
func evidenceReferenceFor(c *evidenceCheckpoint) evidenceReference {
	return evidenceReference{c.Identity, c.Reconciliation.Generation, c.Turn, c.StartRevision, c.StartSequence, *c.Pending}
}

func verifyAIEvidenceV2(state State, command Command, sources Sources, request AIEvidenceRequest, identity evidenceIdentity, before, after *evidenceCheckpoint) error {
	if after == nil || after.Schema != evidenceCadenceV2 || after.Identity != identity || before != nil && (before.Schema != evidenceCadenceV2 || before.Identity != identity || !bytes.Equal(before.Constructor, after.Constructor)) {
		return fmt.Errorf("strict v2 invocation cannot migrate/rebind")
	}
	if after.Turn < state.Phase.Turn && (before == nil || !reflect.DeepEqual(before.Fields, after.Fields)) {
		return fmt.Errorf("old v2 invocation can only expire, not advance callbacks")
	}
	a := after.Reconciliation
	pool := []evidenceReference{}
	settledStart := 0
	unknown := uint64(0)
	start := 0
	var pending *evidencePending
	if before == nil {
		var constructor evidenceConstructor
		if err := decodeEvidence(after.Constructor, &constructor); err != nil {
			return err
		}
		if a.Generation != 1 || a.HighWater != 0 || a.UnknownCount != 0 || a.LastArchive != nil || len(a.Outstanding) != 0 || len(a.Settled) != 0 || after.Turn != state.Phase.Turn || after.StartRevision != state.Revision || after.StartSequence != state.EventSequence || constructor.Revision != state.Revision || constructor.Sequence != state.EventSequence || constructor.Turn != state.Phase.Turn {
			return fmt.Errorf("strict v2 birth claimed past invocation")
		}
	} else {
		b := before.Reconciliation
		pool = append(pool, b.Outstanding...)
		unknown = b.UnknownCount
		if before.Turn != after.Turn {
			if b.Generation == ^uint64(0) || a.Generation != b.Generation+1 || a.HighWater != b.Generation || after.Turn != state.Phase.Turn || after.Turn <= before.Turn || after.StartRevision != state.Revision || after.StartSequence != state.EventSequence || a.LastArchive == nil || a.LastArchive.Generation != b.Generation || a.LastArchive.Disposition != "EXPIRED" || !bytes.Equal(after.Fields["previous"], before.Fields["current"]) || !bytes.Equal(after.Fields["previous_policy"], before.Fields["current_policy"]) {
				return fmt.Errorf("strict v2 rollover skipped/rebased actual retained strategy")
			}
			snapshot, err := readEvidenceInvocation(a.LastArchive.Invocation, false)
			if err != nil {
				return err
			}
			if !reflect.DeepEqual(evidenceInvocationFields(before), evidenceInvocationFields(snapshot)) {
				return fmt.Errorf("expired source invocation was rewritten")
			}
			if before.Pending != nil {
				pool = append(pool, evidenceReferenceFor(before))
			}
		} else {
			if a.Generation != b.Generation || a.HighWater != b.HighWater || !reflect.DeepEqual(a.LastArchive, b.LastArchive) || after.StartRevision != before.StartRevision || after.StartSequence != before.StartSequence || !bytes.Equal(after.Fields["previous"], before.Fields["previous"]) || !bytes.Equal(after.Fields["previous_policy"], before.Fields["previous_policy"]) {
				return fmt.Errorf("strict v2 immutable invocation/archive changed")
			}
			settledStart = len(b.Settled)
			if len(a.Settled) < settledStart || !reflect.DeepEqual(a.Settled[:settledStart], b.Settled) {
				return fmt.Errorf("strict v2 settlement history changed")
			}
			if len(after.Completed) < len(before.Completed) {
				return fmt.Errorf("strict v2 callbacks rewound")
			}
			for n := range before.Completed {
				if !bytes.Equal(before.Completed[n], after.Completed[n]) {
					return fmt.Errorf("strict v2 consumed proof substituted")
				}
			}
			start = len(before.Completed)
			pending = before.Pending
		}
	}
	remaining := append([]evidenceReference{}, pool...)
	for _, settled := range a.Settled[settledStart:] {
		index := -1
		for n, ref := range remaining {
			if reflect.DeepEqual(ref, settled.Reference) {
				index = n
				break
			}
		}
		if index < 0 {
			return fmt.Errorf("strict v2 resurrected unissued/compacted reference")
		}
		if settled.Revision != state.Revision || settled.Sequence != state.EventSequence {
			return fmt.Errorf("strict v2 retirement is not current CAS")
		}
		ref := settled.Reference
		request.Retirements = append(request.Retirements, AIEvidenceQueueAbsence{CommandID: ref.Pending.CommandID, CommandType: ref.Pending.Command.Type})
		if settled.Disposition == "UNKNOWN" {
			unknown++
		} else {
			if settled.Outcome.Revision > settled.Revision || settled.Outcome.Sequence > settled.Sequence {
				return fmt.Errorf("strict v2 result postdates retirement")
			}
			claim, err := earlyEvidenceClaim(request, identity, ref.Pending, *settled.Outcome)
			if err != nil {
				return err
			}
			request.Claims = append(request.Claims, claim)
		}
		remaining = append(remaining[:index], remaining[index+1:]...)
	}
	if !reflect.DeepEqual(remaining, a.Outstanding) || a.UnknownCount != unknown {
		return fmt.Errorf("strict v2 discarded live reference/changed unknown accounting")
	}
	consumed := false
	for n := start; n < len(after.Completed); n++ {
		var done evidenceCompletion
		if err := decodeEvidence(after.Completed[n], &done); err != nil {
			return err
		}
		if done.Revision != state.Revision || done.Sequence != state.EventSequence {
			return fmt.Errorf("strict v2 completion lost current consumption frontier")
		}
		if (done.Pending == nil) != (done.Outcome == nil) {
			return fmt.Errorf("strict v2 completion lost evidence pair")
		}
		if done.Outcome == nil {
			continue
		}
		if consumed || pending == nil || n != start || !reflect.DeepEqual(done.Pending, pending) {
			return fmt.Errorf("strict v2 invented issued completion")
		}
		claim, err := earlyEvidenceClaim(request, identity, *done.Pending, *done.Outcome)
		if err != nil {
			return err
		}
		request.Claims = append(request.Claims, claim)
		consumed = true
	}
	if pending != nil && !consumed && !reflect.DeepEqual(pending, after.Pending) {
		return fmt.Errorf("strict v2 pending discarded without actual evidence")
	}
	newPending := after.Pending != nil && (before == nil || !reflect.DeepEqual(before.Pending, after.Pending))
	if strings.HasPrefix(command.ID, "early-cadence:") && !newPending {
		return fmt.Errorf("reserved v2 token requires new pending birth")
	}
	if newPending {
		p := after.Pending
		body, err := normalizeAIEvidenceCommandPayload(command.Type, command.Payload)
		if err != nil {
			return err
		}
		want, err := NormalizeAIEvidencePayload(p.Command.Type, p.Command.Payload)
		if err != nil {
			return err
		}
		if p.CommandID != command.ID || p.Command.Type != command.Type || p.Command.EntityID != command.ActorPlayerID || !bytes.Equal(body, want) || p.Revision != state.Revision || p.Sequence != state.EventSequence || p.Turn != state.Phase.Turn {
			return fmt.Errorf("strict v2 new pending is not attached actual command")
		}
		request.NewPending = &AIEvidenceQueueAbsence{CommandID: p.CommandID, CommandType: p.Command.Type}
	}
	return sources.VerifyAIEvidence(request)
}

// Only an actual already-selected canonical V2 component reserves this prefix.
// Legacy opaque/v1 work and humans without that component retain old behavior.
// Immutable service receipt replay returns before engine execution altogether.
func verifyV2ReservedWithoutWork(state State, command Command) error {
	if !strings.HasPrefix(command.ID, "early-cadence:") {
		return nil
	}
	work, known := findAIPlayerWork(state.AIControl, command.ActorPlayerID)
	if !known {
		return nil
	}
	var root map[string]json.RawMessage
	if json.Unmarshal(work.Data, &root) != nil {
		return nil
	}
	var envelope struct {
		Data []byte `json:"data"`
	}
	if json.Unmarshal(root["strategic_checkpoint"], &envelope) != nil {
		return nil
	}
	var actual struct {
		Schema string `json:"schema"`
	}
	if json.Unmarshal(envelope.Data, &actual) != nil || actual.Schema != evidenceCadenceV2 {
		return nil
	}
	return fmt.Errorf("reserved v2 token cannot execute without new pending birth")
}
