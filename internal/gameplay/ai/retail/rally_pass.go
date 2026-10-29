package retail

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"
)

const RallyPassSchemaVersion = "ctp2-2003-rally-pass-v1"
const MaxRallyPassAgents = 65536

type RallyActionKind string

const (
	RallyMovePrimary RallyActionKind = "move-primary"
	RallyMoveCounter RallyActionKind = "move-counter"
	RallyGroup       RallyActionKind = "group"
)

type RallyPassFrame struct {
	Identity                 ScheduleIdentity
	Revision                 int64
	Agents                   []RallyAgent // complete original logical slots, including explicit dead slots
	Permission, TooExpensive RallyDecision
}
type RallyAction struct {
	ID          string          `json:"id"`
	Serial      uint64          `json:"serial"`
	Revision    int64           `json:"revision"`
	Kind        RallyActionKind `json:"kind"`
	ActorID     string          `json:"actor_id"`
	OtherID     string          `json:"other_id"`
	Destination RallyPosition   `json:"destination"`
	ActorUnits  int64           `json:"actor_units"`
	OtherUnits  int64           `json:"other_units"`
	Estimated   bool            `json:"estimated,omitempty"`
}
type RallyActionOutcome struct {
	ActionID string
	Success  bool
}
type RallyPassPair struct {
	PrimaryID   string        `json:"primary_id"`
	PartnerID   string        `json:"partner_id"`
	Countermove RallyDecision `json:"countermove"`
	Promote     bool          `json:"promote"`
	Estimated   bool          `json:"estimated,omitempty"`
}
type RallyPassReceipt struct {
	ActionID    string `json:"action_id"`
	OutcomeHash string `json:"outcome_hash"`
}
type RallyPassAdvance struct {
	PrimaryID string `json:"primary_id"`
	PartnerID string `json:"partner_id,omitempty"`
	Promote   bool   `json:"promote,omitempty"`
	DeadSkip  bool   `json:"dead_skip,omitempty"`
}
type RallyPassCheckpoint struct {
	Schema       string             `json:"schema"`
	Identity     ScheduleIdentity   `json:"identity"`
	TaskID       string             `json:"task_id"`
	Grid         AnalysisGridConfig `json:"grid"`
	SourceIDs    []string           `json:"source_ids"`
	Order        []string           `json:"order"`
	Cursor       int                `json:"cursor"`
	Advances     []RallyPassAdvance `json:"advances,omitempty"`
	Stage        string             `json:"stage"`
	LastRevision int64              `json:"last_revision"`
	Serial       uint64             `json:"serial"`
	Pair         *RallyPassPair     `json:"pair"`
	Pending      *RallyAction       `json:"pending"`
	LastReceipt  *RallyPassReceipt  `json:"last_receipt"`
	Done         bool               `json:"done"`
	ReadyForGoal bool               `json:"ready_for_goal"`
	Failed       bool               `json:"failed"`
	Estimated    bool               `json:"estimated,omitempty"`
}
type RallyPassStep struct {
	Action                               *RallyAction
	Done, ReadyForGoal, Known, Estimated bool
	Status                               TaskStatus
}

// RallyPass is the source RallyTroops temporary-list/action chronology, not an
// army or ordinary-command authority. Its body must resolve whole actions only
// from actual accepted movement/group observations. The existing owned bodies
// perform budgets/garrison/path/transport checks and physical membership proof.
type RallyPass struct{ checkpoint RallyPassCheckpoint }

func NewRallyPass(ctx context.Context, identity ScheduleIdentity, taskID string, grid AnalysisGridConfig, frame RallyPassFrame) (*RallyPass, error) {
	if err := scheduleContext(ctx); err != nil {
		return nil, err
	}
	if err := validateScheduleIdentity(identity); err != nil {
		return nil, err
	}
	if strings.TrimSpace(taskID) == "" || !utf8.ValidString(taskID) || len(taskID) > 256 || len(frame.Agents) > MaxRallyPassAgents {
		return nil, fmt.Errorf("invalid/unbounded source rally pass")
	}
	pass := &RallyPass{checkpoint: RallyPassCheckpoint{Schema: RallyPassSchemaVersion, Identity: identity, TaskID: taskID, Grid: grid, Stage: "select", LastRevision: frame.Revision}}
	for _, agent := range frame.Agents {
		if !validRallyPassID(agent.ID) {
			return nil, fmt.Errorf("invalid/unbounded rally logical slot")
		}
		pass.checkpoint.SourceIDs = append(pass.checkpoint.SourceIDs, agent.ID)
		pass.checkpoint.Order = append(pass.checkpoint.Order, agent.ID)
	}
	if _, err := pass.frame(ctx, frame); err != nil {
		return nil, err
	}
	return pass, nil
}
func (pass *RallyPass) Checkpoint() RallyPassCheckpoint {
	if pass == nil {
		return RallyPassCheckpoint{}
	}
	cp := pass.checkpoint
	cp.SourceIDs = append([]string(nil), cp.SourceIDs...)
	cp.Order = append([]string(nil), cp.Order...)
	cp.Advances = append([]RallyPassAdvance(nil), cp.Advances...)
	if cp.Pair != nil {
		pair := *cp.Pair
		cp.Pair = &pair
	}
	if cp.Pending != nil {
		action := *cp.Pending
		cp.Pending = &action
	}
	if cp.LastReceipt != nil {
		receipt := *cp.LastReceipt
		cp.LastReceipt = &receipt
	}
	return cp
}
func (pass *RallyPass) frame(ctx context.Context, frame RallyPassFrame) (map[string]RallyAgent, error) {
	if err := scheduleContext(ctx); err != nil {
		return nil, err
	}
	if pass == nil || frame.Identity != pass.checkpoint.Identity || frame.Revision < pass.checkpoint.LastRevision || frame.Revision < 0 || len(frame.Agents) != len(pass.checkpoint.SourceIDs) {
		return nil, fmt.Errorf("foreign/regressed/incomplete source rally frame")
	}
	for _, decision := range []RallyDecision{frame.Permission, frame.TooExpensive} {
		if decision.Estimated && !decision.Known {
			return nil, fmt.Errorf("unknown rally gate carries estimate")
		}
	}
	if err := validateRallyRoster(ctx, pass.checkpoint.Grid, frame.Agents); err != nil {
		return nil, err
	}
	byID := make(map[string]RallyAgent, len(frame.Agents))
	for _, agent := range frame.Agents {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		byID[agent.ID] = agent
	}
	for _, id := range pass.checkpoint.SourceIDs {
		if _, present := byID[id]; !present {
			return nil, fmt.Errorf("rally logical slot changed during pass")
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return byID, nil
}
func rallyPassStep(cp RallyPassCheckpoint, known bool) RallyPassStep {
	result := RallyPassStep{Done: cp.Done, ReadyForGoal: cp.ReadyForGoal, Known: known, Estimated: cp.Estimated, Status: TaskInProgress}
	if cp.Pending != nil {
		action := *cp.Pending
		result.Action = &action
		result.Estimated = action.Estimated
	}
	if cp.Failed {
		result.Status = TaskFailed
	} else if cp.Done && cp.ReadyForGoal {
		result.Status = TaskComplete
	}
	return result
}
func (pass *RallyPass) Next(ctx context.Context, frame RallyPassFrame) (next *RallyPass, step RallyPassStep, err error) {
	defer func() {
		if err == nil && ctx != nil {
			if cancelled := ctx.Err(); cancelled != nil {
				next = nil
				step = RallyPassStep{}
				err = cancelled
			}
		}
	}()
	byID, err := pass.frame(ctx, frame)
	if err != nil {
		return nil, RallyPassStep{}, err
	}
	next = &RallyPass{checkpoint: pass.Checkpoint()}
	cp := &next.checkpoint
	cp.LastRevision = frame.Revision
	if cp.Done || cp.Pending != nil {
		return next, rallyPassStep(*cp, true), nil
	}
	ordered := make([]RallyAgent, len(cp.Order))
	for index, id := range cp.Order {
		ordered[index] = byID[id]
	}
	assessment, err := AssessRallyCompletion(ctx, cp.Grid, ordered)
	if err != nil {
		return nil, RallyPassStep{}, err
	}
	// Execute_Task checks expense before permission, even for a complete rally.
	// A failed expense gate is GOAL_FAILED, never permission to pursue the goal.
	if !frame.TooExpensive.Known {
		return next, rallyPassStep(*cp, false), nil
	}
	if frame.TooExpensive.Value {
		cp.Done = true
		cp.Failed = true
		cp.Pair = nil
		cp.Stage = "done"
		cp.Estimated = frame.TooExpensive.Estimated
		return next, rallyPassStep(*cp, true), nil
	}
	// AI-041: after the earlier expense check, do not force already-complete
	// positions to move. Permission alone may skip rally, not the expense test.
	skipExact := frame.Permission.Known && !frame.Permission.Value && !frame.Permission.Estimated
	skip := frame.Permission.Known && !frame.Permission.Value
	if assessment.Complete.Known && assessment.Complete.Value || skip {
		cp.Done = true
		cp.ReadyForGoal = true
		cp.Pair = nil
		cp.Stage = "done"
		cp.Estimated = frame.TooExpensive.Estimated || !skipExact && !(assessment.Complete.Known && assessment.Complete.Value && !assessment.Complete.Estimated)
		return next, rallyPassStep(*cp, true), nil
	}
	if !assessment.Complete.Known || !frame.Permission.Known || !frame.TooExpensive.Known {
		return next, rallyPassStep(*cp, false), nil
	}
	estimated := assessment.Complete.Estimated || frame.Permission.Estimated || frame.TooExpensive.Estimated
	// Every pure advancement consumes at least one historical cursor slot. Body
	// actions yield immediately; no unbounded same-snapshot bookkeeping loop.
	for cp.Cursor < len(cp.Order) {
		if err := ctx.Err(); err != nil {
			return nil, RallyPassStep{}, err
		}
		if cp.Pair == nil {
			source := byID[cp.Order[cp.Cursor]]
			if source.Dead {
				cp.Advances = append(cp.Advances, RallyPassAdvance{PrimaryID: source.ID, DeadSkip: true})
				cp.Cursor++
				continue
			}
			partner, err := SelectRallyPartner(ctx, cp.Grid, ordered, source.ID)
			if err != nil {
				return nil, RallyPassStep{}, err
			}
			if !partner.Known {
				return next, rallyPassStep(*cp, false), nil
			}
			if partner.AgentID == "" {
				return nil, RallyPassStep{}, fmt.Errorf("live multi-agent rally has no partner")
			}
			cp.Pair = &RallyPassPair{PrimaryID: source.ID, PartnerID: partner.AgentID, Countermove: partner.Countermove, Promote: partner.DistanceSquared > 0, Estimated: estimated}
			if partner.DistanceSquared == 0 {
				return next, cp.request(RallyGroup, source, byID[partner.AgentID]), nil
			}
			return next, cp.request(RallyMovePrimary, source, byID[partner.AgentID]), nil
		}
		primary, partner := byID[cp.Pair.PrimaryID], byID[cp.Pair.PartnerID]
		if primary.Dead || partner.Dead {
			cp.finishPair()
			ordered = orderRallyAgents(cp.Order, byID)
			continue
		}
		if !primary.Position.Known || !partner.Position.Known {
			return next, rallyPassStep(*cp, false), nil
		}
		if rallyDistanceSquared(cp.Grid, primary.Position, partner.Position) == 0 {
			return next, cp.request(RallyGroup, primary, partner), nil
		}
		if cp.Stage == "after-primary" {
			if !cp.Pair.Countermove.Known {
				return next, rallyPassStep(*cp, false), nil
			}
			if cp.Pair.Countermove.Value {
				// AI-041: CURRENT primary location, not its pre-move origin; canonical
				// co-location was checked above before any reciprocal request is created.
				return next, cp.request(RallyMoveCounter, partner, primary), nil
			}
		}
		cp.finishPair()
		ordered = orderRallyAgents(cp.Order, byID)
	}
	cp.Done = true
	cp.Stage = "done"
	cp.Pair = nil
	cp.ReadyForGoal = false
	return next, rallyPassStep(*cp, true), nil
}
func orderRallyAgents(order []string, byID map[string]RallyAgent) []RallyAgent {
	result := make([]RallyAgent, len(order))
	for index, id := range order {
		result[index] = byID[id]
	}
	return result
}
func rallyActionID(cp RallyPassCheckpoint, action RallyAction) string {
	action.ID = ""
	raw, _ := json.Marshal(struct {
		Identity ScheduleIdentity
		TaskID   string
		Action   RallyAction
	}{cp.Identity, cp.TaskID, action})
	sum := sha256.Sum256(raw)
	return "retail-rally-action-" + hex.EncodeToString(sum[:])
}
func (cp *RallyPassCheckpoint) request(kind RallyActionKind, actor, other RallyAgent) RallyPassStep {
	// Each slot yields at most primary/counter/group; the bounded pass cannot
	// approach uint64 exhaustion. Restored checkpoint serials are validated too.
	cp.Serial++
	destination := other.Position
	if kind == RallyGroup {
		destination = actor.Position
	}
	action := RallyAction{Serial: cp.Serial, Revision: cp.LastRevision, Kind: kind, ActorID: actor.ID, OtherID: other.ID, Destination: destination, ActorUnits: actor.Units, OtherUnits: other.Units, Estimated: cp.Pair.Estimated}
	action.ID = rallyActionID(*cp, action)
	cp.Pending = &action
	return rallyPassStep(*cp, true)
}
func (cp *RallyPassCheckpoint) finishPair() {
	primary, partner := cp.Pair.PrimaryID, cp.Pair.PartnerID
	cp.Advances = append(cp.Advances, RallyPassAdvance{PrimaryID: primary, PartnerID: partner, Promote: cp.Pair.Promote})
	if cp.Pair.Promote {
		order := make([]string, 0, len(cp.Order))
		order = append(order, partner)
		for _, id := range cp.Order {
			if id != partner {
				order = append(order, id)
			}
		}
		cp.Order = order
	}
	for index, id := range cp.Order {
		if id == primary {
			cp.Cursor = index + 1
			break
		}
	}
	cp.Pair = nil
	cp.Stage = "select"
}
func (pass *RallyPass) Resolve(ctx context.Context, frame RallyPassFrame, outcome RallyActionOutcome) (result *RallyPass, err error) {
	defer func() {
		if err == nil && ctx != nil {
			if cancelled := ctx.Err(); cancelled != nil {
				result = nil
				err = cancelled
			}
		}
	}()
	byID, err := pass.frame(ctx, frame)
	if err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(outcome)
	sum := sha256.Sum256(raw)
	digest := hex.EncodeToString(sum[:])
	cp := pass.Checkpoint()
	if cp.LastReceipt != nil && cp.LastReceipt.ActionID == outcome.ActionID {
		if cp.LastReceipt.OutcomeHash != digest {
			return nil, fmt.Errorf("conflicting rally body receipt")
		}
		return &RallyPass{checkpoint: cp}, nil
	}
	if cp.Done || cp.Pending == nil || cp.Pending.ID != outcome.ActionID {
		return nil, fmt.Errorf("stale/nonpending rally body outcome")
	}
	action := *cp.Pending
	cp.LastRevision = frame.Revision
	if outcome.Success && action.Kind == RallyGroup {
		primary, partner := byID[action.ActorID], byID[action.OtherID]
		// AI-046: only the reverse prefix which fits may change armies. A
		// surviving source remainder must be observed, never fabricated dead.
		transferred := min(12-action.ActorUnits, action.OtherUnits)
		remaining := action.OtherUnits - transferred
		sourceProven := remaining == 0 && partner.Dead || remaining > 0 && !partner.Dead && partner.Units == remaining && partner.Position.Known && partner.Position == action.Destination
		if primary.Dead || !sourceProven || primary.Units != action.ActorUnits+transferred || !primary.Position.Known || primary.Position != action.Destination {
			return nil, fmt.Errorf("successful rally group lacks fresh target/source capacity observation")
		}
	}
	cp.Pending = nil
	cp.LastReceipt = &RallyPassReceipt{ActionID: outcome.ActionID, OutcomeHash: digest}
	if !outcome.Success {
		cp.Done = true
		cp.Failed = true
		cp.ReadyForGoal = false
		cp.Pair = nil
		cp.Stage = "done"
		return &RallyPass{checkpoint: cp}, nil
	}
	switch action.Kind {
	case RallyMovePrimary:
		cp.Stage = "after-primary"
	case RallyMoveCounter:
		cp.Stage = "after-counter"
	case RallyGroup:
		cp.finishPair()
	default:
		return nil, fmt.Errorf("unsupported rally body outcome")
	}
	if cp.Serial == math.MaxUint64 {
		return nil, fmt.Errorf("rally action sequence exhausted")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return &RallyPass{checkpoint: cp}, nil
}
