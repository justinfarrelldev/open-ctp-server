package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const NativeDiplomacyVersion = "ctp2-source-observer-diplomacy-v3"

type NativeDiplomaticDirectionMemory struct {
	OwnActiveThreats []engine.DiplomaticThreatState `json:"own_active_threats,omitempty"`
	OwnThreats       []engine.DiplomaticThreatSlot  `json:"own_threats,omitempty"`
	FromPlayerID     string                         `json:"from_player_id"`
	ToPlayerID       string                         `json:"to_player_id"`
	Generation       uint64                         `json:"generation"`
	Latest           engine.DiplomaticNegotiation   `json:"latest"`
	Birth            DiplomaticHistoryCursor        `json:"birth"`
}
type NativeDiplomaticState struct {
	HasLaunchedNukes bool                                         `json:"has_launched_nukes,omitempty"`
	Callbacks        NativeDiplomaticCallbackSource               `json:"callbacks"`
	FollowThrough    []NativeDiplomaticFollowThroughMemory        `json:"follow_through"`
	Genesis          engine.OwnNativeDiplomaticGenesisObservation `json:"genesis"`
	Core             PersistentDiplomaticState                    `json:"core"`
	Directions       []NativeDiplomaticDirectionMemory            `json:"directions"`
	Pacts            []engine.DiplomaticPact                      `json:"pacts"`
}
type nativeDiplomaticDelta struct {
	Page       *DiplomaticHistoryPage     `json:"page"`
	Attributes *diplomaticAttributeRecord `json:"attributes"`
	Finish     *diplomaticFinishRecord    `json:"finish"`
}
type NativeDiplomacy struct {
	state NativeDiplomaticState
	draft []nativeDiplomaticDelta
}

func (m NativeDiplomacy) Snapshot() NativeDiplomaticState {
	raw, _ := json.Marshal(m.state)
	var owned NativeDiplomaticState
	_ = json.Unmarshal(raw, &owned)
	return owned
}
func validateNativeDiplomaticInput(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram) error {
	if err := validateDiplomaticCoreInput(ctx, in, p, engine.AIDiplomaticObservationVersion3); err != nil {
		return err
	}
	if _, err := actualNativeDiplomaticIdentityHash(in, in.Projection.OwnNativeIdentity); err != nil {
		return err
	}
	native := in.Projection.Diplomacy.NativeProtocol
	if native == nil || native.Version != rules.OriginalDiplomaticCommandsVersion || native.PlayerID != in.Identity().PlayerID || native.GameID != in.GameID || native.RulesHash != in.RulesHash || native.CatalogHash != in.CatalogHash || native.Revision != in.Projection.Revision || native.Turn != in.Projection.Turn {
		return fmt.Errorf("native public message observation rebound")
	}
	return nil

}
func NewNativeDiplomacy(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram) (NativeDiplomacy, error) {
	if p == nil {
		return NativeDiplomacy{}, fmt.Errorf("native constructor requires pinned program")
	}
	if err := validateNativeDiplomaticInput(ctx, in, p); err != nil {
		return NativeDiplomacy{}, err
	}
	root, err := controllerWorkRoot(ctx, in)
	if err != nil {
		return NativeDiplomacy{}, err
	}
	if _, exists := root[nativeDiplomaticWorkKey]; exists {
		return NativeDiplomacy{}, fmt.Errorf("native runtime cannot replace existing birth")
	}
	prepared, err := PrepareNativeDiplomaticSourceGenesis(ctx, in, p)
	if err != nil {
		return NativeDiplomacy{}, err
	}
	callbacks, err := compileNativeDiplomaticCallbacks(ctx, p)
	if err != nil {
		return NativeDiplomacy{}, err
	}
	core := prepared.Snapshot()
	core.Version = NativeDiplomacyVersion
	return NativeDiplomacy{state: NativeDiplomaticState{Callbacks: callbacks, Genesis: prepared.Birth(), Core: core, Directions: []NativeDiplomaticDirectionMemory{}, Pacts: []engine.DiplomaticPact{}, FollowThrough: []NativeDiplomaticFollowThroughMemory{}}}, nil

}
func nativeMemoryDirection(s *NativeDiplomaticState, from, to string) *NativeDiplomaticDirectionMemory {
	for n := range s.Directions {
		if s.Directions[n].FromPlayerID == from && s.Directions[n].ToPlayerID == to {
			return &s.Directions[n]
		}
	}
	return nil
}
func applyNativeNegotiationFact(ctx context.Context, s *NativeDiplomaticState, entry DiplomaticHistoryEntry) error {
	f := entry.Observation
	e := f.Native.Negotiation
	d := nativeMemoryDirection(s, f.FromPlayerID, f.ToPlayerID)
	if e.Stage == "awaiting-receiver" {
		expected := uint64(1)
		if d != nil {
			if d.Generation == math.MaxUint64 {
				return fmt.Errorf("native direction exhausted")
			}
			expected = d.Generation + 1
		}
		if e.Generation != expected {
			return fmt.Errorf("native proposal skipped/reused direction generation")
		}
		value := NativeDiplomaticDirectionMemory{FromPlayerID: f.FromPlayerID, ToPlayerID: f.ToPlayerID, Generation: e.Generation, Birth: DiplomaticHistoryCursor{Sequence: entry.Sequence, ActorOrdinal: f.Ordinal}}
		if d == nil {
			s.Directions = append(s.Directions, value)
			d = &s.Directions[len(s.Directions)-1]
		} else {
			value.OwnActiveThreats = d.OwnActiveThreats
			value.OwnThreats = d.OwnThreats
			for k := range value.OwnThreats {
				if old := value.OwnThreats[k].Latest; old != nil && old.Status == "pending" {
					round := f.Turn
					old.EndedTurn = &round
					old.Status = "superseded"
				}
			}
			*d = value
		}
	} else {
		if d == nil || d.Generation != e.Generation {
			return fmt.Errorf("native response borrowed missing/another generation")
		}
		old := d.Latest.Proposal
		if old.ID != f.ProposalID || old.FromPlayerID != f.FromPlayerID || old.ToPlayerID != f.ToPlayerID || old.CreatedTurn != f.CreatedTurn || old.Kind != f.Term || old.AdvanceID != f.AdvanceID || !reflect.DeepEqual(old.FirstTerm(), e.First) || !reflect.DeepEqual(old.InitialSecond, e.InitialSecond) {
			return fmt.Errorf("native response changed original birth/parties/FIRST")
		}
		valid := false
		switch e.Stage {
		case "awaiting-sender":
			valid = d.Latest.Stage == "awaiting-receiver"
		case "receiver-rejected":
			valid = d.Latest.Stage == "awaiting-receiver"
		case "sender-rejected":
			valid = d.Latest.Stage == "awaiting-sender" || d.Latest.Stage == "receiver-rejected"
		case "accepted":
			valid = d.Latest.Stage == "awaiting-receiver" || d.Latest.Stage == "awaiting-sender"
		case "threat-pending":
			valid = d.Latest.Stage == "receiver-rejected" || d.Latest.Stage == "awaiting-sender"
		case "threat-accepted", "threat-rejected":
			valid = d.Latest.Stage == "threat-pending" && old.Threat != nil && reflect.DeepEqual(old.Threat, e.Threat)
		}
		if !valid {
			return fmt.Errorf("native response crossed terminal/other stage")
		}
		if e.Stage == "accepted" || e.Stage == "sender-rejected" {
			var oldSecond *engine.DiplomaticTerm
			if old.Counter != nil {
				oldSecond = &old.Counter.Second
			}
			if !reflect.DeepEqual(oldSecond, e.Second) {
				return fmt.Errorf("native response substituted SECOND")
			}
		}
	}
	proposal := engine.DiplomaticProposal{ID: f.ProposalID, FromPlayerID: f.FromPlayerID, ToPlayerID: f.ToPlayerID, Kind: f.Term, AdvanceID: f.AdvanceID, CreatedTurn: f.CreatedTurn, ProtocolGeneration: e.Generation, Threat: e.Threat, Argument: e.First.Clone().Argument}
	if e.InitialSecond != nil {
		second := e.InitialSecond.Clone()
		proposal.InitialSecond = &second
	}
	if e.Second != nil {
		proposal.Counter = &engine.DiplomaticCounter{Second: e.Second.Clone(), CreatedTurn: *e.CounterCreatedTurn}
	}
	n := engine.DiplomaticNegotiation{Proposal: proposal, Stage: e.Stage, ResolvedTurn: e.ResolvedTurn}
	if e.ResolvedTurn != nil || e.Stage == "receiver-rejected" {
		value := f.Accept
		n.ResponseAccept = &value
		n.ResponsePlayerID = e.ActorPlayerID
	}
	d.Latest = n
	if f.FromPlayerID == s.Core.Identity.PlayerID {
		if err := foldNativeOwnThreatMessage(d, f); err != nil {
			return err
		}
	}
	id := f.FromPlayerID
	if id == s.Core.Identity.PlayerID {
		id = f.ToPlayerID
	}
	peer, err := persistentPeer(&s.Core, id)
	if err != nil {
		return err
	}
	peer.Contact = true
	if e.Stage != "awaiting-receiver" && e.Stage != "threat-pending" {
		if s.Core.ResponseCount == math.MaxUint64 {
			return fmt.Errorf("native response counter exhausted")
		}
		s.Core.ResponseCount++
		copy := f
		s.Core.LastResponse = &copy
	}
	// Actual sender-local AddRejection and receiver-local ExecuteThreat use our
	// OWN current coefficients. Agreement results using counterpart-private
	// coefficients remain the separate AI-061 exclusion, not a missing callback.
	if err := applyNativeOwnNegotiationCallback(ctx, s, peer, f); err != nil {
		return err
	}
	if err := applyNativeResearchStopReceipts(peer, s.Core.Identity.PlayerID, f); err != nil {
		return err
	}
	return replaceNativePairPacts(s, f, e.Pacts)
}

func applyNativeResearchStopReceipts(peer *PersistentDiplomaticPeer, actor string, f engine.AIDiplomaticObservation) error {
	e := f.Native.Negotiation
	for _, term := range e.Enacted {
		if term.Kind != "offer-stop-research" && term.Kind != "request-stop-research" {
			continue
		}
		researcher := f.FromPlayerID
		if term.Kind == "request-stop-research" {
			researcher = f.ToPlayerID
		}
		promise := &DiplomaticPromiseSummary{AdvanceID: term.AdvanceID, Start: f.Turn}
		if researcher == actor {
			peer.OwnStop = promise
		} else {
			peer.OtherStop = promise
		}
	}
	seen := map[string]bool{}
	for _, stop := range e.ResearchStops {
		promise := peer.OtherStop
		if stop.ResearcherID == actor {
			promise = peer.OwnStop
		}
		if seen[stop.ResearcherID] || promise == nil || promise.AdvanceID != stop.AdvanceID || promise.Start != stop.StartedTurn || !reflect.DeepEqual(promise.End, stop.EndedTurn) {
			return fmt.Errorf("native research promise receipt disagrees with actual accepted chronology")
		}
		seen[stop.ResearcherID] = true
	}
	if (peer.OwnStop != nil) != seen[actor] || (peer.OtherStop != nil) != seen[peer.PlayerID] {
		return fmt.Errorf("native research promise receipt lost actual directional slot")
	}
	return nil
}

func replaceNativePairPacts(s *NativeDiplomaticState, f engine.AIDiplomaticObservation, pacts []engine.DiplomaticPact) error {
	a, b := f.FromPlayerID, f.ToPlayerID
	if b < a {
		a, b = b, a
	}
	kept := make([]engine.DiplomaticPact, 0, len(s.Pacts)+len(pacts))
	for _, p := range s.Pacts {
		if p.A != a || p.B != b {
			kept = append(kept, p)
		}
	}
	s.Pacts = kept
	for _, p := range pacts {
		s.Pacts = append(s.Pacts, p.Clone())
	}
	id := f.FromPlayerID
	if id == s.Core.Identity.PlayerID {
		id = f.ToPlayerID
	}
	peer, err := persistentPeer(&s.Core, id)
	if err != nil {
		return err
	}
	peer.Trade = false
	facts := nativePactFacts(pacts, s.Core.Identity.PlayerID, peer.PlayerID)
	peer.NativePacts = &facts
	peer.History.PeaceActive = false
	for _, p := range pacts {
		if p.EndedTurn != nil {
			continue
		}
		if p.Kind == "trade" {
			peer.Trade = true
		}
		if p.Kind == "peace" {
			peer.History.PeaceActive = true
		}
	}
	return nil
}
func ReplayNativeDiplomacy(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram, m NativeDiplomacy, page DiplomaticHistoryPage) (NativeDiplomacy, error) {
	if p == nil {
		return NativeDiplomacy{}, fmt.Errorf("native replay requires pinned source")
	}
	if err := validateNativeDiplomaticInput(ctx, in, p); err != nil {
		return NativeDiplomacy{}, err
	}
	return replayNativeDiplomacy(ctx, in, p, m, page)
}
func replayNativeDiplomacy(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram, m NativeDiplomacy, page DiplomaticHistoryPage) (NativeDiplomacy, error) {
	if err := validateDiplomaticCoreStateInput(ctx, in, p, m.state.Core.Version); err != nil {
		return NativeDiplomacy{}, err
	}
	s := m.Snapshot()
	core := &s.Core
	if core.NeedsStrategy || core.Identity != in.Identity() || core.Revision > in.Projection.Revision || page.Schema != NativeDiplomaticHistoryPageVersion || page.GameID != in.GameID || page.PlayerID != core.Identity.PlayerID || page.RulesHash != in.RulesHash || page.CatalogHash != in.CatalogHash || page.From != core.Cursor || page.ThroughSequence > in.EventSequence || page.ThroughSequence < core.Cursor.Sequence || core.Draining && page.ThroughSequence != core.Frontier || !core.Draining && page.ThroughSequence != in.EventSequence || len(page.Diplomacy) > 128 || len(m.draft) >= 16 {
		return NativeDiplomacy{}, fmt.Errorf("native page source phase/pins/cursor binding mismatch")
	}
	if core.RemainderKnown && (len(page.Diplomacy) == 0 || page.Diplomacy[0].Sequence != core.Cursor.Sequence) {
		return NativeDiplomacy{}, fmt.Errorf("missing known native parent remainder")
	}
	if compareDiplomaticCursor(page.Next, page.From) < 0 || page.Next.Sequence > page.ThroughSequence || page.Next.ActorOrdinal < -1 || page.Complete != (page.Next == (DiplomaticHistoryCursor{Sequence: page.ThroughSequence, ActorOrdinal: -1})) {
		return NativeDiplomacy{}, fmt.Errorf("invalid native continuation")
	}

	for _, entry := range page.Diplomacy {
		if err := ctx.Err(); err != nil {
			return NativeDiplomacy{}, err
		}
		f := entry.Observation
		cursor := DiplomaticHistoryCursor{Sequence: entry.Sequence, ActorOrdinal: f.Ordinal}
		if entry.Sequence < 1 || entry.Revision < 1 || entry.Revision > in.Projection.Revision || f.Turn > in.Projection.Turn || f.Ordinal < 0 || compareDiplomaticCursor(cursor, core.Cursor) <= 0 || compareDiplomaticCursor(cursor, page.Next) > 0 || core.Cursor.Sequence == entry.Sequence && core.Cursor.ActorOrdinal >= 0 && (f.Ordinal != core.Cursor.ActorOrdinal+1 || entry.Revision != core.ParentRevision) || core.Cursor.Sequence != entry.Sequence && f.Ordinal != 0 || entry.Revision < core.ParentRevision {
			return NativeDiplomacy{}, fmt.Errorf("gapped/rebound native event chronology")
		}

		if err := engine.ValidateInitialCompoundEvidenceCapability(f, in.Projection.Rules.NativeInitialCompoundVersion); err != nil {
			return NativeDiplomacy{}, err
		}
		if err := engine.ValidateAIDiplomaticObservationV3(f, core.Identity.PlayerID, in.Projection.Turn); err != nil {
			return NativeDiplomacy{}, err
		}
		if f.Kind == "native-protocol" {
			if f.Turn != core.Turn || core.NeedsStrategy {
				return NativeDiplomacy{}, fmt.Errorf("native fact crossed unprocessed source phase")
			}
			if f.Native.Negotiation != nil {
				if err := applyNativeNegotiationFact(ctx, &s, entry); err != nil {
					return NativeDiplomacy{}, err
				}
			} else if f.Native.NuclearOutcome != nil || f.Native.NuclearLaunch != nil {
				if err := foldNativeNuclearJournal(&s, f); err != nil {
					return NativeDiplomacy{}, err
				}
			} else if f.Native.FollowThrough != nil {
				if err := foldNativeOwnFollowThrough(&s, f); err != nil {
					return NativeDiplomacy{}, err
				}
			} else {
				if err := replaceNativePairPacts(&s, f, f.Native.Embargo.Pacts); err != nil {
					return NativeDiplomacy{}, err
				}
				id := f.FromPlayerID
				if id == core.Identity.PlayerID {
					id = f.ToPlayerID
				}
				peer, err := persistentPeer(core, id)
				if err != nil {
					return NativeDiplomacy{}, err
				}
				if f.Native.Embargo.Embargo {
					peer.RegardComplete = false
					peer.TrustComplete = false
				}
			}
		} else {
			common := entry
			if f.Kind == "war" || f.Kind == "peace" {
				common.Observation.Evidence = nil
			}
			if err := applyDiplomaticCoreFact(ctx, p, core, common); err != nil {
				return NativeDiplomacy{}, err
			}
			if f.Kind == "war" || f.Kind == "peace" {
				if f.Kind == "war" {
					endNativeMemoryPactsForWar(&s, f.FromPlayerID, f.ToPlayerID, f.Turn)
				}
				id := f.FromPlayerID
				if id == core.Identity.PlayerID {
					id = f.ToPlayerID
				}
				peer, err := persistentPeer(core, id)
				if err != nil {
					return NativeDiplomacy{}, err
				}
				facts := nativePactFacts(s.Pacts, core.Identity.PlayerID, id)
				peer.NativePacts = &facts
				peer.Trade = f.Evidence.Trade
				peer.History.PeaceActive = f.Evidence.Peace
			}
		}
		core.ParentRevision = entry.Revision
		core.Cursor = cursor
	}
	core.Cursor = page.Next
	core.Frontier = page.ThroughSequence
	core.Draining = !page.Complete
	core.RemainderKnown = page.Next.ActorOrdinal >= 0
	core.Revision = in.Projection.Revision

	draft := append([]nativeDiplomaticDelta{}, m.draft...)
	copy := page
	draft = append(draft, nativeDiplomaticDelta{Page: &copy})
	return NativeDiplomacy{state: s, draft: draft}, nil
}

func validateDiplomaticCoreStateInput(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram, version string) error {
	switch version {
	case PersistentDiplomacyVersion:
		return validatePersistentDiplomaticInput(ctx, in, p)
	case NativeDiplomacyVersion:
		return validateDiplomaticCoreInput(ctx, in, p, engine.AIDiplomaticObservationVersion3)
	default:
		return fmt.Errorf("unsupported diplomatic core profile")
	}
}
func AdvanceNativeDiplomaticAttributesAndRegard(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram, m NativeDiplomacy, b *DiplomaticAttributesBoundary) (NativeDiplomacy, error) {
	if p == nil {
		return NativeDiplomacy{}, fmt.Errorf("native attributes require pinned source")
	}
	if err := validateNativeDiplomaticInput(ctx, in, p); err != nil {
		return NativeDiplomacy{}, err
	}
	return advanceNativeDiplomaticAttributes(ctx, in, p, m, b)
}
func advanceNativeDiplomaticAttributes(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram, m NativeDiplomacy, b *DiplomaticAttributesBoundary) (NativeDiplomacy, error) {
	s := m.Snapshot()
	core, err := advanceDiplomaticCoreAttributes(ctx, in, p, PersistentDiplomacy{state: s.Core}, b, s.Callbacks)
	if err != nil {
		return NativeDiplomacy{}, err
	}
	s.Core = core.state
	draft := append([]nativeDiplomaticDelta{}, m.draft...)
	draft = append(draft, nativeDiplomaticDelta{Attributes: attributeRecord(core.draft[len(core.draft)-1].Attributes)})
	return NativeDiplomacy{state: s, draft: draft}, nil
}
func FinishNativeDiplomaticTurn(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram, m NativeDiplomacy, b *DiplomaticStrategyBoundary) (NativeDiplomacy, error) {
	if p == nil {
		return NativeDiplomacy{}, fmt.Errorf("native finish requires pinned source")
	}
	if err := validateNativeDiplomaticInput(ctx, in, p); err != nil {
		return NativeDiplomacy{}, err
	}
	return finishNativeDiplomaticTurn(ctx, in, p, m, b)
}
func finishNativeDiplomaticTurn(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram, m NativeDiplomacy, b *DiplomaticStrategyBoundary) (NativeDiplomacy, error) {
	s := m.Snapshot()
	core, err := finishDiplomaticCoreTurn(ctx, in, p, PersistentDiplomacy{state: s.Core}, b)
	if err != nil {
		return NativeDiplomacy{}, err
	}
	s.Core = core.state
	draft := append([]nativeDiplomaticDelta{}, m.draft...)
	draft = append(draft, nativeDiplomaticDelta{Finish: finishRecord(core.draft[len(core.draft)-1].Boundary)})
	return NativeDiplomacy{state: s, draft: draft}, nil
}

func actualNativeDiplomaticIdentityHash(in ControllerInput, identity *engine.NativePlayerIdentity) (string, error) {
	birth := in.Projection.OwnDiplomaticGenesis
	if identity == nil || birth == nil || birth.Version != engine.NativeDiplomaticGenesisVersion || identity.PlayerID != in.Identity().PlayerID || identity.GameID != in.GameID || identity.RulesHash != in.RulesHash || identity.CatalogHash != in.CatalogHash || identity.PersonalityID != birth.PersonalityID || identity.CreatedTurn != birth.BirthTurn || identity.CreatedTurn < 1 || identity.CreatedTurn > in.Projection.Turn || birth.PlayerID != identity.PlayerID || birth.GameID != identity.GameID || birth.RulesHash != in.RulesHash || birth.CatalogHash != in.CatalogHash {
		return "", fmt.Errorf("native actual canonical birth unavailable")
	}
	hash, err := engine.NativePlayerIdentityHash(*identity)
	if err != nil {
		return "", err
	}
	if hash != birth.NativeIdentityHash {
		return "", fmt.Errorf("native actual birth identity changed")
	}
	return hash, nil
}
