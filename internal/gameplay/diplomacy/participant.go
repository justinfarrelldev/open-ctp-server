package diplomacy

import (
	"context"
	"fmt"
	"reflect"
)

const ParticipantConstructorPhase = "constructor"

type ProtocolReference struct {
	ProposalID       string `json:"proposal_id"`
	Generation       uint64 `json:"generation"`
	FromPlayerID     string `json:"from_player_id"`
	ToPlayerID       string `json:"to_player_id"`
	Stage            string `json:"stage"`
	Term             string `json:"term"`
	LogicalFrameTurn int    `json:"logical_frame_turn"`
}

// Country strategy is deliberately absent: its ONE canonical authority remains
// Nation.NativeParticipant. PolicyID is the distinct source per-peer DIP state.
type ParticipantPeer struct {
	PlayerID       string                  `json:"player_id"`
	Contact        bool                    `json:"contact"`
	PolicyID       string                  `json:"policy_id"`
	RegardComplete bool                    `json:"regard_complete"`
	TrustComplete  bool                    `json:"trust_complete"`
	Trust          int64                   `json:"trust"`
	Regard         DiplomaticRegardState   `json:"regard"`
	RegardBasis    DiplomaticRegardSummary `json:"regard_basis"`
	RegardBase     int64                   `json:"regard_base"`
	Influences     DiplomaticRegardSummary `json:"influences"`
	LastIncursion  *int64                  `json:"last_incursion"`
	WarDesire      DiplomaticDecision      `json:"war_desire"`
	LastResults    []ProtocolReference     `json:"last_results"`
}
type ParticipantCore struct {
	Phase           string            `json:"phase"`
	CacheGeneration uint64            `json:"cache_generation"`
	Peers           []ParticipantPeer `json:"peers"`
}

func NewParticipantCore(peers []string) (ParticipantCore, error) {
	next := ParticipantCore{Phase: ParticipantConstructorPhase, Peers: []ParticipantPeer{}}
	seen := map[string]bool{}
	if len(peers) > 31 {
		return ParticipantCore{}, fmt.Errorf("participant peer cohort exceeds source slots")
	}
	for _, id := range peers {
		if id == "" || len(id) > 512 || seen[id] {
			return ParticipantCore{}, fmt.Errorf("invalid participant peer cohort")
		}
		seen[id] = true
		never := int64(-1)
		p := ParticipantPeer{PlayerID: id, PolicyID: "DIPLOMACY_DEFAULT", RegardComplete: true, TrustComplete: true, Trust: 500, Regard: DiplomaticRegardState{Total: 500, Effective: 500, LastDecayRound: -1}, RegardBase: 500, RegardBasis: DiplomaticRegardSummary{LastDecayRound: -1}, Influences: DiplomaticRegardSummary{LastDecayRound: -1}, LastIncursion: &never, LastResults: []ProtocolReference{}}
		for n := range p.Regard.Public {
			p.Regard.Public[n] = 500
		}
		next.Peers = append(next.Peers, p)
	}
	return next, nil
}
func CloneParticipantCore(core ParticipantCore) ParticipantCore {
	next := core
	next.Peers = append([]ParticipantPeer{}, core.Peers...)
	for n := range next.Peers {
		p := &next.Peers[n]
		old := core.Peers[n]
		p.Influences.Buckets = append([]DiplomaticRegardBucket(nil), old.Influences.Buckets...)
		p.RegardBasis.Buckets = append([]DiplomaticRegardBucket(nil), old.RegardBasis.Buckets...)
		for k := range p.Regard.Events {
			p.Regard.Events[k] = append([]DiplomaticRegardEvent(nil), old.Regard.Events[k]...)
		}
		p.LastResults = append([]ProtocolReference{}, old.LastResults...)
		if old.LastIncursion != nil {
			v := *old.LastIncursion
			p.LastIncursion = &v
		}
	}
	return next
}
func ParticipantPeerFor(core *ParticipantCore, id string) *ParticipantPeer {
	for n := range core.Peers {
		if core.Peers[n].PlayerID == id {
			return &core.Peers[n]
		}
	}
	return nil
}
func LogParticipantRegard(ctx context.Context, core ParticipantCore, peer string, category RegardCategory, round, delta, duration int64, explanation string) (ParticipantCore, error) {
	if err := validateDiplomaticContext(ctx); err != nil {
		return ParticipantCore{}, err
	}
	next := CloneParticipantCore(core)
	p := ParticipantPeerFor(&next, peer)
	if p == nil {
		return ParticipantCore{}, fmt.Errorf("participant peer birth unavailable")
	}
	event, err := NewDiplomaticRegardEvent(round, delta, duration, explanation)
	if err != nil {
		return ParticipantCore{}, err
	}
	p.Influences, err = AddSummarizedRegard(p.Influences, category, event)
	if err != nil {
		return ParticipantCore{}, err
	}
	return next, nil
}
func RecomputeParticipantRegard(ctx context.Context, core ParticipantCore, peer string, facts DiplomaticRegardRecompute) (ParticipantCore, error) {
	if err := validateDiplomaticContext(ctx); err != nil {
		return ParticipantCore{}, err
	}
	next := CloneParticipantCore(core)
	p := ParticipantPeerFor(&next, peer)
	if p == nil {
		return ParticipantCore{}, fmt.Errorf("participant peer birth unavailable")
	}
	influences, view, err := RecomputeSummarizedRegard(ctx, p.Influences, facts)
	if err != nil {
		return ParticipantCore{}, err
	}
	p.Influences = influences
	p.RegardBasis = influences
	p.RegardBase = facts.Base
	p.Regard = view
	return next, nil
}

// Constructor literals need no source clock. This deliberately validates ONLY
// the genuine constructor cache, not a current-round/historical callback proof.
func ValidateParticipantConstructorCore(ctx context.Context, core ParticipantCore) error {
	if err := validateDiplomaticContext(ctx); err != nil {
		return err
	}
	peers := make([]string, len(core.Peers))
	for n := range core.Peers {
		peers[n] = core.Peers[n].PlayerID
	}
	expected, err := NewParticipantCore(peers)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(core, expected) {
		return fmt.Errorf("canonical DIP mutation requires actual sealed source callback/clock")
	}
	return nil
}

// Integrity of retained values only. A round argument or valid equation is NOT
// callback authority; the engine adapter separately validates the actual seal.
func ValidateParticipantCore(ctx context.Context, core ParticipantCore, round int64) error {
	if err := ValidateContext(ctx); err != nil {
		return err
	}
	if core.CacheGeneration == 0 || core.Phase == "" || round < 0 {
		return fmt.Errorf("invalid retained participant cache")
	}
	ids := make([]string, len(core.Peers))
	for n, p := range core.Peers {
		ids[n] = p.PlayerID
	}
	if _, err := NewParticipantCore(ids); err != nil {
		return err
	}
	var decays [RegardCategoryCount]*RegardDecay
	for n := range decays {
		decays[n] = &RegardDecay{Positive: 1, Negative: 1}
	}
	for _, p := range core.Peers {
		if p.PolicyID == "" || p.Trust < 0 || p.Trust > 1000 || p.LastIncursion != nil && (*p.LastIncursion < -1 || *p.LastIncursion > round) || p.Influences.LastDecayRound > round || p.RegardBasis.LastDecayRound > round {
			return fmt.Errorf("invalid retained participant peer")
		}
		if _, _, err := RecomputeSummarizedRegard(ctx, p.Influences, DiplomaticRegardRecompute{Round: round, Base: p.RegardBase, Decays: decays}); err != nil {
			return err
		}
		_, cached, err := RecomputeSummarizedRegard(ctx, p.RegardBasis, DiplomaticRegardRecompute{Round: round, Base: p.RegardBase, Decays: decays})
		if err != nil {
			return err
		}
		if cached.Public != p.Regard.Public || cached.Total != p.Regard.Total || cached.Effective != p.Regard.Effective || cached.BestExplanation != p.Regard.BestExplanation || cached.LastDecayRound != p.Regard.LastDecayRound {
			return fmt.Errorf("retained participant cached regard equation rebound")
		}
	}
	return nil
}
