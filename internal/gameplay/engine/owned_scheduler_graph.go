package engine

import (
	"encoding/base64"
	"maps"
	"reflect"
	"unicode/utf8"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/jsoncopy"
)

// Only used below a checked turn root. These closed-object decoders require
// non-null fields; all nullable required fields are checked before traversal.
// Other nested decoders (including the event frontier and initial squad birth
// archive) retain their own contracts. No state validation is performed here.
var ownedSourceTurnCopier = newSourceTurnCopier(copyOwnedSchedulerWork, nil)

func newSourceTurnCopier(work, goals jsoncopy.Transform) *jsoncopy.Copier {
	transforms := map[reflect.Type]jsoncopy.Transform{reflect.TypeFor[*NativeSourceGoalEvaluation](): copyOwnedGoalEvaluation, reflect.TypeFor[*NativeSourceSchedulerWork](): work}
	if goals != nil {
		transforms[reflect.TypeFor[[]NativeSourceGoal]()] = goals
	}
	c, err := jsoncopy.NewTyped([]reflect.Type{
		reflect.TypeFor[*NativeSourceTurnState](), reflect.TypeFor[NativeSourceTurnState](),
		reflect.TypeFor[*NativeSourceSchedulerState](), reflect.TypeFor[NativeSourceSchedulerState](),
		reflect.TypeFor[NativeSourceSchedulerSlot](), reflect.TypeFor[NativeSourceGoal](), reflect.TypeFor[*NativeSourceGoal](),
		reflect.TypeFor[NativeSourceCallbackReference](), reflect.TypeFor[*NativeSourceCallbackReference](),
	}, transforms)
	if err != nil {
		panic(err)
	}
	return c
}

func copyOwnedSchedulerTurn(v reflect.Value) (reflect.Value, bool, error) {
	return copySchedulerTurnUsing(v, ownedSourceTurnCopier)
}

func copySchedulerTurnUsing(v reflect.Value, c *jsoncopy.Copier) (reflect.Value, bool, error) {
	turn := v.Interface().(*NativeSourceTurnState)
	if turn == nil {
		return v, true, nil
	}
	if !copyableSchedulerEnvelope(turn) {
		return reflect.Value{}, false, nil
	}
	out, err := c.CopyReflect(v)
	if err != nil {
		// The real codec marshals the entire turn before decoding a single field.
		// Replay it on failure rather than changing which nested error is returned.
		return reflect.Value{}, false, nil
	}
	return out, true, nil
}

func copyableSchedulerEnvelope(turn *NativeSourceTurnState) bool {
	s := turn.Scheduler
	if s == nil {
		return true
	}
	if s.Slots == nil {
		return false
	}
	for _, slot := range s.Slots {
		if slot.Goals == nil || slot.NewGoals == nil {
			return false
		}
	}
	return true
}

// Work's decoder bounds its complete escaped wire object, including base64
// checkpoints. Keep that exact bound; avoid decoding its large pass histories
// and per-slot count maps back out of that representation. The only nullable
// required field of matching/sort receipts is the checkpoint.
func copyOwnedSchedulerWork(v reflect.Value) (reflect.Value, bool, error) {
	w := v.Interface().(*NativeSourceSchedulerWork)
	if w == nil {
		return v, true, nil
	}
	if w.Squads == nil || w.NewSquads == nil || w.Matches == nil || w.ExecCounts == nil || w.PrunedCounts == nil {
		return reflect.Value{}, false, nil
	}
	if (w.Sort != nil && w.Sort.Checkpoint.sealed == nil) ||
		(w.Matching != nil && !w.Matching.Checkpoint.present) ||
		(w.HumanSort != nil && !w.HumanSort.Checkpoint.present) {
		return reflect.Value{}, false, nil
	}
	for _, record := range w.MatchingHistory {
		p := record.borrow()
		if p != nil && !p.Checkpoint.present {
			return reflect.Value{}, false, nil
		}
	}
	for _, p := range w.HumanSortHistory {
		if p != nil && (p.wire == nil || p.wire.source != "") {
			return reflect.Value{}, false, nil
		}
	}
	fits, err := schedulerWorkFitsWireBound(w, maxNativeSchedulerWorkBytes)
	if err != nil {
		return reflect.Value{}, true, err
	}
	if !fits {
		return reflect.Value{}, false, nil
	}
	out, err := ownedSchedulerWorkCopier.CopyReflect(v)
	return out, true, err
}

// Replacing base64 with the empty string removes exactly EncodedLen bytes;
// the quotes, null markers, ordering and all other escaped fields stay intact.
func schedulerWorkFitsWireBound(w *NativeSourceSchedulerWork, limit int) (bool, error) {
	rest, remaining := w.wireRemainder(limit)
	remaining = omitSizedReceipts(&rest, remaining)
	key := ""
	if rest.LastGoalChanges != nil {
		key = rest.LastGoalChanges.Actor
	}
	// Use the plain envelope: decoding a private snapshot must not call the
	// scheduler's ingress size check recursively.
	size, err := remainderWireSizes.size(key, (*plainSchedulerWire)(&rest))
	return err == nil && size <= remaining, matchingArchiveWireError(err)
}

func (w *NativeSourceSchedulerWork) wireRemainder(limit int) (NativeSourceSchedulerWork, int) {
	account := func(n int) {
		if n > limit {
			limit = -1
			return
		}
		limit -= base64.StdEncoding.EncodedLen(n)
	}
	// Retired records already own their complete escaped size; do not walk
	// their checkpoints just to subtract and then measure the same bytes.
	rest := withoutLiveWorkCheckpoints(w, func(b []byte) { account(len(b)) }, func(p passCheckpoint) { account(len(p.raw)) })
	// The helper detached the live envelopes and the archived handle slice.
	// Geometry is sealed at capture/decode. Account for its exact encoded
	// length in place of [], without walking an unrelated map on each trial.
	strip := func(h *NativeSourceHumanSort) {
		g := separatePassGeometry(h)
		if g == nil {
			return
		}
		limit = g.remainingWireLimit(limit)
	}
	strip(rest.HumanSort)

	return rest, limit
}

var ownedWorkFieldTypes = []reflect.Type{
	reflect.TypeFor[*NativeSourceSchedulerWork](), reflect.TypeFor[NativeSourceSchedulerWork](),
	reflect.TypeFor[*NativeSourceMatchingPass](), reflect.TypeFor[NativeSourceMatchingPass](),
	reflect.TypeFor[*NativeSourceHumanSort](), reflect.TypeFor[NativeSourceHumanSort](),
	reflect.TypeFor[*NativeSourceMatchSort](), reflect.TypeFor[NativeSourceMatchSort](),
	reflect.TypeFor[*NativeSourceCallbackReference](), reflect.TypeFor[NativeSourceCallbackReference](),
}

var ownedSchedulerWorkCopier = jsoncopy.New(ownedWorkFieldTypes, copyOwnedWorkLeaf)
var ownedMatchingRowCopier = jsoncopy.New(ownedWorkFieldTypes, copyOwnedWorkValue)

// Goal rows in archived provenance have the same wire contract as the live
// scheduler slot. Each nested evaluation still enforces its 8 KiB bound.
var archivedGoalRows = func() *jsoncopy.Copier {
	c, err := jsoncopy.NewTyped([]reflect.Type{reflect.TypeFor[NativeSourceGoal](), reflect.TypeFor[NativeSourceCallbackReference]()}, map[reflect.Type]jsoncopy.Transform{reflect.TypeFor[*NativeSourceGoalEvaluation](): copyOwnedGoalEvaluation})
	if err != nil {
		panic(err)
	}
	return c
}()

// The enclosing work is already bounded to 8 MiB, stricter than the
// matched move decoder's 64 MiB limit. All its required fields are scalars
// except for these two slices. JSON-semantic copying handles UTF-8 repair
// and detaches callback references. Exact immutable checkpoint values are shared.
var ownedMatchedMoveCopier = jsoncopy.New([]reflect.Type{
	reflect.TypeFor[*NativeSourceMatchedMove](), reflect.TypeFor[NativeSourceMatchedMove](), reflect.TypeFor[NativeSourceCallbackReference](),
}, copyOwnedPassCheckpoint)

func copyOwnedPassCheckpoint(v reflect.Value) (reflect.Value, bool, error) {
	return v, v.Type() == reflect.TypeFor[passCheckpoint](), nil
}

func copyOwnedWorkLeaf(v reflect.Value) (reflect.Value, bool, error) {
	if v.Type() == reflect.TypeFor[matchingHistory]() {
		history := v.Interface().(matchingHistory)
		if history == nil {
			return v, true, nil
		}
		out := make(matchingHistory, len(history))
		for i, h := range history {
			if h == nil {
				continue
			}
			if h.record == nil {
				_, err := marshalMatchingArchiveEnvelope(h)
				return reflect.Value{}, true, err
			}
			if h.record.typedFixed {
				out[i] = &ArchivedMatchingPass{record: h.record}
				continue
			}
			row, err := ownedMatchingRowCopier.CopyReflect(reflect.ValueOf(h.borrow()))
			if err != nil {
				return reflect.Value{}, true, err
			}
			out[i] = archiveMatchingRaw(row.Interface().(*NativeSourceMatchingPass))
		}
		return reflect.ValueOf(out), true, nil
	}
	return copyOwnedWorkValue(v)
}
func copyOwnedWorkValue(v reflect.Value) (reflect.Value, bool, error) {
	if v.Type() == reflect.TypeFor[*NativeSourceMatchingNoActionTail]() {
		return copyOwnedNoActionTail(v)
	}
	if v.Type() == reflect.TypeFor[[]*ArchivedHumanSort]() {
		return reflect.ValueOf(cloneArchivedSorts(v.Interface().([]*ArchivedHumanSort))), true, nil
	}
	if v.Type() == reflect.TypeFor[passCheckpoint]() || v.Type() == reflect.TypeFor[sortCheckpoint]() {
		return v, true, nil
	}
	if v.Type() == reflect.TypeFor[*NativeSourceMatchedMove]() {
		m := v.Interface().(*NativeSourceMatchedMove)
		if m == nil || !m.BeforeCheckpoint.present || m.Steps == nil {
			return reflect.Value{}, false, nil // ordinary decoder preserves null diagnostics
		}
		x, err := ownedMatchedMoveCopier.CopyReflect(v)
		return x, true, err
	}
	if v.Type() != reflect.TypeFor[*NativeSourceHumanSortProvenance]() {
		return copyOwnedGoalCounts(v)
	}
	p := v.Interface().(*NativeSourceHumanSortProvenance)
	if p == nil || p.Geometry.len() == 0 || !p.Geometry.data.validUTF8 {
		return reflect.Value{}, false, nil
	}
	// The enclosing work was marshaled and its entire size checked. For these
	// scalar coordinates the wire round trip is an identity, so decode only the
	// remaining object. Keep all nested bounds and required-field checks there.
	rest := *p
	rest.Geometry = emptySortGeometry
	if p.Goals != nil {
		rest.Goals = []NativeSourceGoal{}
	} // nil must still reach the required-field decoder
	out, err := jsoncopy.CodecCopy(reflect.ValueOf(&rest))
	if err != nil {
		return reflect.Value{}, true, err
	}
	owned := out.Interface().(*NativeSourceHumanSortProvenance)
	owned.Geometry = p.Geometry
	if len(p.Goals) > 0 {
		goals, err := archivedGoalRows.CopyReflect(reflect.ValueOf(p.Goals))
		if err != nil {
			return reflect.Value{}, false, nil
		}
		owned.Goals = goals.Interface().([]NativeSourceGoal)
	}
	return out, true, nil
}

func copyOwnedGoalCounts(v reflect.Value) (reflect.Value, bool, error) {
	if v.Type() != reflect.TypeFor[nativeSourceGoalCounts]() {
		return reflect.Value{}, false, nil
	}
	counts := v.Interface().(nativeSourceGoalCounts)
	// UTF-8 repair can create duplicate wire keys; let the scalar-map decoder decide.
	for key := range counts {
		if !utf8.ValidString(key) {
			return reflect.Value{}, false, nil
		}
	}
	return reflect.ValueOf(maps.Clone(counts)), true, nil
}
