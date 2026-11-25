package engine

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
)

const AIEvidenceVerificationVersion = "ctp2-ai-early-evidence-verification-v1"
const MaxAIEvidenceParents = 32

// AIEvidenceRequest is constructed from the old canonical work and proposed
// transition, never accepted as caller authentication. The trusted verifier must
// retrieve actual event records and independently check scalar queue absence
// within this locked old frontier. No canonical world/foreign objects are
// exposed to the controller.
type AIEvidenceRequest struct {
	GameID                           int64
	PlayerID, RulesHash, CatalogHash string
	Revision, ThroughSequence        int64
	Turn                             int
	Claims                           []AIEvidenceClaim
	Retirements                      []AIEvidenceQueueAbsence
	NewPending                       *AIEvidenceQueueAbsence
}

// Queue absence proves only a scalar token is not currently queued, never its
// result. The trusted verifier checks actual locked canonical queues for both
// retirement and new-birth collision claims, never a caller-owned DTO.
type AIEvidenceQueueAbsence struct {
	CommandID, CommandType string
}
type AIEvidenceClaim struct {
	Sequence, Revision     int64
	Turn                   int
	CommandID, CommandType string
	Payload                json.RawMessage
	Body                   *AIEvidenceBody
	Rejection              *AIRejectionObservation
}
type AIEvidenceBody struct {
	EventType string          `json:"event_type"`
	Payload   json.RawMessage `json:"payload"`
}

type evidenceIdentity struct {
	GameID    int64  `json:"game_id"`
	PlayerID  string `json:"player_id"`
	RulesHash string `json:"rules_hash"`
	AIHash    string `json:"ai_hash"`
}
type evidenceCandidate struct {
	Type, EntityID, TargetID string
	Score                    int
	Payload                  json.RawMessage
}
type evidencePending struct {
	Phase     string            `json:"phase"`
	CommandID string            `json:"command_id"`
	Command   evidenceCandidate `json:"command"`
	Revision  int64             `json:"revision"`
	Sequence  int64             `json:"sequence"`
	Turn      int               `json:"turn"`
}
type evidenceRejection struct {
	Sequence    int64                  `json:"sequence"`
	Revision    int64                  `json:"revision"`
	Observation AIRejectionObservation `json:"observation"`
}
type evidenceOutcome struct {
	Schema      string             `json:"schema"`
	Identity    evidenceIdentity   `json:"identity"`
	CommandID   string             `json:"command_id"`
	CommandType string             `json:"command_type"`
	Revision    int64              `json:"revision"`
	Sequence    int64              `json:"sequence"`
	Turn        int                `json:"turn"`
	Body        *AIEvidenceBody    `json:"body,omitempty"`
	Rejection   *evidenceRejection `json:"rejection,omitempty"`
}
type evidenceCompletion struct {
	Phase    string           `json:"phase"`
	Revision int64            `json:"revision"`
	Sequence int64            `json:"sequence"`
	Outcome  *evidenceOutcome `json:"outcome,omitempty"`
	Pending  *evidencePending `json:"pending,omitempty"`
	Facts    json.RawMessage  `json:"facts,omitempty"`
}
type evidenceCheckpoint struct {
	Schema                       string
	Fields                       map[string]json.RawMessage
	StartRevision, StartSequence int64
	Reconciliation               *evidenceReconciliation
	Turn                         int
	Phase                        string
	Identity                     evidenceIdentity
	Constructor                  json.RawMessage
	Completed                    []json.RawMessage
	Pending                      *evidencePending
}

func InitializeAIEvidenceVerification(state State) (State, error) {
	if err := ValidateState(state); err != nil {
		return State{}, err
	}
	if state.AIControl == nil || state.AIControl.EvidenceVerificationVersion != "" || state.AIControl.OrdinaryBodyHistoryVersion != AIOrdinaryBodyObservationVersion || state.Revision != 0 || state.EventSequence != 0 || state.Phase.Turn != 1 || len(state.Cities) != 0 || len(state.AIControl.Players) != 0 || state.AIObservationTrace != nil {
		return State{}, fmt.Errorf("evidence verification requires fresh explicit ordinary-body baseline")
	}
	next, err := canonicalClone(state)
	if err != nil {
		return State{}, err
	}
	next.AIControl.EvidenceVerificationVersion = AIEvidenceVerificationVersion
	return next, nil
}
func validateAIEvidenceControl(c *AIControlState) error {
	if c.EvidenceVerificationVersion != "" && (c.EvidenceVerificationVersion != AIEvidenceVerificationVersion || c.OrdinaryBodyHistoryVersion != AIOrdinaryBodyObservationVersion) {
		return fmt.Errorf("unsupported/unbound AI evidence verification policy")
	}
	return nil
}
func decodeEvidence(raw []byte, dest any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(dest); err != nil {
		return err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("trailing evidence JSON")
	}
	// These are the source component's exact canonical wire shapes. Checking
	// the encoding also preserves required zero fields (not missing/null zero)
	// and one spelling per field; it is integrity, NOT history authentication.
	canonical, err := json.Marshal(dest)
	if err != nil || !bytes.Equal(canonical, raw) {
		return fmt.Errorf("noncanonical/missing-field early evidence")
	}
	return nil
}

// NormalizeAIEvidencePayload admits closed typed country bodies. It excludes
// ignored/private fields and floating-number coercions. Social normalization
// does NOT expand the historical five-family V1 ordinary-body journal; source
// callbacks resume from their real ordinary return, not an invented old history.
func NormalizeAIEvidencePayload(kind string, raw json.RawMessage) (json.RawMessage, error) {
	if kind == CommandSetSocialPolicy {
		var p setSocialPolicyPayload
		if err := decodeNativeEconomyCache(raw, &p); err != nil {
			return nil, err
		}
		for _, v := range []int{p.Workday, p.Wages, p.Rations} {
			if v < -10 || v > 10 {
				return nil, fmt.Errorf("invalid typed social evidence level")
			}
		}
		return json.Marshal(map[string]int{"workday": p.Workday, "wages": p.Wages, "rations": p.Rations})
	}
	key, err := evidencePayloadField(kind)
	if err != nil {
		return nil, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || len(fields) != 1 || fields[key] == nil || bytes.Equal(bytes.TrimSpace(fields[key]), []byte("null")) {
		return nil, fmt.Errorf("invalid early evidence body shape")
	}
	if kind == CommandSetScienceRate || kind == CommandSetPublicWorksRate {
		var n int
		if err := json.Unmarshal(fields[key], &n); err != nil || n < 0 || n > 100 {
			return nil, fmt.Errorf("invalid early evidence rate")
		}
	} else {
		var s string
		if err := json.Unmarshal(fields[key], &s); err != nil || len(s) == 0 || len(s) > 512 {
			return nil, fmt.Errorf("invalid early evidence reference")
		}
		if kind == CommandSetReadiness && s != "peace" && s != "alert" && s != "war" {
			return nil, fmt.Errorf("invalid early evidence readiness")
		}
	}
	return json.Marshal(fields)
}
func readEvidenceCheckpoint(data []byte) (*evidenceCheckpoint, error) {
	if len(data) == 0 {
		return nil, nil
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	raw, ok := root["strategic_checkpoint"]
	if !ok {
		return nil, nil
	}
	var envelope struct {
		Data   []byte `json:"data"`
		SHA256 string `json:"sha256"`
	}
	if err := decodeEvidence(raw, &envelope); err != nil || len(envelope.Data) == 0 || len(envelope.Data) > 1<<20 {
		return nil, fmt.Errorf("invalid strategic evidence envelope")
	}
	sum := sha256.Sum256(envelope.Data)
	if envelope.SHA256 != hex.EncodeToString(sum[:]) {
		return nil, fmt.Errorf("strategic evidence digest mismatch")
	}
	return readEvidenceInvocation(envelope.Data, true)
}

func readEvidenceInvocation(raw []byte, metadata bool) (*evidenceCheckpoint, error) {
	if err := validateEvidenceJSON(raw); err != nil {
		return nil, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return nil, fmt.Errorf("invalid strategic evidence checkpoint")
	}
	var schema string
	if err := json.Unmarshal(fields["schema"], &schema); err != nil || (schema != "ctp2-source-early-cadence-v1" && schema != evidenceCadenceV2) {
		return nil, fmt.Errorf("unsupported strategic evidence checkpoint")
	}
	// V2's explicit channels do not make v1 unknown fields permissive.
	for key := range fields {
		switch key {
		case "schema", "identity", "constructor", "turn", "start_revision", "start_sequence", "previous", "current", "previous_policy", "current_policy", "phase", "completed", "pending":
		default:
			if key != "reconciliation" || schema != evidenceCadenceV2 || !metadata {
				return nil, fmt.Errorf("unhandled strict strategic evidence field %s", key)
			}
		}
	}
	c := &evidenceCheckpoint{Schema: schema, Fields: fields}
	for _, f := range []struct {
		key  string
		dest any
	}{{"identity", &c.Identity}, {"constructor", &c.Constructor}, {"turn", &c.Turn}, {"phase", &c.Phase}, {"completed", &c.Completed}} {
		if err := json.Unmarshal(fields[f.key], f.dest); err != nil {
			return nil, fmt.Errorf("missing/invalid strategic evidence %s", f.key)
		}
	}
	if c.Completed == nil || len(c.Completed) > 6 || c.Turn < 1 || evidencePhaseIndex(c.Phase) != len(c.Completed) || bytes.Equal(c.Constructor, []byte("null")) {
		return nil, fmt.Errorf("invalid strategic evidence history")
	}
	if raw, ok := fields["pending"]; ok {
		if err := decodeEvidence(raw, &c.Pending); err != nil || c.Pending == nil || c.Pending.Phase != c.Phase || c.Pending.Turn != c.Turn {
			return nil, fmt.Errorf("invalid strategic evidence pending")
		}
	}
	for n, raw := range c.Completed {
		var done evidenceCompletion
		if err := decodeEvidence(raw, &done); err != nil || evidencePhaseIndex(done.Phase) != n {
			return nil, fmt.Errorf("invalid strict strategic completion chronology")
		}
	}
	if schema == evidenceCadenceV2 {
		if err := readEvidenceV2(c, metadata); err != nil {
			return nil, err
		}
	}
	return c, nil
}
func evidencePhaseIndex(phase string) int {
	for n, p := range [...]string{"government", "public-works", "science", "research", "selection", "readiness", "done"} {
		if phase == p {
			return n
		}
	}
	return -1
}
func verifyAIEvidence(state State, command Command, sources Sources) error {
	if state.AIControl == nil || state.AIControl.EvidenceVerificationVersion == "" {
		return nil
	}
	if command.AI == nil {
		return verifyV2ReservedWithoutWork(state, command)
	}
	if sources.VerifyAIEvidence == nil {
		return fmt.Errorf("strict AI evidence verifier unavailable")
	}
	if command.Type == CommandNoop {
		return fmt.Errorf("strict AI work requires real ordinary command")
	}
	request := AIEvidenceRequest{GameID: state.AIControl.GameID, PlayerID: command.ActorPlayerID, RulesHash: state.Rules.ContentHash, CatalogHash: state.AIControl.CatalogHash, Revision: state.Revision, ThroughSequence: state.EventSequence, Turn: state.Phase.Turn, Claims: []AIEvidenceClaim{}}
	oldWork, _ := findAIPlayerWork(state.AIControl, command.ActorPlayerID)
	before, err := readEvidenceCheckpoint(oldWork.Data)
	if err != nil {
		return err
	}
	after, err := readEvidenceCheckpoint(command.AI.Next.Data)
	if err != nil {
		return err
	}
	if before != nil && after == nil {
		return fmt.Errorf("strict strategic evidence cannot be discarded")
	}
	identity := evidenceIdentity{request.GameID, request.PlayerID, request.RulesHash, request.CatalogHash}
	if after != nil && after.Schema == evidenceCadenceV2 || before != nil && before.Schema == evidenceCadenceV2 {
		return verifyAIEvidenceV2(state, command, sources, request, identity, before, after)
	}
	start := 0
	if after != nil {
		if after.Identity != identity {
			return fmt.Errorf("foreign strategic evidence identity")
		}
		if before != nil {
			if before.Identity != identity || !bytes.Equal(before.Constructor, after.Constructor) {
				return fmt.Errorf("strategic evidence constructor rebound")
			}
			if before.Turn == after.Turn {
				if len(after.Completed) < len(before.Completed) {
					return fmt.Errorf("strategic evidence history rewound")
				}
				for n := range before.Completed {
					if !bytes.Equal(before.Completed[n], after.Completed[n]) {
						return fmt.Errorf("consumed strategic evidence was substituted")
					}
				}
				start = len(before.Completed)
			} else if before.Phase != "done" || before.Pending != nil || after.Turn <= before.Turn || after.Turn != state.Phase.Turn {
				return fmt.Errorf("unfinished strategic evidence invocation rebound")
			}
		}
		consumed := false
		for n := start; n < len(after.Completed); n++ {
			var done evidenceCompletion
			if err := decodeEvidence(after.Completed[n], &done); err != nil {
				return err
			}
			if (done.Pending == nil) != (done.Outcome == nil) {
				return fmt.Errorf("early completion lost evidence pair")
			}
			if done.Outcome == nil {
				continue
			}
			if consumed || before == nil || before.Pending == nil || before.Turn != after.Turn || n != start || !reflect.DeepEqual(before.Pending, done.Pending) {
				return fmt.Errorf("invented pending early body completion")
			}
			claim, err := earlyEvidenceClaim(request, identity, *done.Pending, *done.Outcome)
			if err != nil {
				return err
			}
			request.Claims = append(request.Claims, claim)
			consumed = true
		}
		if before != nil && before.Pending != nil && !consumed && !reflect.DeepEqual(before.Pending, after.Pending) {
			return fmt.Errorf("pending early body discarded without evidence")
		}
		if after.Pending != nil && (before == nil || !reflect.DeepEqual(before.Pending, after.Pending)) {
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
				return fmt.Errorf("new early pending is not attached actual ordinary command")
			}
		}
	}
	return sources.VerifyAIEvidence(request)
}
func earlyEvidenceClaim(scope AIEvidenceRequest, identity evidenceIdentity, pending evidencePending, out evidenceOutcome) (AIEvidenceClaim, error) {
	var zero AIEvidenceClaim
	if out.Schema != "ctp2-source-early-body-outcome-v1" || out.Identity != identity || out.CommandID != pending.CommandID || out.CommandType != pending.Command.Type || pending.Command.EntityID != scope.PlayerID || out.Sequence <= pending.Sequence || out.Sequence > scope.ThroughSequence || out.Revision <= pending.Revision || out.Revision > scope.Revision || out.Turn < pending.Turn || out.Turn > scope.Turn || (out.Body == nil) == (out.Rejection == nil) {
		return zero, fmt.Errorf("foreign/stale/substituted early evidence claim")
	}
	payload, err := NormalizeAIEvidencePayload(out.CommandType, pending.Command.Payload)
	if err != nil {
		return zero, err
	}
	c := AIEvidenceClaim{Sequence: out.Sequence, Revision: out.Revision, Turn: out.Turn, CommandID: out.CommandID, CommandType: out.CommandType, Payload: payload, Body: out.Body}
	if out.Body != nil {
		body, err := NormalizeAIEvidencePayload(out.CommandType, out.Body.Payload)
		if err != nil || !bytes.Equal(body, payload) || out.Body.EventType != OrdinaryBodyEventType(out.CommandType) {
			return zero, fmt.Errorf("mismatched early success claim")
		}
	} else {
		r := out.Rejection
		if r.Revision != out.Revision || r.Sequence != out.Sequence || r.Observation.CommandType != out.CommandType || r.Observation.Notification.CommandID != out.CommandID || r.Observation.Notification.Turn != out.Turn {
			return zero, fmt.Errorf("substituted early rejection claim")
		}
		if err := ValidateAIRejectionObservation(r.Observation, scope.PlayerID, scope.Turn); err != nil {
			return zero, err
		}
		body, err := NormalizeAIEvidencePayload(out.CommandType, r.Observation.CommandPayload)
		if err != nil || !bytes.Equal(body, payload) {
			return zero, fmt.Errorf("missing/substituted rejected request payload")
		}
		c.Rejection = &r.Observation
	}
	return c, nil
}
func recordAIEvidenceRejectedPayload(state *State, command Command, fact *AIRejectionObservation) {
	if state.AIControl == nil || state.AIControl.EvidenceVerificationVersion != AIEvidenceVerificationVersion {
		return
	}
	// Only validated, supported scalar requests are recorded. Failure of shape
	// admission keeps payload unavailable; it never publishes arbitrary caller data.
	if payload, err := normalizeAIEvidenceCommandPayload(command.Type, command.Payload); err == nil {
		fact.CommandPayload = payload
	}
}

func validateEvidenceJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var walk func(int) error
	walk = func(depth int) error {
		if depth > 128 {
			return fmt.Errorf("evidence JSON depth exceeds bound")
		}
		token, err := d.Token()
		if err != nil {
			return err
		}
		delim, container := token.(json.Delim)
		if !container {
			return nil
		}
		switch delim {
		case '{':
			seen := map[string]bool{}
			for d.More() {
				key, err := d.Token()
				if err != nil {
					return err
				}
				name, ok := key.(string)
				if !ok || seen[name] {
					return fmt.Errorf("duplicate evidence field")
				}
				seen[name] = true
				if err := walk(depth + 1); err != nil {
					return err
				}
			}
		case '[':
			for d.More() {
				if err := walk(depth + 1); err != nil {
					return err
				}
			}
		default:
			return fmt.Errorf("invalid evidence JSON delimiter")
		}
		_, err = d.Token()
		return err
	}
	if err := walk(0); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("trailing evidence JSON")
	}
	return nil
}

func cloneAIEvidenceRejections(input []AIRejectionObservation) []AIRejectionObservation {
	if input == nil {
		return nil
	}
	out := append([]AIRejectionObservation{}, input...)
	for n := range out {
		out[n].CommandPayload = append(json.RawMessage(nil), input[n].CommandPayload...)
		if input[n].PhysicalBodyRequest != nil {
			value := *input[n].PhysicalBodyRequest
			value.Payload = append(json.RawMessage(nil), value.Payload...)
			out[n].PhysicalBodyRequest = &value
		}
	}
	return out
}

// Shared scalar mechanics decode a typed request and ignore unrelated fields.
// Authenticate those actual typed values only; never copy ignored/private data
// into history. Proof payloads themselves still require the closed shape above.
func normalizeAIEvidenceCommandPayload(kind string, raw json.RawMessage) (json.RawMessage, error) {
	if kind == CommandSetSocialPolicy {
		var p setSocialPolicyPayload
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, err
		}
		typed, err := json.Marshal(p)
		if err != nil {
			return nil, err
		}
		return NormalizeAIEvidencePayload(kind, typed)
	}
	field, err := evidencePayloadField(kind)
	if err != nil {
		return nil, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}
	typed, err := json.Marshal(map[string]json.RawMessage{field: fields[field]})
	if err != nil {
		return nil, err
	}
	return NormalizeAIEvidencePayload(kind, typed)
}

func evidencePayloadField(kind string) (string, error) {
	switch kind {
	case CommandSetGovernment:
		return "government_id", nil
	case CommandSetResearch:
		return "advance_id", nil
	case CommandSetPublicWorksRate:
		return "public_works_percent", nil
	case CommandSetScienceRate:
		return "science_percent", nil
	case CommandSetReadiness:
		return "readiness", nil
	default:
		return "", fmt.Errorf("unsupported early scalar evidence body")
	}
}
