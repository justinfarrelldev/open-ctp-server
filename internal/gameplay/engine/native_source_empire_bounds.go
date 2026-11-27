package engine

import (
	"context"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const nativeSourceEmpireBoundsVersion = "ctp2-source-public-rect-empire-bounds-v1"

// Actual world MapAnalysis memory, indexed by original source slot, NOT a
// reconstructed current-roster envelope or a dynamic foreigner-extent proof.
// Known invalid/empty at actual pre-unit birth differs from old absent history.
// Public-coordinate geometry follows the documented AI021 correction, not a
// claim that the server RECT grid equals raw native skew MapPoint storage.
type NativeSourceEmpireBoundsState struct {
	Version string                         `json:"version"`
	Slots   []NativeSourceEmpireBoundsSlot `json:"slots"`
}
type NativeSourceEmpireBoundsSlot struct {
	Known  bool                          `json:"known"`
	Bounds retail.EmpireBoundsCheckpoint `json:"bounds"`
}

func (p *NativeSourceEmpireBoundsState) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceEmpireBoundsState
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeSourceEmpireBoundsState(next)
	return nil
}
func (p *NativeSourceEmpireBoundsSlot) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceEmpireBoundsSlot
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeSourceEmpireBoundsSlot(next)
	return nil
}
func cloneNativeSourceEmpireBounds(p *NativeSourceEmpireBoundsState) *NativeSourceEmpireBoundsState {
	if p == nil {
		return nil
	}
	next := *p
	next.Slots = append([]NativeSourceEmpireBoundsSlot{}, p.Slots...)
	return &next
}
func newNativeSourceEmpireBounds() *NativeSourceEmpireBoundsState {
	var empty *retail.EmpireBounds
	p := &NativeSourceEmpireBoundsState{Version: nativeSourceEmpireBoundsVersion, Slots: make([]NativeSourceEmpireBoundsSlot, rules.OriginalMaxPlayers)}
	for i := range p.Slots {
		p.Slots[i] = NativeSourceEmpireBoundsSlot{Known: true, Bounds: empty.Checkpoint()}
	}
	return p
}
func validateNativeSourceEmpireBounds(s State, r *rules.RuntimeRules) error {
	if s.NativeSourceTurn == nil || s.NativeSourceTurn.EmpireBounds == nil {
		return nil
	}
	p := s.NativeSourceTurn.EmpireBounds
	if r == nil || r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || p.Version != nativeSourceEmpireBoundsVersion || len(p.Slots) != rules.OriginalMaxPlayers {
		return fmt.Errorf("invalid source world empire-bounds memory")
	}
	for _, slot := range p.Slots {
		if _, err := retail.RestoreEmpireBounds(slot.Bounds); err != nil {
			return err
		}
		if slot.Bounds.Initialized {
			if s.Topology == nil {
				return ErrNativeSourceFrameUnavailable
			}
			if err := s.Topology.Validate(); err != nil {
				return err
			}
			expected := retail.AnalysisGridConfig{Width: s.Topology.Width, Height: s.Topology.Height, Resolution: 1, WrapX: s.Topology.WrapX(), WrapY: s.Topology.WrapY()}
			if slot.Bounds.Grid != expected {
				return fmt.Errorf("source historical bounds rebound to another public geometry")
			}
		}
	}
	return nil
}

// OwnNativeSourceEmpireBounds never exposes another source slot or reconstructs
// old extents. Numeric checkpoint data does NOT authorize any target callback.
func OwnNativeSourceEmpireBounds(s State, actor string) (retail.EmpireBoundsCheckpoint, bool, error) {
	return ownNativeSourceEmpireBounds(s, actor, nil)
}

func ownNativeSourceEmpireBounds(s State, actor string, producer *schedulerProducerFrontier) (retail.EmpireBoundsCheckpoint, bool, error) {
	var zero retail.EmpireBoundsCheckpoint
	if s.NativeSourcePreflight {
		return zero, false, ErrNativeSourceFrameUnavailable
	}
	r, err := readOnlyRuntimeForState(s)
	if err != nil {
		return zero, false, err
	}
	if err := producer.validateTurn(s, r); err != nil {
		return zero, false, err
	}
	return readAdmittedEmpireBounds(s, actor, r)
}

// The scheduler PRIMARY already admitted the turn and its callback. Validate
// this bounded numeric history, not the whole event queue once per goal. No
// work, callback permission, or other player's slot escapes through this read.
func readAdmittedEmpireBounds(s State, actor string, r *rules.RuntimeRules) (retail.EmpireBoundsCheckpoint, bool, error) {
	var zero retail.EmpireBoundsCheckpoint
	if s.NativeSourcePreflight {
		return zero, false, ErrNativeSourceFrameUnavailable
	}
	if err := validateNativeSourceEmpireBounds(s, r); err != nil {
		return zero, false, err
	}
	p, known := playerByIDValue(s, actor)
	if !known || p.NativeIndex == nil || *p.NativeIndex < 0 || *p.NativeIndex >= rules.OriginalMaxPlayers {
		return zero, false, ErrNativeSourceFrameUnavailable
	}
	if s.NativeSourceTurn == nil || s.NativeSourceTurn.EmpireBounds == nil {
		return zero, false, nil
	}
	slot := s.NativeSourceTurn.EmpireBounds.Slots[*p.NativeIndex]
	if !slot.Known {
		return zero, false, nil
	}
	return slot.Bounds, true, nil
}

// Numeric data for neighboring non-writing goal evaluations. The loop drops
// the value before any invalid-goal removal. Borrowed polls always reopen
// the complete public read; no callback or scheduler permission is cached.
type goalBoundsRead struct {
	bounds        retail.EmpireBoundsCheckpoint
	known, loaded bool
}

func (r *goalBoundsRead) own(s *nativeSourceResolutionSession) (retail.EmpireBoundsCheckpoint, bool, error) {
	if s.ctx != context.Background() {
		return OwnNativeSourceEmpireBounds(*s.state, s.actor)
	}
	if !r.loaded {
		var producer *schedulerProducerFrontier
		if a := s.callbackDispatchAdmission(); a != nil {
			producer = a.producer
		}
		b, k, err := ownNativeSourceEmpireBounds(*s.state, s.actor, producer)
		if err != nil {
			return b, k, err
		}
		r.bounds, r.known, r.loaded = b, k, true
	}
	return r.bounds, r.known, nil
}

// MapAnalysis::Update initializes an invalid rectangle from the FIRST actual
// own army in source array order. Once valid it is not replaced by later army
// positions. This leaf writes numeric history only; its actual Map caller owns
// callback progression, and old absent/unknown history is never reconstructed.
func updateNativeSourceArmyBounds(s *State, actor string, r *rules.RuntimeRules) error {
	if s == nil || s.NativeSourceTurn == nil || s.NativeSourceTurn.EmpireBounds == nil {
		return nil
	}
	if err := validateNativeSourceEmpireBounds(*s, r); err != nil {
		return err
	}
	player, known := playerByIDValue(*s, actor)
	if !known || player.NativeIndex == nil || *player.NativeIndex < 0 || *player.NativeIndex >= rules.OriginalMaxPlayers {
		return ErrNativeSourceFrameUnavailable
	}
	slot := s.NativeSourceTurn.EmpireBounds.Slots[*player.NativeIndex]
	if !slot.Known || slot.Bounds.Initialized {
		return nil
	}
	armies, err := SourceActorArmyRoster(*s, actor)
	if err != nil {
		return err
	}
	if len(armies) == 0 {
		return nil
	}
	army, exists := armyByID(s, armies[0])
	if !exists || army.OwnerID != actor || len(army.UnitIDs) == 0 {
		return ErrNativeArmyRosterUnknown
	}
	unit, exists := unitByID(*s, army.UnitIDs[0])
	if !exists || unit.OwnerID != actor {
		return ErrNativeArmyRosterUnknown
	}
	position, err := sourceArmyPosition(*s, *unit, army)
	if err != nil {
		return err
	}
	tile, exists := tileByID(*s, position)
	if !exists || s.Topology == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if err := s.Topology.Validate(); err != nil {
		return err
	}
	config := retail.AnalysisGridConfig{Width: s.Topology.Width, Height: s.Topology.Height, Resolution: 1, WrapX: s.Topology.WrapX(), WrapY: s.Topology.WrapY()}
	bounds, err := retail.NewEmpireBounds(config, tile.X, tile.Y, 2)
	if err != nil {
		return err
	}
	next := cloneNativeSourceTurn(s.NativeSourceTurn)
	next.EmpireBounds.Slots[*player.NativeIndex].Bounds = bounds.Checkpoint()
	s.NativeSourceTurn = next
	return nil
}

// Called BEFORE AI-only observer filtering from the real shared city writer.
// Source city size radius rounds UP to even before rectangle union. AI020
// keeps the real city center; AI021 supplies checked public RECT geometry.
// Authorized acquisition/growth history extends bounds; loss never shrinks it.
// Old absent/partial memory cannot be repaired by a current city snapshot.
func recordNativeSourceCityBounds(s *State, kind string, city City) {
	if s == nil || s.NativeSourceTurn == nil || s.NativeSourceTurn.EmpireBounds == nil || kind == AICityLost {
		return
	}
	switch kind {
	case AICityCreated, AICityCaptured, AICityPopulationChanged:
	default:
		return
	}
	p, known := playerByIDValue(*s, city.OwnerID)
	if !known || p.NativeIndex == nil || *p.NativeIndex < 0 || *p.NativeIndex >= len(s.NativeSourceTurn.EmpireBounds.Slots) {
		noteNativePhysicalMutation(s, ErrNativeSourceFrameUnavailable)
		return
	}
	slot := s.NativeSourceTurn.EmpireBounds.Slots[*p.NativeIndex]
	if !slot.Known {
		return
	}
	r, err := runtimeRulesForState(*s)
	if err != nil {
		noteNativePhysicalMutation(s, err)
		return
	}
	if err := validateNativeSourceEmpireBounds(*s, r); err != nil {
		noteNativePhysicalMutation(s, err)
		return
	}
	next := cloneNativeSourceTurn(s.NativeSourceTurn)
	row := &next.EmpireBounds.Slots[*p.NativeIndex]
	tile, found := tileByID(*s, city.TileID)
	if !found || s.Topology == nil || r.NativeEconomy == nil || len(r.NativeEconomy.Sizes) == 0 || city.Population < 0 {
		row.Known = false
		s.NativeSourceTurn = next
		return
	}
	if err := s.Topology.Validate(); err != nil {
		noteNativePhysicalMutation(s, err)
		return
	}
	radius := r.NativeEconomy.Sizes[nativeSizeIndex(r.NativeEconomy, city.Population)].IntRadius
	if radius%2 != 0 {
		radius++
	}
	config := retail.AnalysisGridConfig{Width: s.Topology.Width, Height: s.Topology.Height, Resolution: 1, WrapX: s.Topology.WrapX(), WrapY: s.Topology.WrapY()}
	addition, err := retail.NewEmpireBounds(config, tile.X, tile.Y, int64(radius))
	if err != nil {
		noteNativePhysicalMutation(s, err)
		return
	}
	previous, err := retail.RestoreEmpireBounds(row.Bounds)
	if err != nil {
		noteNativePhysicalMutation(s, err)
		return
	}
	if previous != nil {
		addition, err = previous.Union(addition)
		if err != nil {
			noteNativePhysicalMutation(s, err)
			return
		}
	}
	row.Bounds = addition.Checkpoint()
	s.NativeSourceTurn = next
}
