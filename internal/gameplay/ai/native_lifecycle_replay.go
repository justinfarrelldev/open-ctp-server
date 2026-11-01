package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const ObservedNativeLifecycleVersion = "ctp2-observed-native-lifecycle-v1"

// ArrivalMutation is a reference to an actual observed callback (zero means the
// immutable genuine initial cohort), NOT a canonical unit lifetime/permission.
type ObservedNativeMember struct {
	UnitID          string                       `json:"unit_id"`
	ArrivalMutation uint64                       `json:"arrival_mutation"`
	ArmyID          string                       `json:"army_id,omitempty"`
	Reference       *ObservedNativeUnitReference `json:"reference,omitempty"`
}
type ObservedNativeUnitReference struct {
	TypeID      string `json:"type_id"`
	TileID      string `json:"tile_id"`
	TransportID string `json:"transport_id"`
	InSpace     bool   `json:"in_space"`
}

// Embedded value only: the generic scheduler owns its custody/root. This cannot
// become a second physical roster or an independently writable controller brain.
type ObservedNativeLifecycle struct {
	Version           string                                 `json:"version"`
	Identity          ControllerIdentity                     `json:"identity"`
	Baseline          engine.NativeObserverLifecycleBaseline `json:"baseline"`
	LastMutation      uint64                                 `json:"last_mutation"`
	LastEntrySequence int64                                  `json:"last_entry_sequence"`
	LastEntryRevision int64                                  `json:"last_entry_revision"`
	ThroughSequence   int64                                  `json:"through_sequence"`
	Cursor            NativeLifecycleHistoryCursor           `json:"cursor"`
	Draining          bool                                   `json:"draining"`
	Members           []ObservedNativeMember                 `json:"members"`
	Armies            []engine.AIPhysicalArmyFact            `json:"armies"`
}

func observedNativeReference(u engine.AIPhysicalUnitFact) ObservedNativeUnitReference {
	return ObservedNativeUnitReference{TypeID: u.TypeID, TileID: u.TileID, TransportID: u.TransportID, InSpace: u.InSpace}
}
func validateObservedNativeUnitReference(ref *ObservedNativeUnitReference) error {
	if ref == nil {
		return nil
	}
	for _, id := range []string{ref.TypeID, ref.TileID, ref.TransportID} {
		if id != "" && (!ownObservationID(id) || len(id) > engine.MaxAIPhysicalReferenceBytes || strings.ContainsRune(id, 0)) {
			return fmt.Errorf("invalid observed native unit reference")
		}
	}
	if ref.InSpace && (ref.TileID != "" || ref.TransportID != "") || ref.TransportID != "" && ref.TileID != "" || !ref.InSpace && ref.TransportID == "" && ref.TileID == "" {
		return fmt.Errorf("invalid observed native unit placement")
	}
	return nil
}
func validateObservedNativeBaseline(in ControllerInput, b engine.NativeObserverLifecycleBaseline) error {
	if b.PlayerID != in.Projection.ViewerPlayerID || !controllerHashValid(b.NativeIdentityHash) || b.BirthTurn < 1 || b.BirthTurn > in.Projection.Turn || b.BirthRevision < 0 || b.BirthRevision > in.Projection.Revision || b.BirthSequence < 0 || b.BirthSequence > in.EventSequence || b.UnitIDs == nil || b.Armies == nil || len(b.UnitIDs) > engine.MaxAIPhysicalBodyUnits || len(b.Armies) > engine.MaxAIPhysicalBodyUnits {
		return fmt.Errorf("invalid observed native initial baseline")
	}
	units := map[string]bool{}
	members := map[string]bool{}
	armies := map[string]bool{}
	for _, id := range b.UnitIDs {
		if !ownObservationID(id) || units[id] {
			return fmt.Errorf("duplicate native initial unit")
		}
		units[id] = true
	}
	for _, a := range b.Armies {
		if !ownObservationID(a.ID) || a.OwnerID != b.PlayerID || armies[a.ID] || a.MemberOrderVersion != rules.OriginalArmyMemberOrderVersion || len(a.UnitIDs) == 0 || len(a.UnitIDs) > 12 {
			return fmt.Errorf("invalid initial native army")
		}
		armies[a.ID] = true
		for _, id := range a.UnitIDs {
			if !units[id] || members[id] {
				return fmt.Errorf("borrowed initial native member")
			}
			members[id] = true
		}
	}
	return nil
}
func validateObservedNativeLifecycle(ctx context.Context, in ControllerInput, m ObservedNativeLifecycle) error {
	if err := validateOwnedTransportInput(ctx, in); err != nil {
		return err
	}
	current := in.Projection.NativeLifecycle
	if current == nil || m.Version != ObservedNativeLifecycleVersion || m.Identity != in.Identity() || !reflect.DeepEqual(m.Baseline, current.Baseline) || m.LastMutation > current.LastMutation || m.ThroughSequence < m.Baseline.BirthSequence || m.ThroughSequence > in.EventSequence || m.Cursor.Sequence < m.Baseline.BirthSequence || m.Cursor.Sequence > m.ThroughSequence || m.Cursor.ActorOrdinal < -1 || !m.Draining && (m.Cursor.Sequence != m.ThroughSequence || m.Cursor.ActorOrdinal != -1) || m.Members == nil || m.Armies == nil || len(m.Members) > engine.MaxAIPhysicalBodyUnits || len(m.Armies) > engine.MaxAIPhysicalBodyUnits {
		return fmt.Errorf("invalid observed native lifecycle custody/frontier")
	}
	if m.LastMutation == 0 && (m.LastEntrySequence != 0 || m.LastEntryRevision != 0) || m.LastMutation > 0 && (m.LastEntrySequence <= m.Baseline.BirthSequence || m.LastEntrySequence > m.Cursor.Sequence || m.LastEntryRevision <= m.Baseline.BirthRevision || m.LastEntryRevision > in.Projection.Revision) || m.Cursor.ActorOrdinal >= 0 && m.LastEntrySequence != m.Cursor.Sequence {
		return fmt.Errorf("invalid immutable native lifecycle parent frontier")
	}
	if err := validateObservedNativeBaseline(in, m.Baseline); err != nil {
		return err
	}
	initial := map[string]bool{}
	for _, id := range m.Baseline.UnitIDs {
		initial[id] = true
	}
	units := map[string]ObservedNativeMember{}
	arrivals := map[uint64]bool{}
	for _, u := range m.Members {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !ownObservationID(u.UnitID) || u.ArrivalMutation > m.LastMutation || u.ArrivalMutation == 0 && !initial[u.UnitID] || u.ArrivalMutation != 0 && arrivals[u.ArrivalMutation] {
			return fmt.Errorf("invalid observed native member birth")
		}
		if _, duplicate := units[u.UnitID]; duplicate {
			return fmt.Errorf("duplicate observed native member")
		}
		if u.ArrivalMutation != 0 && u.Reference == nil {
			return fmt.Errorf("observed native arrival lacks its actual source reference")
		}
		if err := validateObservedNativeUnitReference(u.Reference); err != nil {
			return err
		}
		if u.ArrivalMutation != 0 {
			arrivals[u.ArrivalMutation] = true
		}
		units[u.UnitID] = u
	}
	armies := map[string]bool{}
	members := map[string]bool{}
	for _, a := range m.Armies {
		if !ownObservationID(a.ArmyID) || armies[a.ArmyID] || a.MemberOrderVersion != rules.OriginalArmyMemberOrderVersion || len(a.UnitIDs) == 0 || len(a.UnitIDs) > 12 {
			return fmt.Errorf("invalid observed current native army")
		}
		armies[a.ArmyID] = true
		for _, id := range a.UnitIDs {
			u, known := units[id]
			if !known || members[id] || u.ArmyID != a.ArmyID {
				return fmt.Errorf("observed native army/unit disagreement")
			}
			members[id] = true
		}
	}
	for _, u := range m.Members {
		if u.ArmyID != "" && !members[u.UnitID] {
			return fmt.Errorf("observed native member lost army")
		}
	}
	return ctx.Err()
}
func cloneObservedNativeLifecycle(m ObservedNativeLifecycle) (ObservedNativeLifecycle, error) {
	raw, err := json.Marshal(m)
	if err != nil {
		return ObservedNativeLifecycle{}, err
	}
	var out ObservedNativeLifecycle
	err = json.Unmarshal(raw, &out)
	return out, err
}
func InitializeObservedNativeLifecycle(ctx context.Context, in ControllerInput) (ObservedNativeLifecycle, error) {
	var zero ObservedNativeLifecycle
	if err := validateOwnedTransportInput(ctx, in); err != nil {
		return zero, err
	}
	current := in.Projection.NativeLifecycle
	if current == nil {
		return zero, fmt.Errorf("actual own native lifecycle baseline unavailable")
	}
	if err := validateObservedNativeBaseline(in, current.Baseline); err != nil {
		return zero, err
	}
	m := ObservedNativeLifecycle{Version: ObservedNativeLifecycleVersion, Identity: in.Identity(), Baseline: current.Baseline, ThroughSequence: current.Baseline.BirthSequence, Cursor: NativeLifecycleHistoryCursor{Sequence: current.Baseline.BirthSequence, ActorOrdinal: -1}, Members: []ObservedNativeMember{}, Armies: []engine.AIPhysicalArmyFact{}}
	armyByUnit := map[string]string{}
	for _, a := range current.Baseline.Armies {
		m.Armies = append(m.Armies, engine.AIPhysicalArmyFact{ArmyID: a.ID, MemberOrderVersion: a.MemberOrderVersion, UnitIDs: a.UnitIDs})
		for _, id := range a.UnitIDs {
			armyByUnit[id] = a.ID
		}
	}
	for _, id := range current.Baseline.UnitIDs {
		m.Members = append(m.Members, ObservedNativeMember{UnitID: id, ArmyID: armyByUnit[id]})
	}
	out, err := cloneObservedNativeLifecycle(m)
	if err != nil {
		return zero, err
	}
	return out, validateObservedNativeLifecycle(ctx, in, out)
}
func EncodeObservedNativeLifecycle(ctx context.Context, in ControllerInput, m ObservedNativeLifecycle) ([]byte, error) {
	if err := validateObservedNativeLifecycle(ctx, in, m); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	if len(raw) > MaxSchedulerRuntimeBytes {
		return nil, fmt.Errorf("observed native lifecycle exceeds byte bound")
	}
	return raw, nil
}
func DecodeObservedNativeLifecycle(ctx context.Context, in ControllerInput, raw []byte) (ObservedNativeLifecycle, error) {
	var m ObservedNativeLifecycle
	if ctx == nil || len(raw) == 0 || len(raw) > MaxSchedulerRuntimeBytes {
		return m, fmt.Errorf("invalid observed native lifecycle bytes/context")
	}
	if err := ctx.Err(); err != nil {
		return m, err
	}
	if err := decodeStrictControllerJSON(raw, &m); err != nil {
		return m, err
	}
	canonical, err := EncodeObservedNativeLifecycle(ctx, in, m)
	if err != nil {
		return ObservedNativeLifecycle{}, err
	}
	if !bytes.Equal(raw, canonical) {
		return ObservedNativeLifecycle{}, fmt.Errorf("noncanonical observed native lifecycle bytes")
	}
	return m, nil
}

// Replay uses positive source facts only. It preserves a fixed partial-parent
// frontier across snapshots; no pending body may consume this value while its
// history is draining or before exact current source reconciliation.
func ReplayObservedNativeLifecycle(ctx context.Context, in ControllerInput, previous ObservedNativeLifecycle, page NativeLifecycleHistoryPage) (ObservedNativeLifecycle, error) {
	var zero ObservedNativeLifecycle
	if err := validateObservedNativeLifecycle(ctx, in, previous); err != nil {
		return zero, err
	}
	through := in.EventSequence
	if previous.Draining {
		through = previous.ThroughSequence
	}
	if page.Schema != NativeLifecycleHistoryPageVersion || page.GameID != in.GameID || page.PlayerID != in.Projection.ViewerPlayerID || page.RulesHash != in.RulesHash || page.CatalogHash != in.CatalogHash || page.ThroughSequence != through || page.From != previous.Cursor || page.Mutations == nil || len(page.Mutations) > 128 || page.Next.Sequence < page.From.Sequence || page.Next.Sequence > through || page.Next.ActorOrdinal < -1 || page.Complete && (page.Next != (NativeLifecycleHistoryCursor{Sequence: through, ActorOrdinal: -1})) {
		return zero, fmt.Errorf("native lifecycle history scope/frontier mismatch")
	}
	next, err := cloneObservedNativeLifecycle(previous)
	if err != nil {
		return zero, err
	}
	// Index once per bounded page. Stable tombstone compaction is once per PAGE,
	// not once per removal; no whole-world reindex per source choice/callback.
	units := map[string]int{}
	alive := make([]bool, len(next.Members))
	for i, u := range next.Members {
		units[u.UnitID] = i
		alive[i] = true
	}
	armies := map[string]int{}
	armyAlive := make([]bool, len(next.Armies))
	for i, a := range next.Armies {
		armies[a.ArmyID] = i
		armyAlive[i] = true
	}
	compareArmies := func(facts []engine.AIPhysicalArmyFact) error {
		for _, a := range facts {
			i, known := armies[a.ArmyID]
			if !known || !armyAlive[i] || !reflect.DeepEqual(next.Armies[i], a) {
				return fmt.Errorf("native callback army prefix mismatch")
			}
		}
		return nil
	}
	removeArmyMember := func(army, id string) error {
		if army == "" {
			return nil
		}
		i, known := armies[army]
		if !known || !armyAlive[i] {
			return fmt.Errorf("native previous army unavailable")
		}
		ids := next.Armies[i].UnitIDs
		found := -1
		for n, v := range ids {
			if v == id {
				found = n
				break
			}
		}
		if found < 0 {
			return fmt.Errorf("native previous army member absent")
		}
		next.Armies[i].UnitIDs = append(ids[:found], ids[found+1:]...)
		if len(next.Armies[i].UnitIDs) == 0 {
			armyAlive[i] = false
			delete(armies, army)
		}
		return nil
	}
	appendArmyMember := func(army, id string) error {
		if army == "" {
			return nil
		}
		i, known := armies[army]
		if !known {
			i = len(next.Armies)
			armies[army] = i
			armyAlive = append(armyAlive, true)
			next.Armies = append(next.Armies, engine.AIPhysicalArmyFact{ArmyID: army, MemberOrderVersion: rules.OriginalArmyMemberOrderVersion, UnitIDs: []string{}})
		}
		if len(next.Armies[i].UnitIDs) >= 12 {
			return fmt.Errorf("native observed group overflow")
		}
		next.Armies[i].UnitIDs = append(next.Armies[i].UnitIDs, id)
		return nil
	}
	last := page.From
	for _, entry := range page.Mutations {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		f := entry.Observation
		if entry.Sequence <= previous.Baseline.BirthSequence || entry.Sequence > through || entry.Revision <= previous.Baseline.BirthRevision || entry.Revision > in.Projection.Revision || entry.Sequence < last.Sequence || entry.Sequence == last.Sequence && (last.ActorOrdinal == -1 || f.Ordinal != last.ActorOrdinal+1) || entry.Sequence > last.Sequence && f.Ordinal != 0 || f.NativeIdentityHash != previous.Baseline.NativeIdentityHash || next.LastMutation == ^uint64(0) || f.Mutation != next.LastMutation+1 {
			return zero, fmt.Errorf("native lifecycle callback gap/reorder/birth")
		}
		if next.LastEntrySequence == entry.Sequence && next.LastEntryRevision != entry.Revision || next.LastEntrySequence < entry.Sequence && next.LastEntryRevision > entry.Revision {
			return zero, fmt.Errorf("immutable native lifecycle parent revision changed")
		}
		if err := engine.ValidateNativeLifecycleObservation(f, page.PlayerID, in.Projection.Turn); err != nil {
			return zero, err
		}
		// A positive trader callback advances the shared real queue/lifecycle
		// frontier, but never inserts/removes an ordinary Army-agent resource.
		if f.Trader != nil {
			next.LastMutation = f.Mutation
			next.LastEntrySequence, next.LastEntryRevision = entry.Sequence, entry.Revision
			last = NativeLifecycleHistoryCursor{Sequence: entry.Sequence, ActorOrdinal: f.Ordinal}
			continue
		}
		if err := compareArmies(f.ArmiesBefore); err != nil {
			return zero, err
		}
		var old ObservedNativeMember
		if len(f.OwnBefore) == 1 {
			b := f.OwnBefore[0]
			i, known := units[b.UnitID]
			if !known || !alive[i] {
				return zero, fmt.Errorf("native callback before-unit unknown")
			}
			old = next.Members[i]
			if old.ArmyID != b.ArmyID || old.Reference != nil && *old.Reference != observedNativeReference(b) {
				return zero, fmt.Errorf("native callback before-reference rebound")
			}
		}
		if len(f.OwnBefore) == 1 && (len(f.OwnAfter) == 0 || old.ArmyID != f.OwnAfter[0].ArmyID) {
			if err := removeArmyMember(old.ArmyID, old.UnitID); err != nil {
				return zero, err
			}
		}
		if len(f.OwnAfter) == 0 {
			i := units[old.UnitID]
			alive[i] = false
			delete(units, old.UnitID)
		} else {
			a := f.OwnAfter[0]
			ref := observedNativeReference(a)
			u := ObservedNativeMember{UnitID: a.UnitID, ArrivalMutation: old.ArrivalMutation, ArmyID: a.ArmyID, Reference: &ref}
			if len(f.OwnBefore) == 0 {
				if _, duplicate := units[a.UnitID]; duplicate {
					return zero, fmt.Errorf("native callback arrival already owned")
				}
				u.ArrivalMutation = f.Mutation
				units[a.UnitID] = len(next.Members)
				next.Members = append(next.Members, u)
				alive = append(alive, true)
			} else {
				next.Members[units[a.UnitID]] = u
			}
			if len(f.OwnBefore) == 0 || old.ArmyID != a.ArmyID {
				if err := appendArmyMember(a.ArmyID, a.UnitID); err != nil {
					return zero, err
				}
			}
		}
		if err := compareArmies(f.ArmiesAfter); err != nil {
			return zero, err
		}
		next.LastMutation = f.Mutation
		next.LastEntrySequence, next.LastEntryRevision = entry.Sequence, entry.Revision
		last = NativeLifecycleHistoryCursor{Sequence: entry.Sequence, ActorOrdinal: f.Ordinal}
	}
	if page.Next.Sequence < last.Sequence || page.Next.Sequence == last.Sequence && page.Next.ActorOrdinal != -1 && page.Next.ActorOrdinal != last.ActorOrdinal || !page.Complete && page.Next == page.From {
		return zero, fmt.Errorf("native lifecycle page cursor lost callback")
	}
	if page.Complete && through == in.EventSequence && next.LastMutation != in.Projection.NativeLifecycle.LastMutation {
		return zero, fmt.Errorf("native lifecycle complete page omitted actual callbacks")
	}
	compact := next.Members[:0]
	for i, u := range next.Members {
		if alive[i] {
			compact = append(compact, u)
		}
	}
	next.Members = compact
	groups := next.Armies[:0]
	for i, a := range next.Armies {
		if armyAlive[i] {
			groups = append(groups, a)
		}
	}
	next.Armies = groups
	next.Cursor = page.Next
	next.ThroughSequence = through
	next.Draining = !page.Complete
	if err := validateObservedNativeLifecycle(ctx, in, next); err != nil {
		return zero, err
	}
	return next, nil
}

// Reconciliation is CURRENT reference equality after complete source replay,
// never proof of an earlier capture, consumption, task result or global census.
func ReconcileObservedNativeLifecycle(ctx context.Context, in ControllerInput, m ObservedNativeLifecycle) (bool, error) {
	if err := validateObservedNativeLifecycle(ctx, in, m); err != nil {
		return false, err
	}
	order := in.Projection.NativePhysicalOrder
	if m.Draining || m.ThroughSequence != in.EventSequence || m.LastMutation != in.Projection.NativeLifecycle.LastMutation || order == nil {
		return false, nil
	}
	if order.Version != rules.NativePhysicalOrderVersion || order.GameID != in.GameID || order.PlayerID != in.Projection.ViewerPlayerID || order.RulesHash != in.RulesHash || order.CatalogHash != in.CatalogHash || order.Revision != in.Projection.Revision || order.Sequence != in.EventSequence || order.Turn != in.Projection.Turn || order.UnitIDs == nil || order.Armies == nil || len(order.UnitIDs) != len(m.Members) || len(order.Armies) != len(m.Armies) {
		return false, fmt.Errorf("native current physical source frame mismatch")
	}
	own := map[string]engine.AIPhysicalUnitFact{}
	for _, u := range in.Projection.Units {
		if u.OwnerID == in.Projection.ViewerPlayerID {
			if _, duplicate := own[u.ID]; duplicate {
				return false, fmt.Errorf("duplicate current owned lifecycle member")
			}
			own[u.ID] = engine.AIPhysicalUnitFact{UnitID: u.ID, TypeID: u.TypeID, TileID: u.TileID, ArmyID: u.ArmyID, TransportID: u.TransportID, InSpace: u.InSpace}
		}
	}
	if len(own) != len(m.Members) {
		return false, fmt.Errorf("native current own roster differs from source replay")
	}
	for i, u := range m.Members {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		actual, known := own[u.UnitID]
		if !known || order.UnitIDs[i] != u.UnitID || actual.ArmyID != u.ArmyID || u.Reference != nil && *u.Reference != observedNativeReference(actual) {
			return false, fmt.Errorf("native current reference differs from source replay")
		}
	}
	groups := map[string]engine.AIPhysicalArmyFact{}
	for _, a := range m.Armies {
		groups[a.ArmyID] = a
	}
	seen := map[string]bool{}
	for _, a := range order.Armies {
		if seen[a.ArmyID] || !reflect.DeepEqual(groups[a.ArmyID], a) {
			return false, fmt.Errorf("native current group differs from source replay")
		}
		seen[a.ArmyID] = true
	}
	return true, ctx.Err()
}

// DrainObservedNativeLifecycle prepares bounded actual source progress for the
// caller's next meaningful ordinary command/CAS. It writes no root or command,
// never generates a bookkeeping action, and cannot grant phase/task permission.
func DrainObservedNativeLifecycle(ctx context.Context, in ControllerInput, previous ObservedNativeLifecycle, source NativeLifecycleHistorySource) (ObservedNativeLifecycle, bool, error) {
	if err := validateObservedNativeLifecycle(ctx, in, previous); err != nil {
		return ObservedNativeLifecycle{}, false, err
	}
	next, err := cloneObservedNativeLifecycle(previous)
	if err != nil {
		return ObservedNativeLifecycle{}, false, err
	}
	for pages := 0; pages < 32; pages++ {
		if err := ctx.Err(); err != nil {
			return ObservedNativeLifecycle{}, false, err
		}
		if !next.Draining && next.ThroughSequence == in.EventSequence {
			known, err := ReconcileObservedNativeLifecycle(ctx, in, next)
			return next, known, err
		}
		if source == nil {
			return next, false, nil
		}
		through := in.EventSequence
		if next.Draining {
			through = next.ThroughSequence
		}
		page, err := source.NativeLifecycleObservationHistory(ctx, in.GameID, in.Projection.ViewerPlayerID, through, next.Cursor, 128)
		if err != nil {
			return ObservedNativeLifecycle{}, false, err
		}
		next, err = ReplayObservedNativeLifecycle(ctx, in, next, page)
		if err != nil {
			return ObservedNativeLifecycle{}, false, err
		}
	}
	if !next.Draining && next.ThroughSequence == in.EventSequence {
		known, err := ReconcileObservedNativeLifecycle(ctx, in, next)
		return next, known, err
	}
	return next, false, ctx.Err()
}
