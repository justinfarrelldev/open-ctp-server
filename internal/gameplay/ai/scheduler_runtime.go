package ai

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

const schedulerRuntimeWorkKey = "scheduler_runtime"
const MaxSchedulerRuntimeBytes = 8 << 20

type SchedulerRuntimeTarget struct {
	GoalID    string                  `json:"goal_id"`
	TileID    string                  `json:"tile_id"`
	Score     retail.SettlementTarget `json:"score"`
	Estimated bool                    `json:"estimated"`
}
type SchedulerRuntime struct {
	Version         string                      `json:"version"`
	Identity        ControllerIdentity          `json:"identity"`
	PolicyHash      string                      `json:"policy_hash"`
	Generation      uint64                      `json:"generation"`
	CreatedRevision int64                       `json:"created_revision"`
	CreatedTurn     int                         `json:"created_turn"`
	Goals           GoalMemory                  `json:"goals"`
	Targets         []SchedulerRuntimeTarget    `json:"targets"`
	Cohorts         []OwnedRallyPassSlot        `json:"cohorts"`
	Schedule        retail.ScheduleCheckpoint   `json:"schedule"`
	Centers         []SchedulerForeignCenter    `json:"centers"`
	Demand          *StrategicDemandCache       `json:"demand,omitempty"`
	Body            *SchedulerTaskBody          `json:"body,omitempty"`
	Transport       *SchedulerTransportCrossing `json:"transport,omitempty"`
	TransportAction *SchedulerTransportAction   `json:"transport_action,omitempty"`
}
type SettlementSchedulerDecision struct {
	CommandID                                   string
	UnsupportedGoalIDs                          []string
	Runtime                                     *SchedulerRuntime
	Command                                     *Candidate
	Known, Finished, HistoryRequired, Estimated bool
	AwaitingTransportRefresh                    bool
}

func schedulerRuntimeSchedule(ctx context.Context, r SchedulerRuntime) (*retail.Schedule, error) {
	raw, err := json.Marshal(r.Schedule)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	return retail.DecodeSchedule(ctx, raw, hex.EncodeToString(sum[:]), r.Schedule.Identity)
}
func validateSchedulerRuntime(ctx context.Context, in ControllerInput, p *SettlementRuntimePolicy, r SchedulerRuntime) error {
	if err := validateOwnedTransportInput(ctx, in); err != nil {
		return err
	}
	if r.Version != SettlementRuntimeVersion || r.Identity != in.Identity() || r.Generation == 0 || r.CreatedRevision < 0 || r.CreatedRevision > in.Projection.Revision || r.CreatedTurn < 0 || r.CreatedTurn > in.Projection.Turn || len(r.Targets) > MaxPersistentGoals || len(r.Cohorts) > MaxPersistentGoals || len(r.Centers) > MaxPersistentGoals {
		return fmt.Errorf("invalid scheduler runtime birth/pins/bounds")
	}
	if err := validateSchedulerGoalHeader(ctx, in, r); err != nil {
		return err
	}
	expected := retail.ScheduleIdentity{GameID: in.GameID, PlayerID: in.Projection.ViewerPlayerID, Turn: int64(r.CreatedTurn), Pass: r.Generation, RulesVersion: in.Version, RulesHash: in.RulesHash, AIHash: in.CatalogHash}
	if r.Schedule.Identity != expected {
		return fmt.Errorf("scheduler runtime schedule birth rebound")
	}
	if p != nil {
		if r.PolicyHash != p.hash && !(r.Schedule.Done && r.CreatedTurn < in.Projection.Turn) || p.goals.RulesHash() != in.RulesHash || p.goals.CatalogHash() != in.CatalogHash {
			return fmt.Errorf("scheduler policy snapshot rebound")
		}
		if err := validateGoalMemoryInput(ctx, in, r.Goals, p.goals); err != nil {
			return err
		}
	}
	if _, err := schedulerRuntimeSchedule(ctx, r); err != nil {
		return err
	}
	goalIDs := make(map[string]GoalInstance)
	for _, g := range r.Goals.Live {
		goalIDs[g.ID] = g
	}
	targets := make(map[string]bool)
	for _, t := range r.Targets {
		g, known := goalIDs[t.GoalID]
		if !known || targets[t.GoalID] || !ownObservationID(t.TileID) || g.Target.X != t.Score.X || g.Target.Y != t.Score.Y || g.Target.Kind != retail.MapGoalSettle {
			return fmt.Errorf("scheduler target identity rebound")
		}
		targets[t.GoalID] = true
	}
	for _, goal := range r.Schedule.Input.Goals {
		source, known := goalIDs[goal.ID]
		if !known || !targets[goal.ID] || goal.TypeID != source.DefinitionID || goal.TypeOrder != source.TypeOrder || goal.Sequence != source.Sequence {
			return fmt.Errorf("scheduler allocation goal lost source birth")
		}
	}
	units := make(map[string]bool)
	agents := make(map[string]bool)
	for _, c := range r.Cohorts {
		if !rallyPhysicalKey(c.ID) || c.ID != c.AgentID || c.Absorbed || len(c.UnitIDs) < 1 || len(c.UnitIDs) > 12 || agents[c.ID] {
			return fmt.Errorf("scheduler source cohort invalid")
		}
		agents[c.ID] = true
		for _, u := range c.UnitIDs {
			if !ownObservationID(u) || units[u] {
				return fmt.Errorf("scheduler duplicated source member")
			}
			units[u] = true
		}
	}
	for _, s := range r.Schedule.Input.Squads {
		for _, a := range s.Agents {
			if !agents[a.ID] {
				return fmt.Errorf("scheduler agent lost source cohort")
			}
		}
	}
	if r.Body != nil {
		if err := validateSchedulerTaskBody(ctx, in, r, *r.Body); err != nil {
			return err
		}
	}
	if err := validateSchedulerCoastalTransport(ctx, in, r); err != nil {
		return err
	}
	if r.Demand != nil {
		if err := validateStrategicDemandInput(ctx, *r.Demand, in); err != nil {
			return err
		}
	}
	return nil
}
func schedulerRuntimeFromRoot(ctx context.Context, in ControllerInput, p *SettlementRuntimePolicy, root map[string]json.RawMessage) (*SchedulerRuntime, error) {
	raw, ok := root[schedulerRuntimeWorkKey]
	if !ok {
		return nil, nil
	}
	var r SchedulerRuntime
	if err := decodeCanonicalControllerEnvelope(ctx, raw, MaxSchedulerRuntimeBytes, &r); err != nil {
		return nil, err
	}
	if err := validateSchedulerRuntime(ctx, in, p, r); err != nil {
		return nil, err
	}
	if err := validateControllerComponentTurn(in, r.CreatedTurn); err != nil {
		return nil, err
	}
	if r.TransportAction != nil {
		if err := validateControllerComponentTurn(in, r.TransportAction.Turn); err != nil {
			return nil, err
		}
	}
	if r.Transport != nil {
		if err := validateControllerComponentTurn(in, r.Transport.Reservation.CreatedTurn); err != nil {
			return nil, err
		}
	}
	return &r, nil
}
func SettlementSchedulerFromWork(ctx context.Context, in ControllerInput, p *SettlementRuntimePolicy) (*SchedulerRuntime, error) {
	root, err := controllerWorkRoot(ctx, in)
	if err != nil {
		return nil, err
	}
	return schedulerRuntimeFromRoot(ctx, in, p, root)
}
func cloneSchedulerRuntime(r SchedulerRuntime) (SchedulerRuntime, error) {
	raw, err := json.Marshal(r)
	if err != nil {
		return SchedulerRuntime{}, err
	}
	var out SchedulerRuntime
	err = json.Unmarshal(raw, &out)
	return out, err
}
func beginSettlementScheduler(ctx context.Context, in ControllerInput, p *SettlementRuntimePolicy, previous *SchedulerRuntime, history SettlementEventMemory) (*SchedulerRuntime, bool, error) {
	if p == nil || p.goals.RulesHash() != in.RulesHash || p.goals.CatalogHash() != in.CatalogHash {
		return nil, false, fmt.Errorf("foreign settlement scheduler policy")
	}
	var centers []SchedulerForeignCenter
	var goals GoalMemory
	var prior *retail.Schedule
	generation := uint64(1)
	if previous != nil {
		if previous.Generation == math.MaxUint64 {
			return nil, false, fmt.Errorf("scheduler generation exhausted")
		}
		generation = previous.Generation + 1
		centers = previous.Centers
		goals = cloneGoalMemory(previous.Goals)
		var err error
		prior, err = schedulerRuntimeSchedule(ctx, *previous)
		if err != nil {
			return nil, false, err
		}
	} else {
		var err error
		goals, err = NewGoalMemory(ctx, in, p.goals)
		if err != nil {
			return nil, false, err
		}
	}
	observed, known, err := observeSchedulerRuntimeMap(ctx, in, centers)
	if err != nil || !known {
		return nil, false, err
	}
	plan, err := PlanSettlementFromEventMemory(ctx, in, history, p.settlement)
	if err != nil {
		return nil, false, err
	}
	rawScores := make(map[[2]int]float64, len(plan.Candidates))
	for _, candidate := range plan.Candidates {
		if candidate.Value != nil {
			rawScores[[2]int{candidate.X, candidate.Y}] = *candidate.Value
		}
	}
	requested := make([]string, 0, len(plan.Selection.Targets))
	for _, site := range plan.Selection.Targets {
		requested = append(requested, site.ID)
	}
	if len(requested) > 4096 {
		return nil, false, fmt.Errorf("settlement site query bound")
	}
	quotes, err := visibility.QuoteSettlementSites(ctx, in.Projection, requested)
	if err != nil {
		return nil, false, err
	}
	allowed := make(map[string]bool)
	for _, q := range quotes {
		if q.Known && q.Available {
			allowed[q.TileID] = true
		}
	}
	sites := []retail.SettlementTarget{}
	byPoint := make(map[[2]int]retail.SettlementTarget)
	for _, site := range plan.Selection.Targets {
		if allowed[site.ID] {
			sites = append(sites, site)
			byPoint[[2]int{site.X, site.Y}] = site
		}
	}
	// Process_Goal_Changes removes observed invalid sites before new callbacks;
	// the monotonically retained creation counter prevents ID resurrection.
	live := goals.Live[:0]
	for _, g := range goals.Live {
		if _, ok := byPoint[[2]int{g.Target.X, g.Target.Y}]; ok {
			live = append(live, g)
		}
	}
	goals.Live = live
	definitions := []retail.MapGoalDefinition{}
	counts := []retail.MapGoalCount{}
	for _, g := range p.goals.Goals() {
		definitions = append(definitions, retail.MapGoalDefinition{ID: g.ID, Types: g.Targets})
		count := int64(0)
		for _, live := range goals.Live {
			if live.DefinitionID == g.ID {
				count++
			}
		}
		counts = append(counts, retail.MapGoalCount{GoalID: g.ID, Count: count})
	}
	generated, err := retail.GenerateMapGoalTargets(ctx, retail.MapGoalGenerationInput{Grid: goals.Grid, Definitions: definitions, Active: p.active, Existing: counts, Settlements: sites})
	if err != nil {
		return nil, false, err
	}
	goals, err = QueueMapGoals(ctx, in, goals, p.goals, generated.Targets)
	if err != nil {
		return nil, false, err
	}
	goals, err = MergePendingGoals(ctx, in, goals, p.goals)
	if err != nil {
		return nil, false, err
	}
	own, err := ObserveOwnedArmies(ctx, in.Projection)
	if err != nil {
		return nil, false, err
	}
	var oldSquads []retail.AllocationSquad
	if prior != nil {
		oldSquads = prior.Checkpoint().Input.Squads
	}
	squads, err := ObserveOwnedSquads(ctx, own, oldSquads, true)
	if err != nil {
		return nil, false, err
	}
	allocation := retail.AllocationInput{Cities: len(history.State.Cities), Budgets: p.active, Squads: squads}
	r := &SchedulerRuntime{Version: SettlementRuntimeVersion, Identity: in.Identity(), PolicyHash: p.hash, Generation: generation, CreatedRevision: in.Projection.Revision, CreatedTurn: in.Projection.Turn, Goals: goals, Centers: observed.centers}
	if demand, known, err := CaptureStrategicDemand(ctx, in); err != nil {
		return nil, false, err
	} else if known {
		r.Demand = &demand
	}
	for _, a := range own.Agents {
		r.Cohorts = append(r.Cohorts, OwnedRallyPassSlot{ID: a.Agent.ID, AgentID: a.Agent.ID, UnitIDs: append([]string(nil), a.UnitIDs...)})
	}
	route, err := NewOwnedGoalMovementPlanner(ctx, in)
	if err != nil {
		return nil, false, err
	}
	tester, err := NewOwnedOrderTester(ctx, in)
	if err != nil {
		return nil, false, err
	}
	bids, err := prepareSettlementSchedulerBids(ctx, in, p, route, tester)
	if err != nil {
		return nil, false, err
	}
	work := 0
	for _, instance := range goals.Live {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		definition, _ := p.goals.Goal(instance.DefinitionID)
		site, ok := byPoint[[2]int{instance.Target.X, instance.Target.Y}]
		if !ok {
			continue
		}
		budget, err := p.strategy.GoalByID(definition.ID)
		if err != nil {
			return nil, false, err
		}
		rawScore, scoreKnown := rawScores[[2]int{site.X, site.Y}]
		if !scoreKnown {
			return nil, false, nil
		}
		priority, known, err := observed.priority(ctx, definition, budget.Priority, retail.SettlementTarget{X: site.X, Y: site.Y, Land: site.Land, Value: rawScore}, history)
		if err != nil || !known {
			return nil, false, err
		}
		strengthPolicy, known := p.forces[definition.ID]
		if !known {
			return nil, false, fmt.Errorf("missing bound source goal force policy")
		}
		needed, err := retail.ComputeNeededGoalStrength(ctx, strengthPolicy, retail.GoalStrengthFacts{})
		if err != nil || !needed.Known {
			return nil, false, err
		}
		allocation.Goals = append(allocation.Goals, retail.AllocationGoal{ID: instance.ID, TypeID: definition.ID, TypeOrder: definition.Ordinal, Sequence: instance.Sequence, Priority: priority, RequiredClass: definition.RequiredClass, Needed: needed.Strength, Incremental: definition.Incremental})
		r.Targets = append(r.Targets, SchedulerRuntimeTarget{GoalID: instance.ID, TileID: site.ID, Score: site, Estimated: definition.PriorityWeights(0).DistanceEnemy != 0})
		for _, agent := range own.Agents {
			work++
			if work > retail.MaxAnalysisGridWork {
				return nil, false, fmt.Errorf("scheduler bid work bound")
			}
			bid, known, err := bids.bid(ctx, definition, agent, priority, site)
			if err != nil {
				return nil, false, err
			}
			if !known {
				return nil, false, nil
			}
			allocation.Bids = append(allocation.Bids, retail.AllocationBid{GoalID: instance.ID, AgentID: agent.Agent.ID, Value: bid})
		}
	}
	identity := retail.ScheduleIdentity{GameID: in.GameID, PlayerID: in.Projection.ViewerPlayerID, Turn: int64(in.Projection.Turn), Pass: generation, RulesVersion: in.Version, RulesHash: in.RulesHash, AIHash: in.CatalogHash}
	schedule, err := retail.ReconcileSchedule(ctx, prior, identity, allocation, nil)
	if err != nil {
		return nil, false, err
	}
	r.Schedule = schedule.Checkpoint()
	return r, true, nil
}

// StepSettlementScheduler executes no authority. It derives native source
// outcomes from actual roster/task state and emits one ordinary body. Finished
// is ONLY land-pass completion; global end-turn authority belongs to the parent.
func StepSettlementScheduler(ctx context.Context, in ControllerInput, p *SettlementRuntimePolicy) (result SettlementSchedulerDecision, err error) {
	defer func() {
		if err == nil && ctx != nil && ctx.Err() != nil {
			result = SettlementSchedulerDecision{}
			err = ctx.Err()
		}
		result.UnsupportedGoalIDs = p.UnsupportedGoals()
		if result.Command != nil && result.Command.Type == engine.CommandFoundCity && result.Runtime != nil && result.Runtime.Body != nil {
			result.CommandID = result.Runtime.Body.CommandID
		}
		if result.Runtime != nil {
			for _, target := range result.Runtime.Targets {
				result.Estimated = result.Estimated || target.Estimated
			}
		}
	}()
	if p == nil {
		return SettlementSchedulerDecision{}, fmt.Errorf("settlement runtime requires actual compiled policy")
	}

	if err := validateOwnedTransportInput(ctx, in); err != nil {
		return SettlementSchedulerDecision{}, err
	}
	previous, err := SettlementSchedulerFromWork(ctx, in, p)
	if err != nil {
		return SettlementSchedulerDecision{}, err
	}
	var r *SchedulerRuntime
	if previous == nil || previous.Schedule.Done && previous.CreatedTurn < in.Projection.Turn {
		history, err := SettlementHistoryFromWork(ctx, in)
		if err != nil {
			return SettlementSchedulerDecision{}, err
		}
		if history == nil || history.Draining || history.Cursor != (CityHistoryCursor{Sequence: in.EventSequence, ActorOrdinal: -1}) {
			return SettlementSchedulerDecision{HistoryRequired: true}, nil
		}
		var known bool
		r, known, err = beginSettlementScheduler(ctx, in, p, previous, *history)
		if err != nil || !known {
			return SettlementSchedulerDecision{}, err
		}
	} else {
		copy, err := cloneSchedulerRuntime(*previous)
		if err != nil {
			return SettlementSchedulerDecision{}, err
		}
		r = &copy
	}
	var frame *schedulerTaskFrame
	for pure := 0; pure < MaxPersistentGoals*4; pure++ {
		if err := ctx.Err(); err != nil {
			return SettlementSchedulerDecision{}, err
		}
		schedule, err := schedulerRuntimeSchedule(ctx, *r)
		if err != nil {
			return SettlementSchedulerDecision{}, err
		}
		if r.Body != nil {
			if frame == nil {
				frame, err = prepareSchedulerTaskFrame(ctx, in)
				if err != nil {
					return SettlementSchedulerDecision{}, err
				}
			}
			command, outcome, known, err := advanceSchedulerTask(ctx, in, p, r, frame)
			if err != nil {
				return SettlementSchedulerDecision{}, err
			}
			if !known {
				awaiting := r.TransportAction != nil && schedulerTransportPending(*r)
				return SettlementSchedulerDecision{Runtime: r, Known: awaiting, AwaitingTransportRefresh: awaiting}, nil
			}
			if command != nil {
				return SettlementSchedulerDecision{Runtime: r, Command: command, Known: true}, nil
			}
			if outcome == nil {
				return SettlementSchedulerDecision{}, fmt.Errorf("scheduler body produced no physical/source outcome")
			}
			schedule, err = schedule.Resolve(ctx, *outcome)
			if err != nil {
				return SettlementSchedulerDecision{}, err
			}
			r.Schedule = schedule.Checkpoint()
			r.Body = nil
			continue
		}
		schedule, task, err := schedule.Next(ctx)
		if err != nil {
			return SettlementSchedulerDecision{}, err
		}
		r.Schedule = schedule.Checkpoint()
		if task == nil {
			// Completion of this versioned land subphase cannot authorize ending the
			// whole turn. Parent continues governor/diplomacy/other goal/opportunity work.
			return SettlementSchedulerDecision{Runtime: r, Known: true, Finished: true}, nil
		}
		body, err := beginSchedulerTask(ctx, in, p, *r, *task)
		if err != nil {
			return SettlementSchedulerDecision{}, err
		}
		r.Body = &body
	}
	return SettlementSchedulerDecision{}, fmt.Errorf("scheduler pure work bound")
}
func PrepareSettlementSchedulerCheckpoint(ctx context.Context, in ControllerInput, p *SettlementRuntimePolicy, next *SchedulerRuntime) (*engine.AIWorkTransition, error) {
	if next == nil {
		return nil, fmt.Errorf("scheduler runtime cannot discard birth/tombstones")
	}
	if err := validateSchedulerRuntime(ctx, in, p, *next); err != nil {
		return nil, err
	}
	if err := validateSettlementSchedulerExternalResources(ctx, in, *next); err != nil {
		return nil, err
	}
	root, err := controllerWorkRoot(ctx, in)
	if err != nil {
		return nil, err
	}
	previous, err := schedulerRuntimeFromRoot(ctx, in, p, root)
	if err != nil {
		return nil, err
	}
	if previous != nil && reflect.DeepEqual(previous, next) {
		return nil, nil
	}
	expected, err := StepSettlementScheduler(ctx, in, p)
	if err != nil {
		return nil, err
	}
	if !expected.Known || !reflect.DeepEqual(expected.Runtime, next) {
		return nil, fmt.Errorf("scheduler draft differs from actual source task transition")
	}
	raw, err := json.Marshal(next)
	if err != nil {
		return nil, err
	}
	if len(raw) > MaxSchedulerRuntimeBytes {
		return nil, fmt.Errorf("scheduler runtime byte bound")
	}
	sum := sha256.Sum256(raw)
	return prepareControllerComponentWork(in, root, schedulerRuntimeWorkKey, raw, hex.EncodeToString(sum[:]))
}
