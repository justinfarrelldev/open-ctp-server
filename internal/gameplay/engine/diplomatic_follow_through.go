package engine

import (
	"context"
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
	Nuclear         *NativeDiplomaticNuclearAttempt   `json:"nuclear,omitempty"`
	PhaseGeneration uint64                            `json:"phase_generation"`
	Threats         []NativeDiplomaticThreatReference `json:"threats"`
	Removed         []string                          `json:"removed"`
	WarDeclared     bool                              `json:"war_declared"`
	EmbargoSet      bool                              `json:"embargo_set"`
}

func (v *NativeDiplomaticFollowThroughEvidence) UnmarshalJSON(raw []byte) error {
	type plain NativeDiplomaticFollowThroughEvidence
	var x plain
	if err := decodeDiplomaticObject(raw, map[string]any{"phase_generation": &x.PhaseGeneration, "threats": &x.Threats, "removed": &x.Removed, "war_declared": &x.WarDeclared, "embargo_set": &x.EmbargoSet}, map[string]any{"nuclear": &x.Nuclear}); err != nil {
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
	return applyDiplomaticFollowThroughCommandContext(context.Background(), s, c)
}
func applyDiplomaticFollowThroughCommandContext(ctx context.Context, s *State, c Command) (string, json.RawMessage, error) {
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
	physics, err := prepareNativeDestroyPhysics(ctx, *s, c.ActorPlayerID, payload.TargetPlayerID, payload.Threats)
	if err != nil {
		return "", nil, err
	}
	policy := nativeParticipantPolicy(s, c.ActorPlayerID)
	if policy == nil || policy.Lawful == nil || policy.ThreatFollowThrough == nil {
		return "", nil, fmt.Errorf("actual native own policy unavailable")
	}
	for _, ref := range payload.Threats {
		if ref.Kind == "destroy-city" {
			if err := validateNativeDestroyAttemptCapacity(policy, payload.TargetPlayerID, phase.Generation); err != nil {
				return "", nil, err
			}
		}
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
					if err := setWarStateContext(ctx, s, c.ActorPlayerID, payload.TargetPlayerID, true); err != nil {
						return "", nil, err
					}
					d = nativeDirection(s.DiplomaticProtocol, c.ActorPlayerID, payload.TargetPlayerID, false)
					if d == nil {
						return "", nil, ErrNativeSourceFrameUnavailable
					}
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
	if active := oldestNativeActiveThreat(d, "destroy-city"); active != nil && eligibleKinds["destroy-city"] {
		var ref NativeDiplomaticThreatReference
		for _, r := range payload.Threats {
			if r.Kind == "destroy-city" {
				ref = r
			}
		}
		attempt, err := applyNativeDestroyAttempt(ctx, s, c.ActorPlayerID, payload.TargetPlayerID, phase.Generation, ref, physics)
		if err != nil {
			return "", nil, err
		}
		result.Nuclear = &attempt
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
