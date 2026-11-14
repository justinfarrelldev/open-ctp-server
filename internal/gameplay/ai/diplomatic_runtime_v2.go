package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/jsoncopy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"math"
	"sort"
	"strings"
)

const PersistentDiplomacyVersion = "ctp2-source-observer-diplomacy-v2"
const ObserverDiplomaticRegardPolicy = "ctp2-owner-evidence-no-counterpart-private-coefficients-v1"
const diplomaticStrategyPhaseVersion = "ctp2-source-diplomatic-new-strategy-boundary-v1"

type DiplomaticMotivation struct {
	Kind     string `json:"kind"`
	Priority int64  `json:"priority"`
}

func sortDiplomaticMotivations(in []DiplomaticMotivation) ([]DiplomaticMotivation, error) {
	out := append([]DiplomaticMotivation(nil), in...)
	for _, m := range out {
		if m.Priority < math.MinInt32 || m.Priority > math.MaxInt32 || m.Kind == "" {
			return nil, fmt.Errorf("invalid motivation priority/identity")
		}
	}
	// AI-062: source priority < retained; unsafe priority&&type&&arg comparator
	// replaced by strict ascending priority and stable actual callback chronology.
	sort.SliceStable(out, func(i, j int) bool { return out[i].Priority < out[j].Priority })
	return out, nil
}

type PersistentDiplomaticPeer struct {
	NativePacts      *NativeDiplomaticPactFacts     `json:"native_pacts,omitempty"`
	PlayerID         string                         `json:"player_id"`
	Contact          bool                           `json:"contact"`
	WarInitiator     string                         `json:"war_initiator"`
	Embassy          bool                           `json:"embassy"`
	Trade            bool                           `json:"trade"`
	History          retail.DiplomaticHistoryFacts  `json:"history"`
	LastIncursion    *int64                         `json:"last_incursion"`
	RegardComplete   bool                           `json:"regard_complete"`
	TrustComplete    bool                           `json:"trust_complete"`
	Trust            int64                          `json:"trust"`
	Regard           retail.DiplomaticRegardState   `json:"regard"`
	RegardBasis      DiplomaticRegardSummary        `json:"regard_basis"`
	RegardBase       int64                          `json:"regard_base"`
	Influences       DiplomaticRegardSummary        `json:"influences"`
	DiplomacyState   string                         `json:"diplomacy_state"`
	WarDesire        retail.DiplomaticDecision      `json:"war_desire"`
	LastNegotiations []DiplomaticNegotiationSummary `json:"last_negotiations"`
	OwnStop          *DiplomaticPromiseSummary      `json:"own_stop"`
	OtherStop        *DiplomaticPromiseSummary      `json:"other_stop"`
}
type DiplomaticPromiseSummary struct {
	AdvanceID string `json:"advance_id"`
	Start     int    `json:"start"`
	End       *int   `json:"end"`
}
type DiplomaticNegotiationSummary struct {
	FromPlayerID string                         `json:"from_player_id"`
	ToPlayerID   string                         `json:"to_player_id"`
	Response     engine.AIDiplomaticObservation `json:"response"`
	Term         string                         `json:"term"`
	Turn         int                            `json:"turn"`
}
type PersistentDiplomaticProposal struct {
	Birth DiplomaticHistoryCursor        `json:"birth"`
	Fact  engine.AIDiplomaticObservation `json:"fact"`
}
type PersistentDiplomaticState struct {
	LocalUnsupportedEffects bool                               `json:"local_unsupported_effects"`
	NativeIdentityHash      string                             `json:"native_identity_hash,omitempty"`
	Participants            []string                           `json:"participants"`
	Source                  DiplomaticSourceSnapshot           `json:"source"`
	Version                 string                             `json:"version"`
	RegardPolicy            string                             `json:"regard_policy"`
	Identity                ControllerIdentity                 `json:"identity"`
	PersonalityID           string                             `json:"personality_id"`
	Turn                    int                                `json:"turn"`
	Revision                int64                              `json:"revision"`
	Cursor                  DiplomaticHistoryCursor            `json:"cursor"`
	ParentRevision          int64                              `json:"parent_revision"`
	Frontier                int64                              `json:"frontier"`
	Draining                bool                               `json:"draining"`
	RemainderKnown          bool                               `json:"remainder_known"`
	AttributesPending       bool                               `json:"attributes_pending"`
	NeedsStrategy           bool                               `json:"needs_strategy"`
	InitialStrategy         RetainedOriginalStrategicPolicy    `json:"initial_strategy"`
	Strategy                RetainedOriginalStrategicPolicy    `json:"strategy"`
	Peers                   []PersistentDiplomaticPeer         `json:"peers"`
	Pending                 []PersistentDiplomaticProposal     `json:"pending"`
	ResponseCount           uint64                             `json:"response_count"`
	LastResponse            *engine.AIDiplomaticObservation    `json:"last_response"`
	AttributesFrame         *DiplomaticAttributesFrame         `json:"attributes_frame"`
	LastFinishedTurn        int                                `json:"last_finished_turn"`
	MotivationPolicy        DiplomaticMotivationPolicySnapshot `json:"motivation_policy"`
	Motivations             []DiplomaticMotivation             `json:"motivations"`
	MotivationsComplete     bool                               `json:"motivations_complete"`
	FriendCountKnown        bool                               `json:"friend_count_known"`
	EnemyCountKnown         bool                               `json:"enemy_count_known"`
	FriendCount             int                                `json:"friend_count"`
	EnemyCount              int                                `json:"enemy_count"`
	CacheGeneration         uint64                             `json:"cache_generation"`
}
type persistentDiplomaticTransition struct {
	Page       *DiplomaticHistoryPage
	Boundary   *DiplomaticStrategyBoundary
	Attributes *DiplomaticAttributesBoundary
}
type PersistentDiplomacy struct {
	state PersistentDiplomaticState
	draft []persistentDiplomaticTransition
}

func (m PersistentDiplomacy) Snapshot() PersistentDiplomaticState {
	if out, err := jsoncopy.Copy(m.state); err == nil {
		return out
	}
	// Preserve the original codec's zero/partial result for unsupported or
	// invalid future values; this API historically returns no error. Domain
	// validation remains separate and is never memoized by a snapshot copy.
	raw, _ := json.Marshal(m.state)
	var out PersistentDiplomaticState
	_ = json.Unmarshal(raw, &out)
	return out
}
func validatePersistentDiplomaticInput(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram) error {
	return validateDiplomaticCoreInput(ctx, in, p, engine.AIDiplomaticObservationVersion2)
}
func validateDiplomaticCoreInput(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram, historyVersion string) error {
	if ctx == nil {
		return fmt.Errorf("persistent diplomacy needs context")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if p != nil {
		if _, err := controllerWorkRoot(ctx, in); err != nil {
			return err
		}
	}
	if p != nil && p.ContentHash() != in.CatalogHash || in.Projection.Diplomacy == nil || in.Projection.Diplomacy.DiplomaticHistoryVersion != historyVersion {
		return fmt.Errorf("persistent diplomacy requires actual V2 owner baseline/program")
	}
	return nil
}
func NewPersistentDiplomacy(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram, personality, version string) (PersistentDiplomacy, error) {
	if version != PersistentDiplomacyVersion {
		return PersistentDiplomacy{}, fmt.Errorf("unsupported V2 runtime version")
	}
	return newDiplomaticCore(ctx, in, p, personality, version, engine.AIDiplomaticObservationVersion2)
}
func newDiplomaticCore(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram, personality, version, historyVersion string) (PersistentDiplomacy, error) {
	if err := validateDiplomaticCoreInput(ctx, in, p, historyVersion); err != nil {
		return PersistentDiplomacy{}, err
	}
	if in.EventSequence != 0 || in.Projection.Revision != 0 || in.Projection.Turn != 1 || in.Work != nil || len(in.Projection.Diplomacy.Proposals) != 0 || len(in.Projection.Diplomacy.Relations) != 0 {
		return PersistentDiplomacy{}, fmt.Errorf("persistent diplomacy requires explicit fresh constructor")
	}
	identityHash, err := actualDiplomaticIdentityHash(in, personality)
	if err != nil {
		return PersistentDiplomacy{}, err
	}
	retained, policy, err := InitializeOriginalStrategicPolicy(ctx, p, personality)
	if err != nil {
		return PersistentDiplomacy{}, err
	}
	if policy.PersonalityOrdinal == 0 {
		return PersistentDiplomacy{}, fmt.Errorf("neutral diplomat is not a political controller")
	}
	source, err := compileDiplomaticSourceSnapshot(ctx, p, personality)
	if err != nil {
		return PersistentDiplomacy{}, err
	}
	participants, err := initialDiplomaticParticipants(in)
	if err != nil {
		return PersistentDiplomacy{}, err
	}
	return PersistentDiplomacy{state: PersistentDiplomaticState{NativeIdentityHash: identityHash, Participants: participants, Source: source, Version: version, RegardPolicy: ObserverDiplomaticRegardPolicy, Identity: in.Identity(), PersonalityID: retained.PersonalityID, Turn: 1, Cursor: DiplomaticHistoryCursor{ActorOrdinal: -1}, FriendCountKnown: true, EnemyCountKnown: true, AttributesPending: true, InitialStrategy: retained, Strategy: retained}}, nil
}

func persistentPeer(s *PersistentDiplomaticState, id string) (*PersistentDiplomaticPeer, error) {
	for n := range s.Peers {
		if s.Peers[n].PlayerID == id {
			return &s.Peers[n], nil
		}
	}
	born := false
	for _, initial := range s.Participants {
		if initial == id {
			born = true
			break
		}
	}
	if !born {
		return nil, fmt.Errorf("foreign birth lacks actual constructor/history proof")
	}
	if id == "" || id == s.Identity.PlayerID || len(s.Peers) >= 31 {
		return nil, fmt.Errorf("invalid/full source political peer roster")
	}
	never := func() *int64 { n := int64(-1); return &n }
	peer := PersistentDiplomaticPeer{PlayerID: id, RegardComplete: !s.LocalUnsupportedEffects, TrustComplete: !s.LocalUnsupportedEffects, Trust: 500, DiplomacyState: "DIPLOMACY_DEFAULT", LastIncursion: never(), History: retail.DiplomaticHistoryFacts{WarStart: never(), WarEnd: never(), LastHotwarAttackRound: never(), LastColdwarAttackRound: nil}, RegardBasis: DiplomaticRegardSummary{LastDecayRound: -1}, RegardBase: 500, Influences: DiplomaticRegardSummary{LastDecayRound: -1}, Regard: retail.DiplomaticRegardState{Total: 500, Effective: 500, LastDecayRound: -1}}
	for n := range peer.Regard.Public {
		peer.Regard.Public[n] = 500
	}
	if s.Version == NativeDiplomacyVersion {
		peer.NativePacts = &NativeDiplomaticPactFacts{}
	}
	s.Peers = append(s.Peers, peer)
	return &s.Peers[len(s.Peers)-1], nil
}
func recomputePersistentPeer(ctx context.Context, source DiplomaticSourceSnapshot, peer *PersistentDiplomaticPeer, turn int, decay bool) error {
	policy, err := source.state(peer.DiplomacyState)
	if err != nil {
		return err
	}
	var decays [retail.RegardCategoryCount]*retail.RegardDecay
	for n := range decays {
		d := policy.Decays[n]
		decays[n] = &d
	}
	treaties := retail.DiplomaticTreaties{Peace: peer.History.PeaceActive, TradePact: peer.Trade}
	if f := peer.NativePacts; f != nil {
		treaties.Alliance = f.Alliance
		treaties.MilitaryPact = f.Military
		treaties.ResearchPact = f.Research
	}
	base := retail.BaseDiplomaticRegard(treaties)
	influences, view, err := recomputeSummarizedRegard(ctx, peer.Influences, retail.DiplomaticRegardRecompute{Round: int64(turn), Decay: decay, Base: base, Decays: decays})
	if err != nil {
		return err
	}
	peer.Influences = influences
	peer.RegardBasis = influences
	peer.RegardBase = base
	peer.Regard = view
	return nil
}
func addPersistentInfluence(ctx context.Context, source DiplomaticSourceSnapshot, peer *PersistentDiplomaticPeer, round int, category retail.RegardCategory, key string) error {
	policy, err := source.state(peer.DiplomacyState)
	if err != nil {
		return err
	}
	var delta *int64
	switch key {
	case "PreemptiveAttackRegardCost":
		delta = policy.PreemptiveAttackRegardCost
	default:
		return fmt.Errorf("unsupported source influence")
	}
	if delta == nil {
		return nil
	}
	event, err := retail.NewDiplomaticRegardEvent(int64(round), *delta, 0, "REGARD_EVENT_UNPROVOKED_ATTACK")
	if err != nil {
		return err
	}
	peer.Influences, err = addSummarizedRegard(peer.Influences, category, event)
	if err != nil {
		return err
	}
	return nil
}

// A real turn-start journal only marks this phase due. The current owned
// Selection-boundary proof drives UpdateAttributes/cache before old-policy decay.
// New strategy is deliberately unread here; queued motivations wait for proof.
func advanceDiplomaticAttributesAndRegard(ctx context.Context, p *rules.OriginalAIProgram, s *PersistentDiplomaticState, turn int, quote DiplomaticIncursionQuote, nativeSource ...NativeDiplomaticCallbackSource) error {
	if s.NeedsStrategy || !s.AttributesPending || turn != s.Turn || s.CacheGeneration == math.MaxUint64 {
		return fmt.Errorf("missing/repeated native diplomatic turn phase")
	}
	s.FriendCount = 0
	s.FriendCountKnown = true
	s.EnemyCountKnown = true
	s.EnemyCount = 0
	s.Motivations = nil
	s.MotivationsComplete = false
	s.CacheGeneration++
	for n := range s.Peers {
		peer := &s.Peers[n]
		if !peer.Contact {
			continue
		}
		if peer.History.WarActive {
			s.EnemyCount++
		} else if !peer.RegardComplete {
			s.FriendCountKnown = false
			s.EnemyCountKnown = false
		} else if peer.Regard.Effective <= 300 {
			s.EnemyCount++
		} else if peer.Regard.Effective >= 700 || peer.NativePacts.excludesIncursion() {
			s.FriendCount++
		}
		policy, err := s.Source.state(peer.DiplomacyState)
		if err != nil {
			return err
		}

		if peer.TrustComplete && peer.NativePacts.grantsPactTrust() {
			if len(nativeSource) != 1 {
				return fmt.Errorf("native pact trust source unavailable")
			}
			callback, err := nativeSource[0].state(peer.DiplomacyState)
			if err != nil {
				return err
			}
			peer.Trust, err = retail.ApplyDiplomaticTrustChange(peer.Trust, callback.HasPactTrustBonus)
			if err != nil {
				return err
			}
		}
		if peer.TrustComplete && (peer.History.PeaceActive || peer.NativePacts != nil && peer.NativePacts.Ceasefire) && peer.Trust < 520 {
			bonus := optionalDiplomaticValue(policy.NoWarTrustBonus)
			peer.Trust, err = retail.ApplyDiplomaticTrustChange(peer.Trust, bonus)
			if err != nil {
				return err
			}
		}
		// Latest directional stop slot is retained; exact ==20, not >=20.
		if stop := peer.OtherStop; stop != nil && stop.End == nil && turn-stop.Start == 20 {
			bonus := optionalDiplomaticValue(policy.FollowThroughTrustBonus)
			peer.Trust, err = retail.ApplyDiplomaticTrustChange(peer.Trust, bonus)
			if err != nil {
				return err
			}
		}

		if !peer.History.WarActive && !peer.NativePacts.excludesIncursion() {
			// AI-064: current positive evidence is never suppressed by a stale stamp.
			positive := false
			for _, id := range quote.Positives {
				if id == peer.PlayerID {
					positive = true
					break
				}
			}
			if positive {
				stamp := int64(turn)
				peer.LastIncursion = &stamp
			} else {
				unknown := quote.UnknownOwner
				for _, id := range quote.Unknown {
					if id == peer.PlayerID {
						unknown = true
						break
					}
				}
				if unknown {
					peer.LastIncursion = nil
				}
			}
		}
	}
	warCount := 0
	for _, peer := range s.Peers {
		if peer.Contact && peer.History.WarActive {
			warCount++
		}
	}
	for n := range s.Peers {
		peer := &s.Peers[n]
		if !peer.Contact {
			continue
		}
		clocks, err := retail.ObserveDiplomaticClocks(int64(turn), peer.History)
		if err != nil {
			return err
		}
		facts := retail.DiplomaticWarFacts{TurnsAtPeace: clocks.TurnsAtPeace, TurnsAtWar: clocks.TurnsAtWar, LastHotwarAttackAge: clocks.LastHotwarAttackAge, EffectiveRegard: &peer.Regard.Effective, Trust: &peer.Trust}
		if !peer.RegardComplete {
			facts.EffectiveRegard = nil
		}
		if !peer.TrustComplete {
			facts.Trust = nil
		}
		if warCount == 0 || warCount == 1 || !peer.History.WarActive {
			best := warCount == 0 || peer.History.WarActive
			facts.BestHotwarEnemy = &best
		}
		peer.WarDesire, err = retail.ComputeDiplomaticWarDesire(ctx, s.Source.Traits, facts)
		if err != nil {
			return err
		}
	}

	for n := range s.Peers {
		if s.Peers[n].Contact {
			if err := recomputePersistentPeer(ctx, s.Source, &s.Peers[n], turn, true); err != nil {
				return err
			}
		}
	}
	s.Turn = turn
	s.AttributesPending = false
	s.NeedsStrategy = true
	return nil
}

// Opaque proof; only the trusted owner retained-strategy PHASE producer in this
// package may construct it after its actual source transition. It is not an API
// accepting arbitrary strategy IDs or controller-supplied dynamic predicates.
type DiplomaticStrategyBoundary struct {
	identity         ControllerIdentity
	turn             int
	version          string
	sequence         uint64
	hash             string
	retained         RetainedOriginalStrategicPolicy
	motivationPolicy DiplomaticMotivationPolicySnapshot
}

func newDiplomaticStrategyBoundary(in ControllerInput, retained RetainedOriginalStrategicPolicy) *DiplomaticStrategyBoundary {
	b := &DiplomaticStrategyBoundary{identity: in.Identity(), turn: in.Projection.Turn, version: diplomaticStrategyPhaseVersion, retained: retained}
	if in.Work != nil {
		b.sequence = in.Work.Sequence
		b.hash = in.Work.ContentHash
	}
	return b
}
func FinishDiplomaticTurn(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram, m PersistentDiplomacy, b *DiplomaticStrategyBoundary) (PersistentDiplomacy, error) {
	if p == nil || m.state.Version != PersistentDiplomacyVersion {
		return PersistentDiplomacy{}, fmt.Errorf("actual pinned V2 source program is required")
	}
	return finishDiplomaticTurn(ctx, in, p, m, b)
}
func finishDiplomaticTurn(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram, m PersistentDiplomacy, b *DiplomaticStrategyBoundary) (PersistentDiplomacy, error) {
	if err := validatePersistentDiplomaticInput(ctx, in, p); err != nil {
		return PersistentDiplomacy{}, err
	}
	return finishDiplomaticCoreTurn(ctx, in, p, m, b)
}
func finishDiplomaticCoreTurn(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram, m PersistentDiplomacy, b *DiplomaticStrategyBoundary) (PersistentDiplomacy, error) {
	s := m.Snapshot()
	sequence := uint64(0)
	hash := ""
	if in.Work != nil {
		sequence = in.Work.Sequence
		hash = in.Work.ContentHash
	}
	if s.AttributesFrame == nil || s.AttributesFrame.Revision != in.Projection.Revision || s.AttributesFrame.Sequence != in.EventSequence {
		return PersistentDiplomacy{}, fmt.Errorf("new strategy cannot reuse stale attributes/world snapshot")
	}
	if b == nil || !s.NeedsStrategy || b.identity != in.Identity() || b.turn != s.Turn || b.turn != in.Projection.Turn || b.version != diplomaticStrategyPhaseVersion || b.sequence != sequence || b.hash != hash || b.retained.PersonalityID != s.PersonalityID {
		return PersistentDiplomacy{}, fmt.Errorf("missing/stale/foreign new-strategy phase proof")
	}
	if b.retained.Composition.Base != s.Strategy.Composition.Base || b.retained.Composition.CatalogHash != in.CatalogHash {
		return PersistentDiplomacy{}, fmt.Errorf("new strategy rebound constructor/pin")
	}
	bcopy := *b
	var err error
	if p != nil {
		_, strategy, e := p.AdvanceRetainedStrategy(b.retained.Composition, nil)
		if e != nil {
			return PersistentDiplomacy{}, e
		}
		bcopy.motivationPolicy, e = compileDiplomaticMotivationPolicy(strategy)
		if e != nil {
			return PersistentDiplomacy{}, e
		}
	} else {
		if _, e := rules.EncodeRetainedStrategy(b.retained.Composition); e != nil {
			return PersistentDiplomacy{}, e
		}
	}
	b = &bcopy
	traits := s.Source.Traits
	for n := range s.Peers {
		peer := &s.Peers[n]
		if !peer.Contact {
			continue
		}
		var effective *int64
		if peer.RegardComplete {
			effective = &peer.Regard.Effective
		}
		policy, err := retail.SelectDiplomaticState(ctx, retail.DiplomaticStateObservation{ViewerID: s.Identity.PlayerID, OpponentID: peer.PlayerID, Contact: true, Personality: s.Source.Traits, DesireWar: peer.WarDesire, EffectiveRegard: effective})
		if err != nil {
			return PersistentDiplomacy{}, err
		}
		if policy.Incomplete {
			return PersistentDiplomacy{}, fmt.Errorf("next diplomatic state lacks authorized intelligence")
		}
		peer.DiplomacyState = policy.State
	}
	// Reverse source motivation callback chronology: EnlistFriends precedes
	// DesireMakeFriend precedes DesireGold. Unknown rank/force families stay marked
	// incomplete; a positive known motivation is still retained, never fabricated.
	motivations := []DiplomaticMotivation{}
	add := func(kind, key string) error {
		var value *int64
		switch key {
		case "DesireMakeFriend":
			value = b.motivationPolicy.MakeFriend
		case "DesireGold":
			value = b.motivationPolicy.Gold
		case "DesireEnlistFriend":
			value = b.motivationPolicy.EnlistFriend
		}
		if value == nil {
			return fmt.Errorf("missing native motivation getter %s", key)
		}
		if *value < math.MinInt32 || *value > math.MaxInt32 {
			return fmt.Errorf("invalid native motivation priority")
		}
		motivations = append(motivations, DiplomaticMotivation{Kind: kind, Priority: *value})
		return nil
	}
	if s.FriendCount > 0 && s.EnemyCount > 0 {
		if err := add("enlist-friend", "DesireEnlistFriend"); err != nil {
			return PersistentDiplomacy{}, err
		}
	}
	if (traits.Diplomatic || traits.Passive) && s.FriendCountKnown && s.FriendCount == 0 {
		if err := add("make-friend", "DesireMakeFriend"); err != nil {
			return PersistentDiplomacy{}, err
		}
	}
	if traits.Economic {
		if err := add("gold", "DesireGold"); err != nil {
			return PersistentDiplomacy{}, err
		}
	}
	s.Motivations, err = sortDiplomaticMotivations(motivations)
	if err != nil {
		return PersistentDiplomacy{}, err
	}
	s.Strategy = b.retained
	s.Strategy.Composition.Overlays = append([]string{}, b.retained.Composition.Overlays...)
	s.LastFinishedTurn = s.Turn
	s.MotivationPolicy = b.motivationPolicy
	s.NeedsStrategy = false
	result := PersistentDiplomacy{state: s, draft: append([]persistentDiplomaticTransition(nil), m.draft...)}
	copy := *b
	copy.retained = s.Strategy
	result.draft = append(result.draft, persistentDiplomaticTransition{Boundary: &copy})
	return result, nil
}
func applyPersistentDiplomaticFact(ctx context.Context, p *rules.OriginalAIProgram, s *PersistentDiplomaticState, entry DiplomaticHistoryEntry) error {
	if err := engine.ValidateAIDiplomaticObservationV2(entry.Observation, s.Identity.PlayerID, max(s.Turn, entry.Observation.Turn)); err != nil {
		return err
	}
	return applyDiplomaticCoreFact(ctx, p, s, entry)
}
func applyDiplomaticCoreFact(ctx context.Context, p *rules.OriginalAIProgram, s *PersistentDiplomaticState, entry DiplomaticHistoryEntry) error {
	f := entry.Observation
	if f.Evidence != nil {
		owned := *f.Evidence
		f.Evidence = &owned
	}

	if f.Kind == "turn-start" {
		if s.NeedsStrategy || s.AttributesPending || f.Turn != s.Turn+1 {
			return fmt.Errorf("missing source attributes/strategy phase before next round")
		}
		s.Turn = f.Turn
		s.AttributesPending = true
		return nil
	}
	if f.Turn != s.Turn || s.NeedsStrategy {
		return fmt.Errorf("diplomatic event crossed unfinished source phase")
	}
	if f.Kind == "local-regard-unsupported" {
		s.LocalUnsupportedEffects = true
		for n := range s.Peers {
			s.Peers[n].RegardComplete = false
			s.Peers[n].TrustComplete = false
		}
		return nil
	}
	id := f.FromPlayerID
	if id == s.Identity.PlayerID {
		id = f.ToPlayerID
	}
	peer, err := persistentPeer(s, id)
	if err != nil {
		return err
	}
	switch f.Kind {
	case "contact", "embassy":
		peer.Contact = true
		if f.Kind == "embassy" && f.FromPlayerID == s.Identity.PlayerID {
			peer.Embassy = true
		}
	case "war":
		peer.WarInitiator = f.FromPlayerID
		peer.Contact = true
		peer.Trade = false
		peer.History.WarActive = true
		peer.History.PeaceActive = false
		start := int64(f.Turn)
		peer.History.WarStart = &start
	case "peace":
		peer.History.WarActive = false
		peer.History.PeaceActive = true
		if peer.History.WarStart != nil && *peer.History.WarStart >= 0 {
			end := int64(f.Turn)
			peer.History.WarEnd = &end
		}
	case "hot-attack":
		peer.Contact = true
		if f.ToPlayerID == s.Identity.PlayerID {
			if f.Evidence.War != peer.History.WarActive || f.Evidence.Peace != peer.History.PeaceActive || f.Evidence.Trade != peer.Trade {
				return fmt.Errorf("pre-attack own pair evidence/history disagreement")
			}
			if err := applyPersistentViolation(ctx, s.Source, peer, f.Turn, true); err != nil {
				return err
			}
			if err := applyPersistentViolation(ctx, s.Source, peer, f.Turn, false); err != nil {
				return err
			}
			stamp := int64(f.Turn)
			peer.History.LastHotwarAttackRound = &stamp
			if !f.Evidence.War || (peer.History.WarStart != nil && *peer.History.WarStart == int64(f.Turn) && peer.WarInitiator != s.Identity.PlayerID) {
				if err := addPersistentInfluence(ctx, s.Source, peer, f.Turn, retail.RegardMilitarySafety, "PreemptiveAttackRegardCost"); err != nil {
					return err
				}
				policy, err := s.Source.state(peer.DiplomacyState)
				if err != nil {
					return err
				}
				delta := optionalDiplomaticValue(policy.PreemptiveAttackTrustCost)
				peer.Trust, err = retail.ApplyDiplomaticTrustChange(peer.Trust, delta)
				if err != nil {
					return err
				}
			}
		}
		// City/civilian loss and related local callbacks need actual companion
		// proofs. Do not treat their unported influence as known zero on either side.
		peer.RegardComplete = false
		peer.TrustComplete = false

	case "territorial-entry":
		// Native clock changes only at current attributes. Until the actual per-step
		// withdrawal/InvaderMovement callbacks are implemented, subtotal is incomplete.
		if f.ToPlayerID == s.Identity.PlayerID {
			peer.RegardComplete = false
			peer.TrustComplete = false
		}
	case "proposed":
		peer.Contact = true // successful ordinary proposal positively requires actual contact
		for _, old := range s.Pending {
			if old.Fact.ProposalID == f.ProposalID {
				return fmt.Errorf("duplicate live diplomatic identity")
			}
		}
		if len(s.Pending) >= 128 {
			return fmt.Errorf("pending diplomacy exceeds supported bound")
		}
		s.Pending = append(s.Pending, PersistentDiplomaticProposal{Birth: DiplomaticHistoryCursor{Sequence: entry.Sequence, ActorOrdinal: f.Ordinal}, Fact: f})
	case "responded":
		found := -1
		for n, old := range s.Pending {
			if old.Fact.ProposalID == f.ProposalID {
				v := old.Fact
				if v.FromPlayerID != f.FromPlayerID || v.ToPlayerID != f.ToPlayerID || v.Term != f.Term || v.AdvanceID != f.AdvanceID || v.CreatedTurn != f.CreatedTurn {
					return fmt.Errorf("substituted ordinary diplomatic response")
				}
				found = n
				break
			}
		}
		if found < 0 || s.ResponseCount == math.MaxUint64 {
			return fmt.Errorf("unbound/exhausted diplomatic response")
		}
		s.Pending = append(s.Pending[:found], s.Pending[found+1:]...)
		if len(s.Pending) == 0 {
			s.Pending = nil
		}
		s.ResponseCount++
		copy := f
		s.LastResponse = &copy
		// Fixed source per-term latest negotiation slot, not a lifetime event log.
		replaced := false
		for n, last := range peer.LastNegotiations {
			if last.Term == f.Term && last.FromPlayerID == f.FromPlayerID && last.ToPlayerID == f.ToPlayerID {
				peer.LastNegotiations[n] = DiplomaticNegotiationSummary{Term: f.Term, Turn: f.Turn, FromPlayerID: f.FromPlayerID, ToPlayerID: f.ToPlayerID, Response: f}
				replaced = true
				break
			}
		}
		if !replaced {
			peer.LastNegotiations = append(peer.LastNegotiations, DiplomaticNegotiationSummary{Term: f.Term, Turn: f.Turn, FromPlayerID: f.FromPlayerID, ToPlayerID: f.ToPlayerID, Response: f})
		}
		if f.Accept {
			switch f.Term {
			case "trade":
				peer.Trade = true
			case "peace":
				wasAtWar := peer.History.WarActive
				peer.History.WarActive = false
				peer.History.PeaceActive = true
				if wasAtWar {
					end := int64(f.Turn)
					peer.History.WarEnd = &end
				}
			case "offer-stop-research", "request-stop-research":
				researcher := f.FromPlayerID
				if f.Term == "request-stop-research" {
					researcher = f.ToPlayerID
				}
				promise := &DiplomaticPromiseSummary{AdvanceID: f.AdvanceID, Start: f.Turn}
				if researcher == s.Identity.PlayerID {
					peer.OwnStop = promise
				} else {
					peer.OtherStop = promise
				}
			}
		}
		peer.History.WarActive = f.Evidence.War
		peer.History.PeaceActive = f.Evidence.Peace
		peer.Trade = f.Evidence.Trade

	case "stop-ended":
		promise := peer.OtherStop
		if f.FromPlayerID == s.Identity.PlayerID {
			promise = peer.OwnStop
		}
		if promise == nil || promise.AdvanceID != f.AdvanceID || promise.Start != f.CreatedTurn || promise.End != nil {
			return fmt.Errorf("unbound/repeated stop end")
		}
		end := f.Turn
		promise.End = &end
	}
	return nil
}

// ReplayPersistentDiplomacy consumes at most one source page. Real year markers
// mark attributes due; the CURRENT Selection-boundary proof executes that phase. It retains no lifetime fact list. A saved slice cursor
// may have unknown parent remainder; only positively advertised remainders are
// required to reappear, unlike an invented partial-parent exhaustion proof.
func ReplayPersistentDiplomacy(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram, m PersistentDiplomacy, page DiplomaticHistoryPage) (PersistentDiplomacy, error) {
	if p == nil {
		return PersistentDiplomacy{}, fmt.Errorf("persistent history requires actual pinned program")
	}
	return replayPersistentDiplomacy(ctx, in, p, m, page)
}
func replayPersistentDiplomacy(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram, m PersistentDiplomacy, page DiplomaticHistoryPage) (PersistentDiplomacy, error) {
	if err := validatePersistentDiplomaticInput(ctx, in, p); err != nil {
		return PersistentDiplomacy{}, err
	}
	s := m.Snapshot()
	if s.NeedsStrategy || s.Identity != in.Identity() || s.Revision > in.Projection.Revision || page.Schema != DiplomaticHistoryPageVersion2 || page.GameID != in.GameID || page.PlayerID != s.Identity.PlayerID || page.RulesHash != in.RulesHash || page.CatalogHash != in.CatalogHash || page.From != s.Cursor || page.ThroughSequence > in.EventSequence || page.ThroughSequence < s.Cursor.Sequence || s.Draining && page.ThroughSequence != s.Frontier || !s.Draining && page.ThroughSequence != in.EventSequence || len(page.Diplomacy) > 128 || len(m.draft) >= 16 {
		return PersistentDiplomacy{}, fmt.Errorf("invalid diplomatic page/phase/binding")
	}
	if s.RemainderKnown && (len(page.Diplomacy) == 0 || page.Diplomacy[0].Sequence != s.Cursor.Sequence) {
		return PersistentDiplomacy{}, fmt.Errorf("missing known diplomatic parent remainder")
	}
	if compareDiplomaticCursor(page.Next, page.From) < 0 || page.Next.Sequence > page.ThroughSequence || page.Next.ActorOrdinal < -1 || page.Complete != (page.Next == (DiplomaticHistoryCursor{Sequence: page.ThroughSequence, ActorOrdinal: -1})) {
		return PersistentDiplomacy{}, fmt.Errorf("invalid diplomacy continuation")
	}
	consumed := 0
	for n, e := range page.Diplomacy {
		if err := ctx.Err(); err != nil {
			return PersistentDiplomacy{}, err
		}
		cursor := DiplomaticHistoryCursor{Sequence: e.Sequence, ActorOrdinal: e.Observation.Ordinal}
		if e.Sequence < 1 || e.Revision < 1 || e.Revision > in.Projection.Revision || e.Observation.Turn > in.Projection.Turn || e.Observation.Ordinal < 0 || compareDiplomaticCursor(cursor, s.Cursor) <= 0 || compareDiplomaticCursor(cursor, page.Next) > 0 || s.Cursor.Sequence == e.Sequence && s.Cursor.ActorOrdinal >= 0 && (e.Observation.Ordinal != s.Cursor.ActorOrdinal+1 || e.Revision != s.ParentRevision) || s.Cursor.Sequence != e.Sequence && e.Observation.Ordinal != 0 || e.Revision < s.ParentRevision {
			return PersistentDiplomacy{}, fmt.Errorf("gapped/rebound diplomatic event chronology")
		}
		if err := applyPersistentDiplomaticFact(ctx, p, &s, e); err != nil {
			return PersistentDiplomacy{}, err
		}
		s.Cursor = cursor
		s.ParentRevision = e.Revision
		consumed = n + 1
		if s.NeedsStrategy {
			break
		}
	}
	s.Frontier = page.ThroughSequence
	s.Revision = in.Projection.Revision
	if consumed == len(page.Diplomacy) && !s.NeedsStrategy {
		s.Cursor = page.Next
		s.Draining = !page.Complete
		s.RemainderKnown = page.Next.ActorOrdinal >= 0
	} else {
		s.Draining = true
		s.RemainderKnown = consumed < len(page.Diplomacy) && page.Diplomacy[consumed].Sequence == s.Cursor.Sequence
	}
	result := PersistentDiplomacy{state: s, draft: append([]persistentDiplomaticTransition(nil), m.draft...)}
	copied := page
	copied.Diplomacy = append([]DiplomaticHistoryEntry(nil), page.Diplomacy...)
	for n := range copied.Diplomacy {
		raw, _ := json.Marshal(copied.Diplomacy[n].Observation)
		_ = json.Unmarshal(raw, &copied.Diplomacy[n].Observation)
	}
	result.draft = append(result.draft, persistentDiplomaticTransition{Page: &copied})
	return result, nil
}
func sourceDiplomaticProposalID(kind string) string {
	switch kind {
	case "peace":
		return "PROPOSAL_TREATY_PEACE"
	case "trade":
		return "PROPOSAL_TREATY_TRADE_PACT"
	case "offer-stop-research":
		return "PROPOSAL_OFFER_STOP_RESEARCH"
	case "request-stop-research":
		return "PROPOSAL_REQUEST_STOP_RESEARCH"
	}
	return ""
}
func persistentProposalElement(p *rules.OriginalAIProgram, peer PersistentDiplomaticPeer, kind string) (rules.RetailRawField, bool, error) {
	policy, err := p.Diplomacy(peer.DiplomacyState)
	if err != nil {
		return rules.RetailRawField{}, false, err
	}
	id := sourceDiplomaticProposalID(kind)
	for _, e := range policy.Elements("ProposalElement") {
		if strings.EqualFold(e.FirstValue("Proposal"), id) {
			return e, true, nil
		}
	}
	return rules.RetailRawField{}, false, nil
}
