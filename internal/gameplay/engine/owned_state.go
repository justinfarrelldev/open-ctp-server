package engine

import (
	"encoding/json"
	"reflect"
	"unicode/utf8"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/jsoncopy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// CloneCanonicalState gives a transaction-local reader the same owned,
// normalized JSON fields as a restored world, without serializing it. Denied
// trial graphs are not committed frontiers and cannot become input here.
func CloneCanonicalState(state State) (State, error) {
	if state.NativeSourcePreflight {
		return State{}, ErrNativeSourceFrameUnavailable
	}
	if state.NativePhysicalOrderError != nil {
		return State{}, state.NativePhysicalOrderError
	}
	return canonicalClone(state)
}

// cloneOwnedState retains full validation BEFORE copying/normalization. The
// shared copier is ownership/JSON representation only, never state admission.
// Apply with a borrowed verifier must validate again after the hook.
func cloneOwnedState(state State) (State, error) {
	if err := ValidateState(state); err != nil {
		return State{}, err
	}
	return copyAndNormalizeState(state)
}

func copyAndNormalizeState(state State) (State, error) {
	return copyAndNormalizeUsing(state, ownedStateCopier)
}

func copyAndNormalizeUsing(state State, c *jsoncopy.Copier) (State, error) {
	value, err := c.CopyReflect(reflect.ValueOf(state))
	if err != nil {
		return State{}, matchingArchiveWireError(err)
	}
	next := value.Interface().(State)
	// Denial is monotonic and is deliberately not durable JSON. Do not launder a
	// counterfactual nested probe into a current physical source frame.
	next.NativeSourcePreflight = state.NativeSourcePreflight
	if err := normalizeState(&next); err != nil {
		return State{}, err
	}
	return next, nil
}

// Only these raw guard-only envelopes have typed field-copy exceptions. Nested
// codecs/UTF8/omission/deep ownership remain. New custom encoders automatically
// disable exceptions. This does not alter untrusted canonical JSON admission.
var ownedRulesPinType = reflect.TypeOf(RulesPin{})
var ownedStateCopier = newOwnedStateCopier()

func newOwnedStateCopier() *jsoncopy.Copier { return newStateCopierWithTurn(copyOwnedSchedulerTurn) }

func newStateCopierWithTurn(turn jsoncopy.Transform) *jsoncopy.Copier {
	copier, err := jsoncopy.NewTyped([]reflect.Type{
		reflect.TypeOf(Tile{}), reflect.TypeOf(TurnPolicyCommand{}),
		// Both decoders only require a closed object with non-null fields.
		// Required fields are scalars; optional nil pointers marshal as absent.
		reflect.TypeFor[NativeCellEnvironment](), reflect.TypeFor[*NativeCellEnvironment](),
		reflect.TypeFor[NativeCellCategories](), reflect.TypeFor[*NativeCellCategories](),
		reflect.TypeOf(AIControlState{}), reflect.TypeOf((*AIControlState)(nil)),
	}, map[reflect.Type]jsoncopy.Transform{
		reflect.TypeFor[*NativeDiplomacyState]():       copyOwnedDiplomacy,
		reflect.TypeFor[*NativeParticipantCursor]():    copyOwnedParticipantCursor,
		reflect.TypeFor[*NativeNationEconomyState]():   copyOwnedEconomy,
		reflect.TypeFor[*NativeCityEconomyState]():     copyOwnedEconomy,
		reflect.TypeFor[*NativeCellObjects]():          copyOwnedCellInventory,
		reflect.TypeFor[*NativeSourceTurnState]():      turn,
		reflect.TypeFor[*NativeSourceGoalEvaluation](): copyOwnedGoalEvaluation,
		reflect.TypeFor[[]Tile]():                      copyOwnedTileBatch,
		ownedRulesPinType:                              copyOwnedStateLeaf,
		ownedResearchOfferCacheType:                    copyOwnedResearchOfferCache,
		ownedResearchOfferCachePointerType:             copyOwnedResearchOfferCache,
	})
	// Only fixed programmer-owned type metadata can fail here, never request data.
	if err != nil {
		panic(err)
	}
	return copier
}

// decodeNativeEconomyCache only checks outer keys and non-null presence.
// Required fields on these two envelopes are ordinary scalars; all pointers
// are optional. Nested values still go through their ordinary JSON codecs.
var economyFields = jsoncopy.New([]reflect.Type{
	reflect.TypeFor[NativeNationEconomyState](), reflect.TypeFor[*NativeNationEconomyState](),
	reflect.TypeFor[NativeCityEconomyState](), reflect.TypeFor[*NativeCityEconomyState](),
}, nil)

func copyOwnedEconomy(v reflect.Value) (reflect.Value, bool, error) {
	next, err := economyFields.CopyReflect(v)
	if err != nil {
		// A later field may fail during encoding before an earlier field's
		// decoder rejects its value. Let the whole-object codec order errors.
		return reflect.Value{}, false, nil
	}
	return next, true, nil
}

// Avoid encoding the overwhelmingly common short, already typed inventories.
// These bounds imply <1 MiB even with JSON's worst-case sixfold string
// escaping, below the decoder's 8 MiB limit. The codec handles everything
// outside the fast path, including nil rosters and malformed UTF-8.
func copyOwnedCellInventory(value reflect.Value) (reflect.Value, bool, error) {
	p := value.Interface().(*NativeCellObjects)
	if p == nil {
		return value, true, nil
	}
	if !copyableCellInventory(p) {
		return reflect.Value{}, false, nil
	}
	return reflect.ValueOf(cloneNativeCellObjects(p)), true, nil
}

func copyableCellInventory(p *NativeCellObjects) bool {
	short := func(s string) bool { return len(s) <= 256 && utf8.ValidString(s) }
	if p.Objects == nil || len(p.Objects) > 128 || !short(p.Version) || !short(p.RulesHash) || !short(p.TileID) {
		return false
	}
	for _, o := range p.Objects {
		if !short(string(o.Kind)) || !short(o.ID) {
			return false
		}
	}
	return true
}

func copyOwnedStateLeaf(value reflect.Value) (reflect.Value, bool, error) {
	if value.Type() != ownedRulesPinType {
		return reflect.Value{}, false, nil
	}
	pin := value.Interface().(RulesPin)
	definitions, err := rules.CompactDefinitions(pin.Definitions)
	if err != nil {
		return reflect.Value{}, true, err
	}
	pin.Definitions = definitions
	if !utf8.ValidString(pin.Version) {
		pin.Version = string([]rune(pin.Version))
	}
	if !utf8.ValidString(pin.ContentHash) {
		pin.ContentHash = string([]rune(pin.ContentHash))
	}
	return reflect.ValueOf(pin), true, nil
}
func copyJSONValue(value reflect.Value) (reflect.Value, error) {
	return ownedStateCopier.CopyReflect(value)
}
func jsonCodecCopy(value reflect.Value) (reflect.Value, error) { return jsoncopy.CodecCopy(value) }

func copyOwnedStateFields(state State) (State, error) {
	value, err := ownedStateCopier.CopyReflect(reflect.ValueOf(state))
	if err != nil {
		return State{}, matchingArchiveWireError(err)
	}
	return value.Interface().(State), nil
}

func copyOwnedSourceTurnFields(turn *NativeSourceTurnState) (*NativeSourceTurnState, error) {
	value, err := ownedStateCopier.CopyReflect(reflect.ValueOf(turn))
	if err != nil {
		return nil, matchingArchiveWireError(err)
	}
	return value.Interface().(*NativeSourceTurnState), nil
}

// The evaluation decoder limits the actual JSON representation to 8 KiB.
// Measure the escaped bytes, not Go string lengths. Within that bound its
// closed envelope, the scalar callback reference and the required, non-null
// explore fields are guaranteed by their Go types. Other nested codecs still
// run. New custom encoders disable fields-only traversal in jsoncopy.New.
var goalEvaluationFields = []reflect.Type{
	reflect.TypeFor[*NativeSourceGoalEvaluation](), reflect.TypeFor[NativeSourceGoalEvaluation](),
	reflect.TypeFor[NativeSourceCallbackReference](),
	reflect.TypeFor[*NativeSourceExploreDecision](), reflect.TypeFor[NativeSourceExploreDecision](),
}

var ownedGoalEvaluationCopier = jsoncopy.New(goalEvaluationFields, nil)

// The city writer emits a closed object with non-null scalar facts. After the
// enclosing marshal and 8 KiB check below, these shape-only decoders cannot
// fail on their typed fields. Keep substantive decoders (e.g. Min <= Max) and
// decode the retained strategy normally: JSON array growth determines the
// observable capacity and spare contents of its overlay slice.
var ownedCityGoalEvaluationCopier = func() *jsoncopy.Copier {
	c, err := jsoncopy.NewTyped(goalEvaluationFields, map[reflect.Type]jsoncopy.Transform{
		reflect.TypeFor[rules.OriginalAIRetainedStrategy](): func(v reflect.Value) (reflect.Value, bool, error) {
			out, err := jsoncopy.CodecCopy(v)
			return out, true, err
		},
	})
	if err != nil {
		panic(err)
	}
	return c.WithFieldsOnly(reflect.TypeFor[*NativeSourceCityEvaluation](), reflect.TypeFor[NativeSourceCityEvaluation](),
		reflect.TypeFor[NativeSourcePriorityFacts](), reflect.TypeFor[*nativeSourceCityCenter](), reflect.TypeFor[nativeSourceCityCenter](),
		reflect.TypeFor[*NativeSourceCityDecision](), reflect.TypeFor[NativeSourceCityDecision]())
}()

func copyOwnedGoalEvaluation(v reflect.Value) (reflect.Value, bool, error) {
	if v.IsNil() {
		return v, true, nil
	}
	if e := copySimpleExploreEvaluation(v.Interface().(*NativeSourceGoalEvaluation)); e != nil {
		return reflect.ValueOf(e), true, nil
	}
	raw, err := json.Marshal(v.Interface())
	if err != nil {
		return reflect.Value{}, true, err
	}
	if len(raw) > 8<<10 {
		return reflect.Value{}, false, nil // preserve the decoder's bound/error
	}
	copier := ownedGoalEvaluationCopier
	if e := v.Interface().(*NativeSourceGoalEvaluation); e.City != nil && e.Explore == nil {
		copier = ownedCityGoalEvaluationCopier
	}
	result, err := copier.CopyReflect(v)
	return result, true, err
}
