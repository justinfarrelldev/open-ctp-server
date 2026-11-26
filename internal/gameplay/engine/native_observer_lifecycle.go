package engine

import (
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"sort"
)

// This version certifies the actual initial owned cohort ONLY. It does not
// assert a completed produced/lost/group callback journal or current existence.
const NativeObserverLifecycleVersion = "ctp2-source-own-lifecycle-baseline-v1"

type NativeObserverLifecycleBaseline struct {
	PlayerID           string   `json:"player_id"`
	NativeIdentityHash string   `json:"native_identity_hash"`
	BirthTurn          int      `json:"birth_turn"`
	BirthRevision      int64    `json:"birth_revision"`
	BirthSequence      int64    `json:"birth_sequence"`
	UnitIDs            []string `json:"unit_ids"`
	Armies             []Army   `json:"armies"`
}
type NativeObserverLifecycleState struct {
	Version     string                            `json:"version"`
	RulesHash   string                            `json:"rules_hash"`
	CatalogHash string                            `json:"catalog_hash"`
	Baselines   []NativeObserverLifecycleBaseline `json:"baselines"`
}

func (x *NativeObserverLifecycleBaseline) UnmarshalJSON(raw []byte) error {
	var v NativeObserverLifecycleBaseline
	if err := decodePhysicalOrderObject(raw, map[string]any{"player_id": &v.PlayerID, "native_identity_hash": &v.NativeIdentityHash, "birth_turn": &v.BirthTurn, "birth_revision": &v.BirthRevision, "birth_sequence": &v.BirthSequence, "unit_ids": &v.UnitIDs, "armies": &v.Armies}); err != nil {
		return err
	}
	*x = v
	return nil
}
func (x *NativeObserverLifecycleState) UnmarshalJSON(raw []byte) error {
	var v NativeObserverLifecycleState
	if err := decodePhysicalOrderObject(raw, map[string]any{"version": &v.Version, "rules_hash": &v.RulesHash, "catalog_hash": &v.CatalogHash, "baselines": &v.Baselines}); err != nil {
		return err
	}
	*x = v
	return nil
}
func cloneNativeObserverBaseline(b NativeObserverLifecycleBaseline) NativeObserverLifecycleBaseline {
	b.UnitIDs = append([]string{}, b.UnitIDs...)
	b.Armies = append([]Army{}, b.Armies...)
	for n := range b.Armies {
		b.Armies[n].UnitIDs = append([]string{}, b.Armies[n].UnitIDs...)
	}
	return b
}
func cloneNativeObserverLifecycle(p *NativeObserverLifecycleState) *NativeObserverLifecycleState {
	if p == nil {
		return nil
	}
	copy := *p
	copy.Baselines = append([]NativeObserverLifecycleBaseline{}, p.Baselines...)
	for n := range copy.Baselines {
		copy.Baselines[n] = cloneNativeObserverBaseline(copy.Baselines[n])
	}
	return &copy
}

// Actual constructor/late-actor boundary ONLY: after real append callbacks and
// before canonical army sorting/events. Reads canonical physical actor order,
// never treats a later snapshot/AI-private roster as physics or a past birth.
func InitializeNativeObserverLifecycle(state *State, actor string) error {
	if state == nil {
		return ErrNativePhysicalOrderUnknown
	}
	if err := physicalBirthAtCurrent(*state, actor); err != nil {
		return err
	}
	reader, err := PrepareSourcePhysicalRosters(*state)
	if err != nil {
		return err
	}
	ids, err := reader.Actor(actor)
	if err != nil {
		return err
	}
	if state.NativeObserverLifecycle != nil {
		for _, baseline := range state.NativeObserverLifecycle.Baselines {
			if baseline.PlayerID == actor {
				return fmt.Errorf("native initial lifecycle cohort already recorded")
			}
		}
	}
	birth, err := OwnNativeDiplomaticGenesis(*state, actor)
	if err != nil {
		return err
	}
	baseline := NativeObserverLifecycleBaseline{PlayerID: actor, NativeIdentityHash: birth.NativeIdentityHash, BirthTurn: birth.BirthTurn, BirthRevision: birth.BirthRevision, BirthSequence: birth.BirthSequence, UnitIDs: ids, Armies: []Army{}}
	for _, army := range state.Armies {
		if army.OwnerID == actor {
			copy := army
			copy.UnitIDs = append([]string{}, army.UnitIDs...)
			baseline.Armies = append(baseline.Armies, copy)
		}
	}
	candidate := *state
	candidate.NativeObserverLifecycle = cloneNativeObserverLifecycle(state.NativeObserverLifecycle)
	if candidate.NativeObserverLifecycle == nil {
		candidate.NativeObserverLifecycle = &NativeObserverLifecycleState{Version: NativeObserverLifecycleVersion, RulesHash: state.Rules.ContentHash, CatalogHash: state.AIControl.CatalogHash, Baselines: []NativeObserverLifecycleBaseline{}}
	}
	candidate.NativeObserverLifecycle.Baselines = append(candidate.NativeObserverLifecycle.Baselines, baseline)
	sort.Slice(candidate.NativeObserverLifecycle.Baselines, func(i, j int) bool {
		return candidate.NativeObserverLifecycle.Baselines[i].PlayerID < candidate.NativeObserverLifecycle.Baselines[j].PlayerID
	})
	if err := validateNativeObserverLifecycle(candidate); err != nil {
		return err
	}
	state.NativeObserverLifecycle = candidate.NativeObserverLifecycle
	return nil
}
func validateNativeObserverLifecycle(state State) error {
	return validateNativeObserverLifecyclePrepared(state, nil)
}

func validateNativeObserverLifecyclePrepared(state State, prepared *stateValidationRules) error {
	p := state.NativeObserverLifecycle
	if p == nil {
		return nil
	}
	if p.Version != NativeObserverLifecycleVersion || state.AIControl == nil || p.RulesHash != state.Rules.ContentHash || p.CatalogHash != state.AIControl.CatalogHash || p.Baselines == nil || len(p.Baselines) > len(state.Players) || state.NativePhysicalOrder == nil {
		return fmt.Errorf("invalid native initial lifecycle header")
	}
	rt, err := validationRuntime(state, prepared, false)
	if err != nil {
		return err
	}
	last := ""
	for _, b := range p.Baselines {
		if !physicalBodyToken(b.PlayerID) || b.PlayerID <= last || b.UnitIDs == nil || b.Armies == nil {
			return fmt.Errorf("invalid initial lifecycle cohort")
		}
		last = b.PlayerID
		birth, err := nativeDiplomaticGenesisFor(state, b.PlayerID, rt)
		if err != nil || birth == nil || birth.NativeIdentityHash != b.NativeIdentityHash || birth.BirthTurn != b.BirthTurn || birth.BirthRevision != b.BirthRevision || birth.BirthSequence != b.BirthSequence {
			return fmt.Errorf("initial lifecycle lacks exact actual participant birth")
		}
		units := map[string]bool{}
		members := map[string]bool{}
		armies := map[string]bool{}
		for _, id := range b.UnitIDs {
			if !physicalBodyToken(id) || units[id] {
				return fmt.Errorf("invalid initial lifecycle unit cohort")
			}
			units[id] = true
		}
		for _, army := range b.Armies {
			if !physicalBodyToken(army.ID) || army.OwnerID != b.PlayerID || armies[army.ID] || army.MemberOrderVersion != rules.OriginalArmyMemberOrderVersion || army.UnitIDs == nil || len(army.UnitIDs) == 0 || len(army.UnitIDs) > maxArmySize {
				return fmt.Errorf("invalid initial lifecycle army cohort")
			}
			armies[army.ID] = true
			for _, id := range army.UnitIDs {
				if !units[id] || members[id] {
					return fmt.Errorf("initial lifecycle army borrowed unit")
				}
				members[id] = true
			}
		}
	}
	return nil
}
func OwnNativeObserverLifecycleBaseline(state State, actor string) (*NativeObserverLifecycleBaseline, error) {
	if err := validateNativeObserverLifecycle(state); err != nil {
		return nil, err
	}
	if state.NativeObserverLifecycle == nil {
		return nil, nil
	}
	for _, b := range state.NativeObserverLifecycle.Baselines {
		if b.PlayerID == actor {
			copy := cloneNativeObserverBaseline(b)
			return &copy, nil
		}
	}
	return nil, nil
}
