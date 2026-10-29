package ai

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

const OwnedRallyGroupVersion = "ctp2-observed-rally-group-v1"

type OwnedRallyGroup struct {
	Schema          string             `json:"schema"`
	Identity        ControllerIdentity `json:"identity"`
	TaskID          string             `json:"task_id"`
	CreatedRevision int64              `json:"created_revision"`
	CreatedTurn     int                `json:"created_turn"`
	TargetAgentID   string             `json:"target_agent_id"`
	SourceAgentID   string             `json:"source_agent_id"`
	TargetArmyID    string             `json:"target_army_id"`
	SourceArmyID    string             `json:"source_army_id,omitempty"`
	TileID          string             `json:"tile_id"`
	CreateTarget    bool               `json:"create_target,omitempty"`
	TargetUnits     []string           `json:"target_units"`
	Transfers       []string           `json:"transfers"` // exact Group_With reverse source order
}
type OwnedRallyGroupBegin struct {
	Group *OwnedRallyGroup
	Known bool
}
type OwnedRallyGroupStep struct {
	Command *Candidate
	Status  retail.TaskStatus
	Known   bool
}

func rallyCreatedArmyID(group OwnedRallyGroup) string {
	raw, _ := json.Marshal(struct {
		Identity ControllerIdentity
		TaskID   string
		Revision int64
		TargetID string
	}{group.Identity, group.TaskID, group.CreatedRevision, group.TargetAgentID})
	sum := sha256.Sum256(raw)
	return "retail-rally-" + hex.EncodeToString(sum[:16])
}
func validateOwnedRallyGroup(ctx context.Context, input ControllerInput, group OwnedRallyGroup) error {
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return err
	}
	if group.Schema != OwnedRallyGroupVersion || group.Identity != input.Identity() || !ownObservationID(group.TaskID) || len(group.TaskID) > 192 || group.CreatedRevision < 0 || group.CreatedRevision > input.Projection.Revision || group.CreatedTurn < 0 || group.CreatedTurn > input.Projection.Turn || !ownObservationID(group.TileID) || !ownObservationID(group.TargetArmyID) || group.SourceAgentID == group.TargetAgentID || len(group.TargetUnits) < 1 || len(group.Transfers) < 1 || len(group.TargetUnits)+len(group.Transfers) > 12 {
		return fmt.Errorf("invalid/foreign/unbounded rally group")
	}
	if group.CreateTarget {
		if len(group.TargetUnits) != 1 || group.TargetAgentID != "unit:"+group.TargetUnits[0] || group.TargetArmyID != rallyCreatedArmyID(group) {
			return fmt.Errorf("virtual rally target binding changed")
		}
	} else if group.TargetAgentID != "army:"+group.TargetArmyID {
		return fmt.Errorf("rally target army binding changed")
	}
	if group.SourceArmyID != "" {
		if group.SourceAgentID != "army:"+group.SourceArmyID || group.SourceArmyID == group.TargetArmyID {
			return fmt.Errorf("rally source army binding changed")
		}
	} else if len(group.Transfers) != 1 || group.SourceAgentID != "unit:"+group.Transfers[0] {
		return fmt.Errorf("rally source unit binding changed")
	}
	seen := make(map[string]bool, len(group.TargetUnits)+len(group.Transfers))
	for _, members := range [][]string{group.TargetUnits, group.Transfers} {
		for _, id := range members {
			if err := ctx.Err(); err != nil {
				return err
			}
			if !ownObservationID(id) || seen[id] {
				return fmt.Errorf("invalid/duplicate bound rally unit")
			}
			seen[id] = true
		}
	}
	return nil
}

// BeginOwnedRallyGroup implements the co-located Group_With task, not a second
// army authority. Native second-army reverse iteration is recorded ONCE; later
// current canonical leave/join membership is the only progress proof.
func BeginOwnedRallyGroup(ctx context.Context, input ControllerInput, taskID, targetID, sourceID string) (result OwnedRallyGroupBegin, err error) {
	defer func() {
		if err == nil && ctx != nil {
			if cancelled := ctx.Err(); cancelled != nil {
				result = OwnedRallyGroupBegin{}
				err = cancelled
			}
		}
	}()
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return OwnedRallyGroupBegin{}, err
	}
	frame, err := prepareOwnedResourceFrame(ctx, input.Projection)
	if err != nil {
		return OwnedRallyGroupBegin{}, err
	}
	var target, source *OwnedArmyAgent
	for index := range frame.roster.Agents {
		agent := &frame.roster.Agents[index]
		if agent.Agent.ID == targetID {
			target = agent
		}
		if agent.Agent.ID == sourceID {
			source = agent
		}
	}
	if target == nil || source == nil || targetID == sourceID {
		return OwnedRallyGroupBegin{}, fmt.Errorf("rally group requires distinct current owned resources")
	}
	if target.InSpace || source.InSpace || target.TileID == "" || target.TileID != source.TileID || len(target.UnitIDs)+len(source.UnitIDs) > 12 {
		return OwnedRallyGroupBegin{Known: true}, nil
	}
	group := OwnedRallyGroup{Schema: OwnedRallyGroupVersion, Identity: input.Identity(), TaskID: taskID, CreatedRevision: input.Projection.Revision, CreatedTurn: input.Projection.Turn, TargetAgentID: targetID, SourceAgentID: sourceID, TargetArmyID: frame.own[target.UnitIDs[0]].ArmyID, SourceArmyID: frame.own[source.UnitIDs[0]].ArmyID, TileID: target.TileID, TargetUnits: append([]string(nil), target.UnitIDs...)}
	if group.TargetArmyID == "" {
		group.CreateTarget = true
		group.TargetArmyID = rallyCreatedArmyID(group)
	}
	for index := len(source.UnitIDs) - 1; index >= 0; index-- {
		group.Transfers = append(group.Transfers, source.UnitIDs[index])
	}
	if err := validateOwnedRallyGroup(ctx, input, group); err != nil {
		return OwnedRallyGroupBegin{}, err
	}
	return OwnedRallyGroupBegin{Known: true, Group: &group}, nil
}
func NextOwnedRallyGroupCommand(ctx context.Context, input ControllerInput, group OwnedRallyGroup) (result OwnedRallyGroupStep, err error) {
	defer func() {
		if err == nil && ctx != nil {
			if cancelled := ctx.Err(); cancelled != nil {
				result = OwnedRallyGroupStep{}
				err = cancelled
			}
		}
	}()
	if err := validateOwnedRallyGroup(ctx, input, group); err != nil {
		return OwnedRallyGroupStep{}, err
	}
	frame, err := prepareOwnedResourceFrame(ctx, input.Projection)
	if err != nil {
		return OwnedRallyGroupStep{}, err
	}
	failed := OwnedRallyGroupStep{Known: true, Status: retail.TaskFailed}
	allowed := make(map[string]bool, len(group.TargetUnits)+len(group.Transfers))
	sources := make(map[string]bool, len(group.Transfers))
	for _, id := range group.TargetUnits {
		allowed[id] = true
	}
	for _, id := range group.Transfers {
		allowed[id] = true
		sources[id] = true
	}
	targetCount := 0
	for id, unit := range frame.own {
		if err := ctx.Err(); err != nil {
			return OwnedRallyGroupStep{}, err
		}
		if unit.ArmyID == group.TargetArmyID {
			if !allowed[id] {
				return failed, nil
			}
			targetCount++
		}
		if group.SourceArmyID != "" && unit.ArmyID == group.SourceArmyID && !sources[id] {
			return failed, nil
		}
	}
	create := group.CreateTarget && targetCount == 0
	for _, id := range group.TargetUnits {
		unit, present := frame.own[id]
		if !present || unit.TransportID != "" || unit.InSpace || unit.TileID != group.TileID {
			return failed, nil
		}
		if create {
			if unit.ArmyID != "" {
				return failed, nil
			}
		} else if unit.ArmyID != group.TargetArmyID {
			return failed, nil
		}
	}
	if targetCount == 0 && !create {
		return failed, nil
	}
	pending := make([]string, 0, len(group.Transfers))
	for _, id := range group.Transfers {
		unit, present := frame.own[id]
		if !present || unit.TransportID != "" || unit.InSpace || unit.TileID != group.TileID {
			return failed, nil
		}
		if unit.ArmyID == group.TargetArmyID {
			continue
		}
		if unit.ArmyID != "" && unit.ArmyID != group.SourceArmyID {
			return failed, nil
		}
		pending = append(pending, id)
	}
	if targetCount+len(pending) > 12 {
		return failed, nil
	}
	if len(pending) == 0 && !create {
		return OwnedRallyGroupStep{Known: true, Status: retail.TaskComplete}, nil
	}
	if input.Projection.PlanningStatus == visibility.PlanningStatusQueued || input.Projection.PlanningStatus == visibility.PlanningStatusClosed {
		return OwnedRallyGroupStep{Known: true, Status: retail.TaskAlreadyMoved}, nil
	}
	kind := engine.CommandArmyCreate
	entity := group.TargetUnits[0]
	var payload any = struct {
		ArmyID  string   `json:"army_id"`
		UnitIDs []string `json:"unit_ids"`
	}{group.TargetArmyID, append([]string(nil), group.TargetUnits...)}
	if !create {
		entity = pending[0]
		unit := frame.own[entity]
		kind = engine.CommandArmyJoin
		armyID := group.TargetArmyID
		if unit.ArmyID != "" {
			kind = engine.CommandArmyLeave
			armyID = unit.ArmyID
		}
		payload = struct {
			ArmyID string `json:"army_id"`
			UnitID string `json:"unit_id"`
		}{armyID, entity}
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return OwnedRallyGroupStep{}, err
	}
	return OwnedRallyGroupStep{Known: true, Status: retail.TaskInProgress, Command: &Candidate{Type: kind, EntityID: entity, TargetID: group.TargetArmyID, Payload: raw}}, nil
}
