package engine

import (
	"context"
	"fmt"
	"math"
	"reflect"
	"sort"
)

const NativeDiplomaticPolicyPhaseVersion = "ctp2-source-diplomatic-policy-phase-v1"

type NativeDiplomaticThreatReference struct {
	ID           string `json:"id"`
	ProposalID   string `json:"proposal_id"`
	Generation   uint64 `json:"generation"`
	FromPlayerID string `json:"from_player_id"`
	ToPlayerID   string `json:"to_player_id"`
	Kind         string `json:"kind"`
	CreatedTurn  int    `json:"created_turn"`
}
type NativeDiplomaticPolicyPhase struct {
	Source          *NativeSourceCallbackReference    `json:"source,omitempty"`
	Version         string                            `json:"version"`
	PlayerID        string                            `json:"player_id"`
	Turn            int                               `json:"turn"`
	Generation      uint64                            `json:"generation"`
	Revision        int64                             `json:"revision"`
	Sequence        int64                             `json:"sequence"`
	Eligible        []NativeDiplomaticThreatReference `json:"eligible"`
	ConsumedTargets []string                          `json:"consumed_targets"`
}

func (v *NativeDiplomaticThreatReference) UnmarshalJSON(raw []byte) error {
	type plain NativeDiplomaticThreatReference
	var x plain
	if err := decodeNativeGenesisObject(raw, &x); err != nil {
		return err
	}
	*v = NativeDiplomaticThreatReference(x)
	return nil
}
func (v *NativeDiplomaticPolicyPhase) UnmarshalJSON(raw []byte) error {
	type plain NativeDiplomaticPolicyPhase
	var x plain
	if err := decodeNativeGenesisObject(raw, &x); err != nil {
		return err
	}
	*v = NativeDiplomaticPolicyPhase(x)
	return nil
}
func cloneNativeDiplomaticPolicyPhase(p *NativeDiplomaticPolicyPhase) *NativeDiplomaticPolicyPhase {
	if p == nil {
		return nil
	}
	copy := *p
	copy.Source = copyMapValue(p.Source)
	copy.Eligible = append([]NativeDiplomaticThreatReference{}, p.Eligible...)
	copy.ConsumedTargets = append([]string{}, p.ConsumedTargets...)
	return &copy
}
func nativeParticipantPolicy(s *State, actor string) *DiplomaticParticipantPolicy {
	if s == nil || s.DiplomaticProtocol == nil {
		return nil
	}
	for n := range s.DiplomaticProtocol.Policies {
		if s.DiplomaticProtocol.Policies[n].PlayerID == actor {
			return &s.DiplomaticProtocol.Policies[n]
		}
	}
	return nil
}
func nativeThreatReference(t DiplomaticThreatState) NativeDiplomaticThreatReference {
	return NativeDiplomaticThreatReference{ID: t.ID, ProposalID: t.ProposalID, Generation: t.Generation, FromPlayerID: t.FromPlayerID, ToPlayerID: t.ToPlayerID, Kind: t.Detail.Kind, CreatedTurn: t.CreatedTurn}
}

// BeginNativeDiplomaticPolicyPhase is a trusted SHARED canonical lifecycle seam,
// after actual NextStrategicState/ChangeDiplomacy and immediately before source
// SetDiplomaticState follow-through. It is NOT an HTTP command, AIWork proof or
// read-side reconstruction. The actual lifecycle producer calls this for BOTH
// controllers, even when the eligible scope is EMPTY. Later threats cannot join
// this frozen phase. No state publication, body, IDs or RNG is performed here.
func BeginNativeDiplomaticPolicyPhase(ctx context.Context, s *State, actor string) error {
	if ctx == nil || s == nil {
		return fmt.Errorf("actual shared native policy phase unavailable")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	policy := nativeParticipantPolicy(s, actor)
	if policy == nil {
		return fmt.Errorf("native policy participant unavailable")
	}
	birth, err := OwnNativeDiplomaticGenesis(*s, actor)
	if err != nil {
		return err
	}
	if birth == nil || birth.NativeIdentityHash != policy.NativeIdentityHash {
		return fmt.Errorf("native policy phase actual genesis unavailable")
	}
	player, known := playerByIDValue(*s, actor)
	if !known || player.Lifecycle != PlayerActive {
		return fmt.Errorf("native policy phase owner inactive")
	}
	generation := uint64(1)
	if policy.PolicyPhase != nil {
		if policy.PolicyPhase.Turn >= s.Phase.Turn || policy.PolicyPhase.Generation == math.MaxUint64 {
			return fmt.Errorf("native policy phase reentered/stale/exhausted")
		}
		generation = policy.PolicyPhase.Generation + 1
	}
	phase := &NativeDiplomaticPolicyPhase{Version: NativeDiplomaticPolicyPhaseVersion, PlayerID: actor, Turn: s.Phase.Turn, Generation: generation, Revision: s.Revision, Sequence: s.EventSequence, Eligible: []NativeDiplomaticThreatReference{}, ConsumedTargets: []string{}}
	for _, d := range s.DiplomaticProtocol.Directions {
		if d.FromPlayerID != actor || !nativeDiplomaticPolicyCounterpartAvailable(*s, actor, d.ToPlayerID) {
			continue
		}
		selected := map[string]bool{}
		for _, active := range d.ActiveThreats {
			if !selected[active.Detail.Kind] {
				phase.Eligible = append(phase.Eligible, nativeThreatReference(active))
				selected[active.Detail.Kind] = true
			}
		}
	}
	indices := map[string]int{}
	for _, player := range s.Players {
		if player.NativeIndex != nil {
			indices[player.ID] = *player.NativeIndex
		}
	}
	sort.SliceStable(phase.Eligible, func(a, b int) bool {
		x, y := phase.Eligible[a], phase.Eligible[b]
		if indices[x.ToPlayerID] != indices[y.ToPlayerID] {
			return indices[x.ToPlayerID] < indices[y.ToPlayerID]
		}
		return nativeDiplomaticThreatKindOrder(x.Kind) < nativeDiplomaticThreatKindOrder(y.Kind)
	})
	if err := validateNativeDiplomaticPolicyPhase(*s, actor, phase); err != nil {
		return err
	}
	cancelNativeNuclearAttempts(s, func(a NativeDiplomaticNuclearAttempt) bool { return a.PlayerID == actor })
	policy.PolicyPhase = phase
	return nil
}

// The source BeginTurn loop visits counterpart indices1+ with mutual contact.
// Contact is one shared bilateral fact here; liveness is normal server authority,
// never inferred from a remembered foreign city or an old issued threat.
func nativeDiplomaticPolicyCounterpartAvailable(s State, actor, target string) bool {
	owner, ownerKnown := playerByIDValue(s, actor)
	peer, peerKnown := playerByIDValue(s, target)
	if !ownerKnown || !peerKnown || owner.Lifecycle != PlayerActive || peer.Lifecycle != PlayerActive || actor == target || peer.NativeIndex == nil || *peer.NativeIndex < 1 {
		return false
	}
	relation := relationForPlayers(s, actor, target)
	return relation != nil && relation.Contact
}

func nativeDiplomaticThreatKindOrder(kind string) int {
	switch kind {
	case "declare-war":
		return 0
	case "trade-embargo":
		return 1
	case "destroy-city":
		return 2
	default:
		return -1
	}
}

func validateNativeDiplomaticPolicyPhase(s State, actor string, p *NativeDiplomaticPolicyPhase) error {
	if p == nil {
		return nil
	}
	if p.Version != NativeDiplomaticPolicyPhaseVersion || p.PlayerID != actor || p.Generation == 0 || p.Turn < 1 || p.Turn > s.Phase.Turn || p.Revision < 0 || p.Revision > s.Revision || p.Sequence < 0 || p.Sequence > s.EventSequence || p.Eligible == nil || p.ConsumedTargets == nil || len(p.Eligible) > 93 || len(p.ConsumedTargets) > 31 {
		return fmt.Errorf("invalid native policy phase owner/frontier/closed scope")
	}
	if p.Source != nil {
		runtime, err := runtimeRulesForState(s)
		if err != nil {
			return err
		}
		row := nativeDiplomaticParticipantFor(&s, actor)
		if row == nil {
			return ErrNativeSourceFrameUnavailable
		}
		cursor, err := nativeParticipantCursorFor(s, actor, runtime)
		if err != nil {
			return err
		}
		if err := validateNativeDiplomaticEventReference(s, *row, cursor, runtime, p.Source); err != nil {
			return err
		}
		if p.Source.FrameTurn != p.Turn {
			return fmt.Errorf("source policy phase turn rebound")
		}
	}
	seen := map[string]bool{}
	targets := map[string]bool{}
	owner, ownerKnown := playerByIDValue(s, actor)
	if !ownerKnown || owner.NativeIndex == nil || s.DiplomaticProtocol == nil {
		return fmt.Errorf("native policy phase actual participant unavailable")
	}
	lastIndex, lastKind := -1, -1
	for _, ref := range p.Eligible {
		if ref.FromPlayerID != actor || ref.ToPlayerID == actor || ref.ToPlayerID == "" || ref.Generation == 0 || ref.ProposalID == "" || ref.ID != ref.ProposalID+":threat:"+ref.Kind || !validDiplomaticThreatKind(ref.Kind) || ref.CreatedTurn < 1 || ref.CreatedTurn > p.Turn || seen[ref.ID] {
			return fmt.Errorf("invalid native policy phase threat birth")
		}
		peer, peerKnown := playerByIDValue(s, ref.ToPlayerID)
		if !peerKnown || peer.NativeIndex == nil {
			return fmt.Errorf("native policy phase counterpart unavailable")
		}
		id, err := NativeDiplomaticProposalID(*owner.NativeIndex, *peer.NativeIndex, ref.Generation)
		direction := nativeDirection(s.DiplomaticProtocol, actor, ref.ToPlayerID, false)
		kindOrder := nativeDiplomaticThreatKindOrder(ref.Kind)
		if err != nil || id != ref.ProposalID || direction == nil || ref.Generation > direction.Generation || *peer.NativeIndex < lastIndex || *peer.NativeIndex == lastIndex && kindOrder <= lastKind {
			return fmt.Errorf("native policy phase birth/order/unique kind rebound")
		}
		lastIndex, lastKind = *peer.NativeIndex, kindOrder
		seen[ref.ID] = true
		targets[ref.ToPlayerID] = true
	}
	consumed := map[string]bool{}
	for _, target := range p.ConsumedTargets {
		if !targets[target] || consumed[target] {
			return fmt.Errorf("native policy phase consumed foreign/duplicate target")
		}
		consumed[target] = true
	}
	return nil
}
func nativePolicyPhaseTarget(s *State, actor, target string, generation uint64, refs []NativeDiplomaticThreatReference) (*NativeDiplomaticPolicyPhase, error) {
	if s == nil || !nativeDiplomaticPolicyCounterpartAvailable(*s, actor, target) {
		return nil, fmt.Errorf("native policy phase owner/counterpart/contact unavailable")
	}
	policy := nativeParticipantPolicy(s, actor)
	if policy == nil || policy.PolicyPhase == nil {
		return nil, fmt.Errorf("actual native policy phase unavailable")
	}
	p := policy.PolicyPhase
	if p.Generation != generation || p.Turn != s.Phase.Turn {
		return nil, fmt.Errorf("native follow-through phase stale/rebound")
	}
	for _, consumed := range p.ConsumedTargets {
		if consumed == target {
			return nil, fmt.Errorf("native follow-through phase target already consumed")
		}
	}
	expected := []NativeDiplomaticThreatReference{}
	for _, ref := range p.Eligible {
		if ref.ToPlayerID == target {
			expected = append(expected, ref)
		}
	}
	if len(expected) == 0 || !reflect.DeepEqual(expected, refs) {
		return nil, fmt.Errorf("native follow-through borrowed/gapped actual phase scope")
	}
	for _, ref := range expected {
		d := nativeDirection(s.DiplomaticProtocol, actor, target, false)
		active := oldestNativeActiveThreat(d, ref.Kind)
		if active == nil || nativeThreatReference(*active) != ref {
			return nil, fmt.Errorf("native follow-through actual oldest threat birth invalidated")
		}

	}
	return p, nil
}

// ValidateNativeDiplomaticPolicyPhaseAttempt is a pure same-state check. Only
// the actual ordinary follow-through trial consumes the canonical target after
// its chance/effects/physical intent registration all succeed atomically.
func ValidateNativeDiplomaticPolicyPhaseAttempt(s State, actor, target string, generation uint64, refs []NativeDiplomaticThreatReference) error {
	_, err := nativePolicyPhaseTarget(&s, actor, target, generation, refs)
	return err
}
