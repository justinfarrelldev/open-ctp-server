package engine

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sort"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// This is a server-side opaque instance allocator, not the original binary
// pool's bit layout and never callback admission. Genuine birth initializes it;
// a missing old allocator cannot be reconstructed from current overlays.
type NativeTerrainWorkPool struct {
	Version    string `json:"version"`
	OwnerID    string `json:"owner_id"`
	RulesHash  string `json:"rules_hash"`
	NextSerial uint64 `json:"next_serial"`
}

// Captured pending-object fields. Remaining lives solely on TileOverlay.
// Pending stays true until ImprovementComplete, even when AddTurn reaches zero.
// Completed physical installations retain identity, not pending work authority.
type NativeTerrainWorkState struct {
	Version        string `json:"version"`
	Serial         uint64 `json:"serial"`
	MaterialCost   int32  `json:"material_cost"`
	Started        bool   `json:"started"`
	Pending        bool   `json:"pending"`
	AddTurnSerial  uint64 `json:"add_turn_serial,omitempty"`
	CompleteSerial uint64 `json:"complete_serial,omitempty"`
}

func (p *NativeTerrainWorkPool) UnmarshalJSON(raw []byte) error {
	type plain NativeTerrainWorkPool
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	if next.Version != rules.NativeTerrainWorkVersion || next.NextSerial == 0 || next.OwnerID == "" || next.RulesHash == "" {
		return fmt.Errorf("invalid native terrain work pool")
	}
	*p = NativeTerrainWorkPool(next)
	return nil
}
func (p *NativeTerrainWorkState) UnmarshalJSON(raw []byte) error {
	type plain NativeTerrainWorkState
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	if next.Version != rules.NativeTerrainWorkVersion || next.Serial == 0 || next.MaterialCost < 0 {
		return fmt.Errorf("invalid native terrain work object")
	}
	*p = NativeTerrainWorkState(next)
	return nil
}
func nativeTerrainWorkEnabled(r *rules.RuntimeRules) bool {
	return r != nil && r.NativeTerrainWorkVersion == rules.NativeTerrainWorkVersion
}

func nativeTerrainWorkID(actor string, serial uint64) string {
	return fmt.Sprintf("native-improvement:%s:%d", actor, serial)
}

// Prepare before any physical movement/PW mutation; publish only with the real
// creation. A deleted object never rewinds this logical instance allocator.
func prepareNativeTerrainWorkCreation(state State, actor string, cost int, r *rules.RuntimeRules) (string, *NativeTerrainWorkState, *NativeTerrainWorkPool, error) {
	if !nativeTerrainWorkEnabled(r) {
		return "", nil, nil, nil
	}
	n := nationForID(&state, nationForPlayer(state, actor))
	if n == nil || n.NativeEconomy == nil || n.NativeEconomy.TerrainWork == nil {
		return "", nil, nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	if err := validateNativeTerrainWork(state, *n); err != nil {
		return "", nil, nil, err
	}
	p := *n.NativeEconomy.TerrainWork
	if p.NextSerial == math.MaxUint64 || cost < 0 || cost > math.MaxInt32 {
		return "", nil, nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	id := nativeTerrainWorkID(actor, p.NextSerial)
	for _, o := range state.Overlays {
		if o.ID == id {
			return "", nil, nil, fmt.Errorf("native improvement instance identity collision")
		}
	}
	work := &NativeTerrainWorkState{Version: rules.NativeTerrainWorkVersion, Serial: p.NextSerial, MaterialCost: int32(cost), Started: true, Pending: true}
	p.NextSerial++
	return id, work, &p, nil
}

// Remove the Cell pool handle while the actual work instance is still alive.
// Old ordinary work never wrote this handle; do not synthesize it on removal.
func unlinkRemovedNativeTerrainWork(trial *State, r *rules.RuntimeRules, removed []TileOverlay) error {
	if !nativeTerrainWorkEnabled(r) || r.NativeCellObjectsVersion != rules.NativeCellObjectsVersion {
		return nil
	}
	var cells *nativeCellObjectsContext
	for _, overlay := range removed {
		if overlay.NativeWork == nil || !overlay.NativeWork.Pending {
			continue
		}
		tile, known := tileByID(*trial, overlay.TileID)
		object := NativeCellObject{Kind: NativeCellObjectTerrainImprovement, ID: overlay.ID}
		if !known || tile.NativeCellObjects == nil || !slices.Contains(tile.NativeCellObjects.Objects, object) {
			continue
		}
		if cells == nil {
			trial.Tiles = slices.Clone(trial.Tiles)
			var err error
			cells, err = prepareNativeCellObjects(trial, r)
			if err != nil {
				return err
			}
		}
		if err := cells.mutatePoolObject(context.Background(), tile.ID, object.Kind, object.ID, false); err != nil {
			return err
		}
	}
	return nil
}

func validateNativeTerrainWorkOverlays(state State) error {
	owners := map[string]bool{}
	for _, o := range state.Overlays {
		if o.NativeWork != nil {
			owners[o.OwnerID] = true
		}
	}
	if len(owners) == 0 {
		return nil
	}
	r, err := runtimeRulesForState(state)
	if err != nil {
		return err
	}
	if !nativeTerrainWorkEnabled(r) {
		return fmt.Errorf("native terrain work overlay requires selected source profile")
	}
	ordered := make([]string, 0, len(owners))
	for owner := range owners {
		ordered = append(ordered, owner)
	}
	sort.Strings(ordered)
	for _, owner := range ordered {
		n := nationForID(&state, nationForPlayer(state, owner))
		if n == nil || n.NativeEconomy == nil || n.NativeEconomy.TerrainWork == nil {
			return fmt.Errorf("native terrain work overlay has unknown source pool")
		}
		if err := validateNativeTerrainWork(state, *n); err != nil {
			return err
		}
	}
	return nil
}

func validateNativeTerrainWork(state State, n Nation) error {
	if n.NativeEconomy == nil || n.NativeEconomy.TerrainWork == nil {
		return nil
	}
	p := n.NativeEconomy.TerrainWork
	version := ""
	if hasRuntimeDefinitions(state.Rules.Definitions) {
		var err error
		version, err = rules.PinnedTerrainWorkVersion(state.Rules.Definitions, state.Rules.ContentHash)
		if err != nil {
			return err
		}
	}
	if version != rules.NativeTerrainWorkVersion || p.Version != rules.NativeTerrainWorkVersion || p.NextSerial == 0 || p.OwnerID != n.NativeEconomy.OwnerID || p.RulesHash != state.Rules.ContentHash {
		return fmt.Errorf("unbound native terrain work pool")
	}
	seen := map[uint64]bool{}
	for _, o := range state.Overlays {
		if o.OwnerID != p.OwnerID {
			continue
		}
		w := o.NativeWork
		if w == nil {
			if o.Kind == "improvement" && o.Remaining > 0 {
				return ErrNativeSourceTurnCallbacksUnavailable
			}
			continue
		}
		if o.Kind != "improvement" || o.ID != nativeTerrainWorkID(p.OwnerID, w.Serial) || w.Version != rules.NativeTerrainWorkVersion || w.Serial == 0 || w.Serial >= p.NextSerial || w.MaterialCost < 0 || seen[w.Serial] || (!w.Pending && o.Remaining > 0) || (!w.Pending && !w.Started) || (w.AddTurnSerial != 0 && (!w.Pending || w.CompleteSerial != 0 || o.Remaining <= 0)) || (w.CompleteSerial != 0 && (!w.Started || !w.Pending || o.Remaining != 0)) {
			return fmt.Errorf("unbound native pending improvement")
		}
		if w.AddTurnSerial != 0 && !nativeTerrainWorkEventLinked(state, o, w.AddTurnSerial, NativeSourceEventImprovementAddTurn) ||
			w.CompleteSerial != 0 && !nativeTerrainWorkEventLinked(state, o, w.CompleteSerial, NativeSourceEventImprovementComplete) {
			return fmt.Errorf("native improvement lost its pending source event")
		}
		seen[w.Serial] = true
	}
	return nil
}

func nativeTerrainWorkEventLinked(s State, o TileOverlay, serial uint64, kind NativeSourceEventKind) bool {
	if s.NativeSourceTurn == nil || s.NativeSourceTurn.Events == nil {
		return false
	}
	f := s.NativeSourceTurn.Events
	matches := func(e NativeSourceEvent) bool {
		return e.Serial == serial && e.Kind == kind && e.Actor == o.OwnerID && e.SubjectID == o.ID && e.Turn == s.Phase.Turn
	}
	if f.Current != nil && matches(*f.Current) {
		return true
	}
	for _, e := range f.Queue {
		if matches(e) {
			return true
		}
	}
	return false
}
