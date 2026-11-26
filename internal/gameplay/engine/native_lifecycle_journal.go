package engine

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"sort"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Optional fresh observation journal. Neither these counters nor the immutable
// initial cohort are physical authority or reusable Unit/City lifetime tokens.
const NativeLifecycleJournalVersion = "ctp2-source-own-lifecycle-journal-v1"

type NativeLifecycleCursor struct {
	Baseline     NativeObserverLifecycleBaseline `json:"baseline"`
	LastMutation uint64                          `json:"last_mutation"`
}
type NativeLifecycleJournalState struct {
	Version     string                  `json:"version"`
	RulesHash   string                  `json:"rules_hash"`
	CatalogHash string                  `json:"catalog_hash"`
	Actors      []NativeLifecycleCursor `json:"actors"`
}
type NativeLifecycleObservation struct {
	Trader             *NativeTraderObservation `json:"trader,omitempty"`
	Ordinal            int                      `json:"ordinal"`
	Turn               int                      `json:"turn"`
	PlayerID           string                   `json:"player_id"`
	NativeIdentityHash string                   `json:"native_identity_hash"`
	Mutation           uint64                   `json:"mutation"`
	Kind               string                   `json:"kind"`
	OwnBefore          []AIPhysicalUnitFact     `json:"own_before"`
	OwnAfter           []AIPhysicalUnitFact     `json:"own_after"`
	ArmiesBefore       []AIPhysicalArmyFact     `json:"armies_before"`
	ArmiesAfter        []AIPhysicalArmyFact     `json:"armies_after"`
}

func (c *NativeLifecycleCursor) UnmarshalJSON(raw []byte) error {
	var v NativeLifecycleCursor
	if err := decodePhysicalOrderObject(raw, map[string]any{"baseline": &v.Baseline, "last_mutation": &v.LastMutation}); err != nil {
		return err
	}
	*c = v
	return nil
}
func (p *NativeLifecycleJournalState) UnmarshalJSON(raw []byte) error {
	var v NativeLifecycleJournalState
	if err := decodePhysicalOrderObject(raw, map[string]any{"version": &v.Version, "rules_hash": &v.RulesHash, "catalog_hash": &v.CatalogHash, "actors": &v.Actors}); err != nil {
		return err
	}
	*p = v
	return nil
}
func cloneNativeLifecycleCursor(c NativeLifecycleCursor) NativeLifecycleCursor {
	c.Baseline = cloneNativeObserverBaseline(c.Baseline)
	return c
}
func cloneNativeLifecycleJournal(p *NativeLifecycleJournalState) *NativeLifecycleJournalState {
	if p == nil {
		return nil
	}
	out := *p
	out.Actors = append([]NativeLifecycleCursor{}, p.Actors...)
	for i := range out.Actors {
		out.Actors[i] = cloneNativeLifecycleCursor(out.Actors[i])
	}
	return &out
}
func cloneNativeLifecycleObservations(facts []NativeLifecycleObservation) []NativeLifecycleObservation {
	if facts == nil {
		return nil
	}
	out := append([]NativeLifecycleObservation{}, facts...)
	for i := range out {
		out[i].Trader = cloneNativeTraderObservation(facts[i].Trader)
		out[i].OwnBefore = cloneAIPhysicalUnits(facts[i].OwnBefore)
		out[i].OwnAfter = cloneAIPhysicalUnits(facts[i].OwnAfter)
		out[i].ArmiesBefore = cloneAIPhysicalArmies(facts[i].ArmiesBefore)
		out[i].ArmiesAfter = cloneAIPhysicalArmies(facts[i].ArmiesAfter)
	}
	return out
}
func nativeLifecycleActor(p *NativeLifecycleJournalState, actor string) *NativeLifecycleCursor {
	if p == nil {
		return nil
	}
	i := sort.Search(len(p.Actors), func(i int) bool { return p.Actors[i].Baseline.PlayerID >= actor })
	if i < len(p.Actors) && p.Actors[i].Baseline.PlayerID == actor {
		return &p.Actors[i]
	}
	return nil
}

// Call once AFTER actual initial unit/army appends at that actor's actual birth.
// It deliberately cannot opt an old baseline-v1 snapshot into continuing history.
func InitializeNativeLifecycleJournal(state *State, actor string) error {
	if state == nil {
		return ErrNativePhysicalOrderUnknown
	}
	if err := physicalBirthAtCurrent(*state, actor); err != nil {
		return err
	}
	if nativeLifecycleActor(state.NativeLifecycleJournal, actor) != nil {
		return fmt.Errorf("native lifecycle journal already initialized")
	}
	// Reuse the same real constructor proof without modifying baseline-v1 state.
	candidate := *state
	candidate.NativeObserverLifecycle = nil
	if err := InitializeNativeObserverLifecycle(&candidate, actor); err != nil {
		return err
	}
	baseline, err := OwnNativeObserverLifecycleBaseline(candidate, actor)
	if err != nil || baseline == nil {
		return fmt.Errorf("actual lifecycle baseline unavailable: %v", err)
	}
	candidate.NativeLifecycleJournal = cloneNativeLifecycleJournal(state.NativeLifecycleJournal)
	if candidate.NativeLifecycleJournal == nil {
		candidate.NativeLifecycleJournal = &NativeLifecycleJournalState{Version: NativeLifecycleJournalVersion, RulesHash: state.Rules.ContentHash, CatalogHash: state.AIControl.CatalogHash, Actors: []NativeLifecycleCursor{}}
	}
	candidate.NativeLifecycleJournal.Actors = append(candidate.NativeLifecycleJournal.Actors, NativeLifecycleCursor{Baseline: *baseline})
	sort.Slice(candidate.NativeLifecycleJournal.Actors, func(i, j int) bool {
		return candidate.NativeLifecycleJournal.Actors[i].Baseline.PlayerID < candidate.NativeLifecycleJournal.Actors[j].Baseline.PlayerID
	})
	if err := validateNativeLifecycleJournal(candidate); err != nil {
		return err
	}
	state.NativeLifecycleJournal = candidate.NativeLifecycleJournal
	return nil
}
func validateNativeLifecycleJournal(state State) error {
	return validateNativeLifecycleJournalPrepared(state, nil)
}

func validateNativeLifecycleJournalPrepared(state State, prepared *stateValidationRules) error {
	p := state.NativeLifecycleJournal
	if p == nil {
		return nil
	}
	if p.Version != NativeLifecycleJournalVersion || state.AIControl == nil || p.RulesHash != state.Rules.ContentHash || p.CatalogHash != state.AIControl.CatalogHash || p.Actors == nil || len(p.Actors) > len(state.Players) {
		return fmt.Errorf("invalid native lifecycle journal header")
	}
	// Initial cohorts remain history after death or transfer, never current-roster
	// equality. The original baseline validator binds actual participant genesis.
	baseline := &NativeObserverLifecycleState{Version: NativeObserverLifecycleVersion, RulesHash: p.RulesHash, CatalogHash: p.CatalogHash, Baselines: []NativeObserverLifecycleBaseline{}}
	for _, actor := range p.Actors {
		baseline.Baselines = append(baseline.Baselines, actor.Baseline)
	}
	candidate := state
	candidate.NativeObserverLifecycle = baseline
	return validateNativeObserverLifecyclePrepared(candidate, prepared)
}
func OwnNativeLifecycleCursor(state State, actor string) (*NativeLifecycleCursor, error) {
	if err := validateNativeLifecycleJournal(state); err != nil {
		return nil, err
	}
	c := nativeLifecycleActor(state.NativeLifecycleJournal, actor)
	if c == nil {
		return nil, nil
	}
	out := cloneNativeLifecycleCursor(*c)
	return &out, nil
}
func (i *Inspector) OwnNativeLifecycleCursor(actor string) (*NativeLifecycleCursor, error) {
	if i == nil {
		return nil, nil
	}
	return OwnNativeLifecycleCursor(i.state, actor)
}
func ValidateNativeLifecycleObservation(f NativeLifecycleObservation, actor string, turn int) error {
	if f.Ordinal < 0 || f.Turn < 1 || f.Turn > turn || !physicalBodyToken(actor) || f.PlayerID != actor || !aiHashValid(f.NativeIdentityHash) || f.Mutation == 0 || f.OwnBefore == nil || f.OwnAfter == nil || f.ArmiesBefore == nil || f.ArmiesAfter == nil || len(f.OwnBefore) > 1 || len(f.OwnAfter) > 1 || len(f.ArmiesBefore) > 1 || len(f.ArmiesAfter) > 1 {
		return fmt.Errorf("invalid native own lifecycle fact")
	}
	if f.Trader != nil {
		if len(f.OwnBefore) != 0 || len(f.OwnAfter) != 0 || len(f.ArmiesBefore) != 0 || len(f.ArmiesAfter) != 0 {
			return fmt.Errorf("source trader fact masquerades as spatial army")
		}
		return validateNativeTraderObservation(f.Trader, f.Kind)
	}
	before, after := len(f.OwnBefore), len(f.OwnAfter)
	switch f.Kind {
	case "unit-created", "unit-acquired":
		if before != 0 || after != 1 {
			return fmt.Errorf("invalid lifecycle arrival")
		}
	case "unit-removed", "unit-lost":
		if before != 1 || after != 0 {
			return fmt.Errorf("invalid lifecycle departure")
		}
	case "unit-changed", "unit-grouped":
		if before != 1 || after != 1 || f.OwnBefore[0].UnitID != f.OwnAfter[0].UnitID || reflect.DeepEqual(f.OwnBefore[0], f.OwnAfter[0]) {
			return fmt.Errorf("invalid lifecycle mutation")
		}
	default:
		return fmt.Errorf("unknown native lifecycle kind")
	}
	for _, units := range [][]AIPhysicalUnitFact{f.OwnBefore, f.OwnAfter} {
		for _, u := range units {
			for _, id := range []string{u.TypeID, u.TileID, u.ArmyID, u.TransportID} {
				if id != "" && !physicalBodyToken(id) {
					return fmt.Errorf("invalid/unbounded lifecycle own reference")
				}
			}
			if !u.InSpace && u.TransportID == "" && u.TileID == "" {
				return fmt.Errorf("native lifecycle unit placement unavailable")
			}
			if !physicalBodyToken(u.UnitID) || u.Health < 0 || u.Movement < 0 || u.InSpace && (u.TileID != "" || u.TransportID != "") || u.TransportID != "" && u.TileID != "" {
				return fmt.Errorf("invalid lifecycle own unit")
			}
			if err := validateUnitActionState(u.ActionState); err != nil {
				return err
			}
		}
	}
	for _, armies := range [][]AIPhysicalArmyFact{f.ArmiesBefore, f.ArmiesAfter} {
		for _, a := range armies {
			if !physicalBodyToken(a.ArmyID) || a.MemberOrderVersion != rules.OriginalArmyMemberOrderVersion || len(a.UnitIDs) == 0 || len(a.UnitIDs) > maxArmySize {
				return fmt.Errorf("invalid lifecycle own army")
			}
			seen := map[string]bool{}
			for _, id := range a.UnitIDs {
				if !physicalBodyToken(id) || seen[id] {
					return fmt.Errorf("invalid lifecycle ordered members")
				}
				seen[id] = true
			}
		}
	}
	raw, err := json.Marshal(f)
	if err != nil || len(raw) > MaxAIPhysicalBodyBytes {
		return fmt.Errorf("lifecycle fact exceeds byte bound")
	}
	return nil
}

// Called only inside actual shared mutation paths. Foreign ownership is never
// copied: a transfer emits distinct own loss/arrival records to each observer.
func recordNativeLifecycle(state *State, actor, kind string, before, after *Unit, armiesBefore, armiesAfter []AIPhysicalArmyFact) error {
	c := nativeLifecycleActor(state.NativeLifecycleJournal, actor)
	if c == nil {
		return nil
	}
	if c.LastMutation == math.MaxUint64 {
		return fmt.Errorf("native lifecycle mutation counter exhausted")
	}
	f := NativeLifecycleObservation{Turn: state.Phase.Turn, PlayerID: actor, NativeIdentityHash: c.Baseline.NativeIdentityHash, Mutation: c.LastMutation + 1, Kind: kind, OwnBefore: []AIPhysicalUnitFact{}, OwnAfter: []AIPhysicalUnitFact{}, ArmiesBefore: []AIPhysicalArmyFact{}, ArmiesAfter: []AIPhysicalArmyFact{}}
	if before != nil {
		f.OwnBefore = append(f.OwnBefore, physicalUnitFact(*before))
	}
	if after != nil {
		f.OwnAfter = append(f.OwnAfter, physicalUnitFact(*after))
	}
	if armiesBefore != nil {
		f.ArmiesBefore = cloneAIPhysicalArmies(armiesBefore)
	}
	if armiesAfter != nil {
		f.ArmiesAfter = cloneAIPhysicalArmies(armiesAfter)
	}
	if err := ValidateNativeLifecycleObservation(f, actor, state.Phase.Turn); err != nil {
		return err
	}
	if state.AIObservationTrace == nil {
		state.AIObservationTrace = &aiObservationTrace{}
	}
	f.Ordinal = len(state.AIObservationTrace.lifecycle)
	state.AIObservationTrace.lifecycle = append(state.AIObservationTrace.lifecycle, f)
	c.LastMutation = f.Mutation
	return nil
}
func nativeLifecycleGroupBefore(state *State, unit Unit) []AIPhysicalArmyFact {
	if nativeLifecycleActor(state.NativeLifecycleJournal, unit.OwnerID) == nil {
		return nil
	}
	return physicalArmyFacts(state, unit.OwnerID, map[string]bool{unit.ID: true})
}
func recordNativeLifecycleGroup(state *State, before Unit, armiesBefore []AIPhysicalArmyFact) error {
	if nativeLifecycleActor(state.NativeLifecycleJournal, before.OwnerID) == nil {
		return nil
	}
	// Central removal already recorded the departing unit before detaching its
	// army membership. That bookkeeping is not a second living-unit mutation.
	if state.NativePhysicalOrder != nil {
		n, known := physicalActorRow(state.NativePhysicalOrder, before.OwnerID)
		if !known || !containsString(state.NativePhysicalOrder.Actors[n].UnitIDs, before.ID) {
			return nil
		}
	}
	after, known := unitByID(*state, before.ID)
	if !known {
		return fmt.Errorf("grouped actual unit absent")
	}
	if before.ArmyID == after.ArmyID {
		return nil
	}
	if err := invalidateNativePhysicalQueue(state, before, after); err != nil {
		return err
	}
	return recordNativeLifecycle(state, after.OwnerID, "unit-grouped", &before, after, armiesBefore, physicalArmyFacts(state, after.OwnerID, map[string]bool{after.ID: true}))
}
func recordNativeLifecycleChange(state *State, before, after Unit) error {
	if before.OwnerID != after.OwnerID {
		if err := recordNativeLifecycle(state, before.OwnerID, "unit-lost", &before, nil, nil, nil); err != nil {
			return err
		}
		return recordNativeLifecycle(state, after.OwnerID, "unit-acquired", nil, &after, nil, nil)
	}
	if before.TypeID == after.TypeID && before.TileID == after.TileID && before.ArmyID == after.ArmyID && before.TransportID == after.TransportID && before.InSpace == after.InSpace {
		return nil
	}
	return recordNativeLifecycle(state, after.OwnerID, "unit-changed", &before, &after, nil, nil)
}
