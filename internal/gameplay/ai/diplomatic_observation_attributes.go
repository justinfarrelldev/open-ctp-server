package ai

import (
	"context"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"sort"
	"strings"
)

const diplomaticAttributesPhaseVersion = "ctp2-source-before-next-strategy-attributes-v1"
const diplomaticIncursionQuoteVersion = "ctp2-current-observer-incursions-v1"

type DiplomaticAttributesFrame struct {
	Turn     int   `json:"turn"`
	Revision int64 `json:"revision"`
	Sequence int64 `json:"sequence"`
}
type DiplomaticIncursionQuote struct {
	Version      string             `json:"version"`
	Identity     ControllerIdentity `json:"identity"`
	Revision     int64              `json:"revision"`
	Turn         int                `json:"turn"`
	Positives    []string           `json:"positives"`
	Unknown      []string           `json:"unknown"`
	UnknownOwner bool               `json:"unknown_owner"`
}

// Produce CURRENT source attributes from the same authorized owner projection.
// Only wanted positions/types are indexed; no canonical foreign army/cargo
// census or fresh values for stale/unknown cells are consulted.
func observeDiplomaticIncursions(ctx context.Context, in ControllerInput, peers []PersistentDiplomaticPeer) (DiplomaticIncursionQuote, error) {
	result := DiplomaticIncursionQuote{Version: diplomaticIncursionQuoteVersion, Identity: in.Identity(), Revision: in.Projection.Revision, Turn: in.Projection.Turn, Positives: []string{}, Unknown: []string{}}
	contacts := map[string]bool{}
	for _, peer := range peers {
		if peer.Contact && !peer.History.WarActive && !peer.NativePacts.excludesIncursion() {
			contacts[peer.PlayerID] = true
		}
	}
	wanted := map[string]bool{}
	types := map[string]bool{}
	for _, unit := range in.Projection.Units {
		if unit.OwnerID != in.Identity().PlayerID && contacts[unit.OwnerID] {
			wanted[unit.TileID] = true
			types[strings.ToLower(unit.TypeID)] = true
		}
	}
	type tileOwner struct {
		owner   *string
		current bool
	}
	tiles := map[string]tileOwner{}
	for _, tile := range in.Projection.Tiles {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		if wanted[tile.ID] {
			if _, dup := tiles[tile.ID]; dup {
				return result, fmt.Errorf("duplicate current incursion cell")
			}
			tiles[tile.ID] = tileOwner{owner: tile.OwnerID, current: !tile.Stale && tile.Observed == in.Projection.Turn}
		}
	}
	definitions := map[string]rules.RuntimeUnitDefinition{}
	if in.Projection.Rules != nil {
		for _, unit := range in.Projection.Rules.Units {
			key := strings.ToLower(unit.ID)
			if types[key] {
				if _, dup := definitions[key]; dup {
					return result, fmt.Errorf("duplicate public incursion type")
				}
				definitions[key] = unit
			}
		}
	}
	positive, unknown := map[string]bool{}, map[string]bool{}
	for _, unit := range in.Projection.Units {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		if unit.OwnerID == in.Identity().PlayerID {
			continue
		}
		if unit.OwnerID == "" {
			result.UnknownOwner = true
			continue
		}
		if !contacts[unit.OwnerID] {
			continue
		}
		cell, present := tiles[unit.TileID]
		if !present || !cell.current || cell.owner == nil {
			unknown[unit.OwnerID] = true
			continue
		}
		if *cell.owner != in.Identity().PlayerID {
			continue
		}
		definition, present := definitions[strings.ToLower(unit.TypeID)]
		if !present || definition.OriginalClass == nil || definition.OriginalClass.Version != rules.OriginalUnitClassVersion {
			unknown[unit.OwnerID] = true
			continue
		}
		class := definition.OriginalClass
		if definition.Attack > 0 || definition.ZOC || class.CanCaptureCity || class.CanBombard {
			positive[unit.OwnerID] = true
			continue
		}
		// Capacity is NOT current cargo. A pinned zero maximum proves no cargo;
		// positive capacity leaves the independent cargo-threat predicate unknown.
		if definition.Mobility == nil || definition.Mobility.Version != rules.OriginalUnitMobilityVersion || definition.TransportCapacity != 0 {
			unknown[unit.OwnerID] = true
		}
	}
	for owner := range positive {
		result.Positives = append(result.Positives, owner)
	}
	for owner := range unknown {
		if !positive[owner] {
			result.Unknown = append(result.Unknown, owner)
		}
	}
	sort.Strings(result.Positives)
	sort.Strings(result.Unknown)
	return result, nil
}

// Opaque source phase proof. The owner early-cadence producer calls this only
// after reaching Selection yield with no pending body. It is not a public
// supplied-facts API and grants no mechanics permission or global RNG access.
type DiplomaticAttributesBoundary struct {
	identity           ControllerIdentity
	turn               int
	revision, sequence int64
	version            string
	workSequence       uint64
	workHash           string
	quote              DiplomaticIncursionQuote
}

func newDiplomaticAttributesBoundary(in ControllerInput) *DiplomaticAttributesBoundary {
	b := &DiplomaticAttributesBoundary{identity: in.Identity(), turn: in.Projection.Turn, revision: in.Projection.Revision, sequence: in.EventSequence, version: diplomaticAttributesPhaseVersion}
	if in.Work != nil {
		b.workSequence = in.Work.Sequence
		b.workHash = in.Work.ContentHash
	}
	return b
}
func AdvanceDiplomaticAttributesAndRegard(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram, m PersistentDiplomacy, b *DiplomaticAttributesBoundary) (PersistentDiplomacy, error) {
	if p == nil || m.state.Version != PersistentDiplomacyVersion {
		return PersistentDiplomacy{}, fmt.Errorf("V2 attributes require pinned source")
	}
	return advancePersistentDiplomaticAttributes(ctx, in, p, m, b)
}
func advancePersistentDiplomaticAttributes(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram, m PersistentDiplomacy, b *DiplomaticAttributesBoundary) (PersistentDiplomacy, error) {
	if err := validatePersistentDiplomaticInput(ctx, in, p); err != nil {
		return PersistentDiplomacy{}, err
	}
	return advanceDiplomaticCoreAttributes(ctx, in, p, m, b)
}
func advanceDiplomaticCoreAttributes(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram, m PersistentDiplomacy, b *DiplomaticAttributesBoundary, nativeSource ...NativeDiplomaticCallbackSource) (PersistentDiplomacy, error) {
	sequence := uint64(0)
	hash := ""
	if in.Work != nil {
		sequence = in.Work.Sequence
		hash = in.Work.ContentHash
	}
	if b == nil || b.identity != in.Identity() || b.turn != in.Projection.Turn || b.revision != in.Projection.Revision || b.sequence != in.EventSequence || b.version != diplomaticAttributesPhaseVersion || b.workSequence != sequence || b.workHash != hash {
		return PersistentDiplomacy{}, fmt.Errorf("stale/foreign attributes phase proof")
	}
	s := m.Snapshot()
	if !s.AttributesPending || s.NeedsStrategy || s.Turn != in.Projection.Turn || s.Draining || s.Cursor != (DiplomaticHistoryCursor{Sequence: in.EventSequence, ActorOrdinal: -1}) {
		return PersistentDiplomacy{}, fmt.Errorf("attributes require all current owner history before Selection")
	}
	copy := *b
	var err error
	if p != nil {
		copy.quote, err = observeDiplomaticIncursions(ctx, in, s.Peers)
		if err != nil {
			return PersistentDiplomacy{}, err
		}
	}
	if err := validateDiplomaticIncursionQuote(in, s, copy.quote); err != nil {
		return PersistentDiplomacy{}, err
	}
	if err := advanceDiplomaticAttributesAndRegard(ctx, p, &s, s.Turn, copy.quote, nativeSource...); err != nil {
		return PersistentDiplomacy{}, err
	}
	s.AttributesFrame = &DiplomaticAttributesFrame{Turn: in.Projection.Turn, Revision: in.Projection.Revision, Sequence: in.EventSequence}
	result := PersistentDiplomacy{state: s, draft: append([]persistentDiplomaticTransition(nil), m.draft...)}
	result.draft = append(result.draft, persistentDiplomaticTransition{Attributes: &copy})
	return result, nil
}
func validateDiplomaticIncursionQuote(in ControllerInput, s PersistentDiplomaticState, q DiplomaticIncursionQuote) error {
	if q.Version != diplomaticIncursionQuoteVersion || q.Identity != in.Identity() || q.Turn != in.Projection.Turn || q.Revision != in.Projection.Revision || q.Positives == nil || q.Unknown == nil || len(q.Positives)+len(q.Unknown) > 31 {
		return fmt.Errorf("unbound incursion observation")
	}
	contacts := map[string]bool{}
	for _, peer := range s.Peers {
		if peer.Contact && !peer.History.WarActive && !peer.NativePacts.excludesIncursion() {
			contacts[peer.PlayerID] = true
		}
	}
	seen := map[string]bool{}
	for _, list := range [][]string{q.Positives, q.Unknown} {
		for _, id := range list {
			if !contacts[id] || seen[id] {
				return fmt.Errorf("foreign/duplicate incursion observation")
			}
			seen[id] = true
		}
	}
	return nil
}
