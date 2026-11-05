package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const NativeResearchOfferCacheVersion = "ctp2-source-research-offer-cache-v1"

// NativeResearchOfferCache is ordinary nation authority, shared by humans and
// AI. Slots follow immutable source DB ordinals. Nil is unknown legacy history,
// never a reconstructed prerequisite-only cache. LastAdvanceID's nonnil empty
// string denotes an explicitly known no-prior-acquisition initialization.
type NativeResearchOfferCache struct {
	Version       string   `json:"version"`
	Ages          []uint16 `json:"ages"`
	Offered       []bool   `json:"offered"`
	JustEnabled   int      `json:"just_enabled"`
	ResetCount    int64    `json:"reset_count"`
	LastAdvanceID *string  `json:"last_advance_id"`
}

// SnapshotNativeResearchOffers returns an owned ordinary-state observation;
// visibility is responsible for calling it ONLY for the current viewer's nation.
func SnapshotNativeResearchOffers(nation Nation) *NativeResearchOfferCache {
	return cloneNativeResearchOffers(nation.ResearchOffers)
}

func (cache *NativeResearchOfferCache) UnmarshalJSON(raw []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return fmt.Errorf("native research cache must be an object")
	}
	fields := map[string]json.RawMessage{}
	for decoder.More() {
		keyToken, err := decoder.Token()
		if err != nil {
			return err
		}
		key, ok := keyToken.(string)
		if !ok {
			return fmt.Errorf("invalid native research cache field")
		}
		if _, exists := fields[key]; exists {
			return fmt.Errorf("duplicate native research cache field")
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return err
		}
		fields[key] = value
	}
	if _, err := decoder.Token(); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("trailing native research cache")
	}
	for _, key := range []string{"version", "ages", "offered", "just_enabled", "reset_count", "last_advance_id"} {
		value, present := fields[key]
		if !present || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("missing/null native research cache field")
		}
	}
	for _, key := range []string{"ages", "offered"} {
		array := json.NewDecoder(bytes.NewReader(fields[key]))
		token, err := array.Token()
		if err != nil || token != json.Delim('[') {
			return fmt.Errorf("native research cache slots must be arrays")
		}
		for array.More() {
			value, err := array.Token()
			if err != nil {
				return err
			}
			if key == "ages" {
				age, ok := value.(float64)
				if !ok || age < 0 || age > rules.MaxResearchOfferAge || math.Trunc(age) != age {
					return fmt.Errorf("invalid/null native research age slot")
				}
			} else if _, ok := value.(bool); !ok {
				return fmt.Errorf("invalid/null native research offered slot")
			}
		}
	}
	type plain NativeResearchOfferCache
	var next plain
	body, _ := json.Marshal(fields)
	closed := json.NewDecoder(bytes.NewReader(body))
	closed.DisallowUnknownFields()
	if err := closed.Decode(&next); err != nil {
		return err
	}
	if next.Version != NativeResearchOfferCacheVersion || next.Ages == nil || next.Offered == nil || next.LastAdvanceID == nil || len(next.Ages) == 0 || len(next.Ages) > rules.MaxResearchOfferAdvances || len(next.Ages) != len(next.Offered) || next.ResetCount < 1 || next.ResetCount > math.MaxInt32 || next.JustEnabled < 0 || next.JustEnabled > len(next.Ages) {
		return fmt.Errorf("unsupported/incomplete native research cache")
	}
	*cache = NativeResearchOfferCache(next)
	return nil
}

func cloneNativeResearchOffers(cache *NativeResearchOfferCache) *NativeResearchOfferCache {
	if cache == nil {
		return nil
	}
	copy := *cache
	copy.Ages = append([]uint16(nil), cache.Ages...)
	copy.Offered = append([]bool(nil), cache.Offered...)
	if cache.LastAdvanceID != nil {
		id := *cache.LastAdvanceID
		copy.LastAdvanceID = &id
	}
	return &copy
}
func validateNativeResearchOffers(state State) error {
	return validateNativeResearchOffersPrepared(state, nil)
}

func validateNativeResearchOffersPrepared(state State, prepared *stateValidationRules) error {
	found := false
	for _, nation := range state.Nations {
		found = found || nation.ResearchOffers != nil
	}
	if !found {
		return nil
	}
	compiled, err := validationRuntime(state, prepared, true)
	if err != nil {
		return err
	}
	runtime := *compiled
	order, err := rules.OriginalResearchAdvanceOrder(runtime)
	if err != nil {
		return err
	}
	if state.RetailRNG == nil {
		return fmt.Errorf("native research offer cache requires ordinary original RNG")
	}
	ids := make(map[string]bool, len(order))
	for _, advance := range order {
		ids[advance.ID] = true
	}
	for _, nation := range state.Nations {
		cache := nation.ResearchOffers
		if cache == nil {
			continue
		}
		if cache.Version != NativeResearchOfferCacheVersion || len(cache.Ages) != len(order) || len(cache.Offered) != len(order) || cache.LastAdvanceID == nil || cache.ResetCount < 1 || cache.ResetCount > math.MaxInt32 || cache.JustEnabled < 0 || cache.JustEnabled > len(order) {
			return fmt.Errorf("unsupported/incomplete native research offer cache")
		}
		owned := make(map[string]bool, len(nation.Advances))
		for _, id := range nation.Advances {
			if !ids[id] {
				return fmt.Errorf("owned advance outside native offering DB")
			}
			owned[id] = true
		}
		if cache.ResetCount > 1 && *cache.LastAdvanceID == "" {
			return fmt.Errorf("native research reset missing actual acquired advance")
		}
		if *cache.LastAdvanceID != "" && !owned[*cache.LastAdvanceID] {
			return fmt.Errorf("native research cache reset advance is not owned")
		}
		for i, advance := range order {
			if cache.Ages[i] > rules.MaxResearchOfferAge || cache.Offered[i] && (cache.Ages[i] != 0 || owned[advance.ID]) {
				return fmt.Errorf("invalid native research offered bit/age/ownership")
			}
		}
	}
	return nil
}

// InitializePlayerResearchOffers is an explicit NEW-CONSTRUCTOR boundary, not a
// load/turn/controller callback. Caller supplies the actual source last-granted
// advance (or a nonnil explicitly empty value) and source player callback order;
// neither can be inferred from canonical ID sorting. It does not activate itself
// merely because a constant was imported. Each successful actor consumes the
// existing canonical global RNG and owns no IDs/events/resources or AI work.
func InitializePlayerResearchOffers(ctx context.Context, state State, playerID string, lastAdvanceID *string) (State, error) {
	if ctx == nil {
		return State{}, fmt.Errorf("research offer initialization requires context")
	}
	if err := ctx.Err(); err != nil {
		return State{}, err
	}
	runtime, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	if err != nil {
		return State{}, err
	}
	if runtime.ResearchOffers == nil {
		return state, nil
	}
	if err := ValidateState(state); err != nil {
		return State{}, err
	}
	player, known := playerByID(&state, playerID)
	if !known || player.Lifecycle != PlayerActive {
		return State{}, fmt.Errorf("native research initialization needs active owner")
	}
	nation := nationForID(&state, player.NationID)
	if nation == nil {
		return State{}, fmt.Errorf("native research owner nation unavailable")
	}
	if lastAdvanceID == nil {
		return State{}, fmt.Errorf("native initial last advance is unknown")
	}
	if nation.ResearchOffers != nil {
		if nation.ResearchOffers.ResetCount != 1 || nation.ResearchOffers.LastAdvanceID == nil || *nation.ResearchOffers.LastAdvanceID != *lastAdvanceID {
			return State{}, fmt.Errorf("native research initialization cannot rebind historical cache")
		}
		return state, nil
	}
	if state.Revision != 0 || state.EventSequence != 0 || state.Phase.Turn != 1 || len(state.Cities) != 0 || state.RetailRNG == nil {
		return State{}, fmt.Errorf("native research offers require explicit fresh constructor state/RNG")
	}
	for _, existing := range state.Nations {
		if existing.ResearchProgress != 0 || existing.ResearchGoalID != "" {
			return State{}, fmt.Errorf("native research offers cannot replace earned/goal progress")
		}
	}
	candidate, err := canonicalClone(state)
	if err != nil {
		return State{}, err
	}
	actor := nationForID(&candidate, player.NationID)
	frame, order, err := nativeResearchOfferInput(*actor, runtime, make([]uint16, len(runtime.Advances)), *lastAdvanceID)
	if err != nil {
		return State{}, err
	}
	result, err := rules.ResetResearchOffers(ctx, frame, func(bound int) (int, error) { return candidate.RetailRNG.Next(bound), nil })
	if err != nil {
		return State{}, err
	}
	id := *lastAdvanceID
	actor.ResearchOffers = &NativeResearchOfferCache{Version: NativeResearchOfferCacheVersion, Ages: result.Ages, Offered: result.Offered, JustEnabled: result.JustEnabled, ResetCount: 1, LastAdvanceID: &id}
	actor.ResearchTargetID = ""
	for i, offered := range result.Offered {
		if offered {
			actor.ResearchTargetID = order[i].ID
			break
		}
	}
	if err := ctx.Err(); err != nil {
		return State{}, err
	}
	if err := ValidateState(candidate); err != nil {
		return State{}, err
	}
	return candidate, nil
}
func nativeResearchOfferInput(nation Nation, runtime rules.RuntimeRules, ages []uint16, lastAdvanceID string) (rules.ResearchOfferInput, []rules.RuntimeAdvanceDefinition, error) {
	var zero rules.ResearchOfferInput
	order, err := rules.OriginalResearchAdvanceOrder(runtime)
	if err != nil {
		return zero, nil, err
	}
	index := make(map[string]int, len(order))
	for i, advance := range order {
		index[advance.ID] = i
	}
	frame := rules.ResearchOfferInput{Advances: make([]rules.ResearchOfferAdvance, len(order)), Ages: ages, MinChoices: runtime.ResearchOffers.MinimumChoices, JustGot: -1}
	if lastAdvanceID != "" {
		ordinal, known := index[lastAdvanceID]
		if !known || !containsString(nation.Advances, lastAdvanceID) {
			return zero, nil, fmt.Errorf("native just-acquired advance is unknown/not owned")
		}
		frame.JustGot = ordinal
	}
	owned := make(map[string]bool, len(nation.Advances))
	for _, id := range nation.Advances {
		if _, known := index[id]; !known {
			return zero, nil, fmt.Errorf("owned advance outside native offering DB")
		}
		owned[id] = true
	}
	for i, advance := range order {
		record := rules.ResearchOfferAdvance{ID: advance.ID, Owned: owned[advance.ID], AgeAllowed: !runtime.NetworkGame || !advanceBeyondEndAge(advance, runtime), ModAllowed: true}
		for _, id := range advance.Prerequisites {
			ordinal, known := index[id]
			if !known {
				return zero, nil, fmt.Errorf("native offering prerequisite outside DB")
			}
			record.Prerequisites = append(record.Prerequisites, ordinal)
		}
		frame.Advances[i] = record
	}
	return frame, order, nil
}

func nativeResearchOffered(nation Nation, runtime rules.RuntimeRules, id string) bool {
	if nation.ResearchOffers == nil {
		return false
	}
	advance, known := runtime.Advance(id)
	if !known || advance.SourceIndex < 1 || advance.SourceIndex > len(nation.ResearchOffers.Offered) {
		return false
	}
	return nation.ResearchOffers.Offered[advance.SourceIndex-1]
}

// SetHasAdvance always clears the acquired bit. Player::SetHasAdvance resets
// the whole offering ONLY when the acquired advance was the current research;
// unrelated gifts/steals must not age the cache or consume pruning RNG.
func recordNativeResearchDiscovery(state *State, nation *Nation, runtime *rules.RuntimeRules, id string) error {
	if nation == nil || nation.ResearchOffers == nil {
		return nil
	}
	if runtime == nil || runtime.ResearchOffers == nil || state.RetailRNG == nil {
		return fmt.Errorf("native discovery missing pinned profile/RNG")
	}
	cache := nation.ResearchOffers
	order, err := rules.OriginalResearchAdvanceOrder(*runtime)
	if err != nil {
		return err
	}
	ordinal := -1
	for i, advance := range order {
		if advance.ID == id {
			ordinal = i
			break
		}
	}
	if ordinal < 0 || ordinal >= len(cache.Offered) || !containsString(nation.Advances, id) {
		return fmt.Errorf("native discovery outside owned offering DB")
	}
	if nation.ResearchTargetID != id {
		cache.Offered[ordinal] = false
		return nil
	}
	if cache.ResetCount == math.MaxInt32 {
		return fmt.Errorf("native research reset counter exhausted")
	}
	frame, _, err := nativeResearchOfferInput(*nation, *runtime, cache.Ages, id)
	if err != nil {
		return err
	}
	result, err := rules.ResetResearchOffers(context.Background(), frame, func(bound int) (int, error) { return state.RetailRNG.Next(bound), nil })
	if err != nil {
		return err
	}
	last := id
	nation.ResearchOffers = &NativeResearchOfferCache{Version: NativeResearchOfferCacheVersion, Ages: result.Ages, Offered: result.Offered, JustEnabled: result.JustEnabled, ResetCount: cache.ResetCount + 1, LastAdvanceID: &last}
	return nil
}
