package engine

import (
	"encoding/json"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"math"
)

const CommandDiplomaticFollowThrough = "diplomatic-follow-through"
const EventDiplomaticFollowThrough = "diplomacy.follow_through"
const threatFollowedThrough = "followed-through"

type nativeFollowThroughPayload struct {
	TargetPlayerID  string                            `json:"target_player_id"`
	PhaseGeneration uint64                            `json:"phase_generation"`
	Threats         []NativeDiplomaticThreatReference `json:"threats"`
}
type NativeDiplomaticFollowThroughEvidence struct {
	PhaseGeneration uint64                            `json:"phase_generation"`
	Threats         []NativeDiplomaticThreatReference `json:"threats"`
	Removed         []string                          `json:"removed"`
	WarDeclared     bool                              `json:"war_declared"`
	EmbargoSet      bool                              `json:"embargo_set"`
}

func (v *NativeDiplomaticFollowThroughEvidence) UnmarshalJSON(raw []byte) error {
	type plain NativeDiplomaticFollowThroughEvidence
	var x plain
	if err := decodeNativeGenesisObject(raw, &x); err != nil {
		return err
	}
	*v = NativeDiplomaticFollowThroughEvidence(x)
	return nil
}
func nativeFollowThroughRoll(s *State, chance float64) (bool, error) {
	if s.RetailRNG == nil || s.RetailRNG.Version != ctp2rng.Version || s.RetailRNG.Calls == math.MaxUint64 {
		return false, fmt.Errorf("native global diplomatic RNG unavailable/exhausted")
	}
	return float64(s.RetailRNG.Next(100)) < chance*100, nil
}
func applyDiplomaticFollowThroughCommand(s *State, c Command) (string, json.RawMessage, error) {
	runtime, err := runtimeRulesForState(*s)
	if err != nil {
		return "", nil, err
	}
	if runtime == nil || runtime.RandomPolicy != ctp2rng.Version || s.RetailRNG == nil {
		return "", nil, fmt.Errorf("native follow-through requires actual global random policy/state")
	}
	var payload nativeFollowThroughPayload
	if err := decodeDiplomaticRequiredObject(c.Payload, map[string]any{"target_player_id": &payload.TargetPlayerID, "phase_generation": &payload.PhaseGeneration, "threats": &payload.Threats}); err != nil {
		return "", nil, err
	}
	if payload.Threats == nil || len(payload.Threats) > 3 {
		return "", nil, fmt.Errorf("native follow-through requires closed exact active scope")
	}
	phase, err := nativePolicyPhaseTarget(s, c.ActorPlayerID, payload.TargetPlayerID, payload.PhaseGeneration, payload.Threats)
	if err != nil {
		return "", nil, err
	}
	// Until the corrected shared ordinary physical preflight/resolver dependency
	// is available, never use legacy free nuclearAttack or a discarded execution
	// as a permission/RNG probe. Reject the whole compound trial before any draw.
	for _, ref := range payload.Threats {
		if ref.Kind == "destroy-city" {
			return "", nil, fmt.Errorf("native nuclear physical preflight unavailable")
		}
	}
	policy := nativeParticipantPolicy(s, c.ActorPlayerID)
	if policy == nil || policy.Lawful == nil || policy.ThreatFollowThrough == nil {
		return "", nil, fmt.Errorf("actual native own policy unavailable")
	}
	d := nativeDirection(s.DiplomaticProtocol, c.ActorPlayerID, payload.TargetPlayerID, false)
	eligibleKinds := make(map[string]bool, len(payload.Threats))
	for _, ref := range payload.Threats {
		eligibleKinds[ref.Kind] = true
	}
	result := NativeDiplomaticFollowThroughEvidence{PhaseGeneration: phase.Generation, Threats: append([]NativeDiplomaticThreatReference{}, payload.Threats...), Removed: []string{}}
	wasAtWar := playersAtWar(*s, c.ActorPlayerID, payload.TargetPlayerID)
	if !wasAtWar {
		active := oldestNativeActiveThreat(d, "declare-war")
		if active != nil && eligibleKinds["declare-war"] {
			execute := *policy.Lawful
			if !execute {
				execute, err = nativeFollowThroughRoll(s, *policy.ThreatFollowThrough)
				if err != nil {
					return "", nil, err
				}
			}
			if execute {
				// Source removes the threat BEFORE the close-embassies-wonder veto. The
				// ordinary actual result (not a hidden chooser preview) determines war.
				id := active.ID
				if err := retireNativeActiveThreat(d, id, s.Phase.Turn, threatFollowedThrough); err != nil {
					return "", nil, err
				}
				result.Removed = append(result.Removed, id)
				if !HasActiveWonderEffect(*s, payload.TargetPlayerID, EffectCloseEmbassies) {
					setWarState(s, c.ActorPlayerID, payload.TargetPlayerID, true)
					result.WarDeclared = true
				}
			}
		}
	}
	active := oldestNativeActiveThreat(d, "trade-embargo")
	if active != nil && eligibleKinds["trade-embargo"] {
		if !nativeDiplomaticEmbargo(*s, c.ActorPlayerID, payload.TargetPlayerID) {
			execute := *policy.Lawful
			if !execute {
				execute, err = nativeFollowThroughRoll(s, *policy.ThreatFollowThrough)
				if err != nil {
					return "", nil, err
				}
			}
			if execute {
				if err := setNativeDiplomaticEmbargo(s, c.ActorPlayerID, payload.TargetPlayerID, true); err != nil {
					return "", nil, err
				}
				result.EmbargoSet = true
			}
		}
		// Source always retires embargo, independently of chance; a war miss above
		// retains its own threat. First actual end date is never rewritten.
		id := active.ID
		if err := retireNativeActiveThreat(d, id, s.Phase.Turn, threatFollowedThrough); err != nil {
			return "", nil, err
		}
		result.Removed = append(result.Removed, id)
	}
	phase.ConsumedTargets = append(phase.ConsumedTargets, payload.TargetPlayerID)
	recordNativeFollowThroughObservation(s, c.ActorPlayerID, payload.TargetPlayerID, result)
	body, _ := json.Marshal(result)
	return EventDiplomaticFollowThrough, body, nil
}
