package ai

import (
	"context"
	"fmt"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

// ObservedNativeTaskCohort freezes source-reconciled preparation references,
// not issuance authority or canonical permission tokens.
// UnitIDs and CargoIDs retain actual source array order; Members has the same
// top-then-cargo order and binds each ID to its observed own arrival callback.
type ObservedNativeTaskCohort struct {
	AgentID  string                 `json:"agent_id"`
	UnitIDs  []string               `json:"unit_ids"`
	CargoIDs []string               `json:"cargo_ids"`
	Members  []ObservedNativeMember `json:"members"`
}

// FreezeObservedNativeTaskCohorts permits freezing current references only. It proves neither
// source scheduler permission nor an older body's completion/consumption. The
// same locked factory must replay actual history and source task policy before
// issuing this cohort with a real command and its original work CAS.
func FreezeObservedNativeTaskCohorts(ctx context.Context, in ControllerInput, observed ObservedNativeLifecycle, agentIDs []string) ([]ObservedNativeTaskCohort, bool, error) {
	known, err := ReconcileObservedNativeLifecycle(ctx, in, observed)
	if err != nil || !known {
		return nil, false, err
	}
	if len(agentIDs) == 0 || len(agentIDs) > engine.MaxAIPhysicalBodyUnits {
		return nil, false, fmt.Errorf("invalid native task cohort bound")
	}
	members := make(map[string]ObservedNativeMember, len(observed.Members))
	for _, u := range observed.Members {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		members[u.UnitID] = u
	}
	own := make(map[string]visibility.UnitProjection, len(observed.Members))
	for _, u := range in.Projection.Units {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		if u.OwnerID == in.Projection.ViewerPlayerID {
			own[u.ID] = u
		}
	}
	armies := make(map[string][]string, len(observed.Armies))
	for _, a := range observed.Armies {
		armies[a.ArmyID] = a.UnitIDs
	}
	cargo := make(map[string][]string, len(in.Projection.NativePhysicalOrder.Cargo))
	cargoMembers := map[string]bool{}
	// Admit the entire current owner cargo closure before using any prefix. A
	// missing record is UNKNOWN, never an empty carrier reconstructed by ID sort.
	for _, row := range in.Projection.NativePhysicalOrder.Cargo {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		carrier, ok := own[row.TransportUnitID]
		if _, duplicate := cargo[row.TransportUnitID]; !ok || duplicate || carrier.CargoCapacity <= 0 || row.UnitIDs == nil || len(row.UnitIDs) > carrier.CargoCapacity {
			return nil, false, fmt.Errorf("invalid current native cargo roster")
		}
		cargo[row.TransportUnitID] = row.UnitIDs
		for _, id := range row.UnitIDs {
			if err := ctx.Err(); err != nil {
				return nil, false, err
			}
			u, ok := own[id]
			if !ok || cargoMembers[id] || id == carrier.ID || u.TransportID != carrier.ID || u.ArmyID != "" || u.TileID != "" || u.InSpace {
				return nil, false, fmt.Errorf("native cargo reference differs from source order")
			}
			// Nested transport execution has no complete source task adapter yet.
			if u.CargoCapacity > 0 {
				return nil, false, nil
			}
			cargoMembers[id] = true
		}
	}
	for _, u := range own {
		if u.CargoCapacity > 0 {
			if _, ok := cargo[u.ID]; !ok {
				return nil, false, nil
			}
		}
		if u.TransportID != "" && !cargoMembers[u.ID] {
			return nil, false, fmt.Errorf("current cargo omitted from source roster")
		}
	}
	used := map[string]bool{}
	agents := map[string]bool{}
	out := make([]ObservedNativeTaskCohort, 0, len(agentIDs))
	for _, agent := range agentIDs {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		if !rallyPhysicalKey(agent) || len(agent) > engine.MaxAIPhysicalReferenceBytes+5 || strings.ContainsRune(agent, 0) || agents[agent] {
			return nil, false, fmt.Errorf("duplicate/invalid source task agent")
		}
		agents[agent] = true
		var top []string
		if strings.HasPrefix(agent, "army:") {
			var ok bool
			top, ok = armies[strings.TrimPrefix(agent, "army:")]
			if !ok {
				return nil, false, fmt.Errorf("source task army unavailable")
			}
		} else {
			id := strings.TrimPrefix(agent, "unit:")
			u, ok := own[id]
			if !ok || u.ArmyID != "" || u.TransportID != "" {
				return nil, false, fmt.Errorf("source task unit alias unavailable")
			}
			top = []string{id}
		}
		if len(top) == 0 || len(top) > 12 {
			return nil, false, fmt.Errorf("invalid source task army members")
		}
		cohort := ObservedNativeTaskCohort{AgentID: agent, UnitIDs: append([]string{}, top...), CargoIDs: []string{}, Members: []ObservedNativeMember{}}
		for _, id := range top {
			u, ok := own[id]
			if !ok || u.TransportID != "" {
				return nil, false, fmt.Errorf("source top member is unavailable/cargo")
			}
			cohort.CargoIDs = append(cohort.CargoIDs, cargo[id]...)
		}
		for _, list := range [][]string{cohort.UnitIDs, cohort.CargoIDs} {
			for _, id := range list {
				m, ok := members[id]
				u := own[id]
				if !ok || used[id] || !ownObservationID(u.TypeID) || len(id) > engine.MaxAIPhysicalReferenceBytes || strings.ContainsRune(id, 0) || len(m.ArmyID) > engine.MaxAIPhysicalReferenceBytes || strings.ContainsRune(m.ArmyID, 0) {
					return nil, false, fmt.Errorf("overlapping/unknown source task member")
				}
				used[id] = true
				ref := ObservedNativeUnitReference{TypeID: u.TypeID, TileID: u.TileID, TransportID: u.TransportID, InSpace: u.InSpace}
				if err := validateObservedNativeUnitReference(&ref); err != nil {
					return nil, false, err
				}
				m.Reference = &ref
				cohort.Members = append(cohort.Members, m)
			}
		}
		out = append(out, cohort)
	}
	return out, true, ctx.Err()
}
