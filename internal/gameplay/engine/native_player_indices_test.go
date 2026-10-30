package engine

import (
	"bytes"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativePlayerIndexFixture(t *testing.T) State {
	t.Helper()
	state := nativeResearchOfferFixture(t)
	r := mustNativeGoalRules(t, state)
	r.PlayerIndexVersion = rules.OriginalPlayerIndexVersion
	raw, hash, err := rules.CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	return state
}
func TestNativePlayerIndicesExplicitCreationOrderNotCanonicalIDControllerOrColor(t *testing.T) {
	state := nativePlayerIndexFixture(t)
	before, _ := CanonicalStateJSON(state)
	next, err := InitializeNativePlayerIndices(state, []string{"player-b", "player-a"})
	if err != nil {
		t.Fatal(err)
	}
	a, _ := playerByIDValue(next, "player-a")
	b, _ := playerByIDValue(next, "player-b")
	if a.NativeIndex == nil || *a.NativeIndex != 2 || b.NativeIndex == nil || *b.NativeIndex != 1 {
		t.Fatal("source player creation order became lexical/color/controller order", a, b)
	}
	after, _ := CanonicalStateJSON(state)
	if !bytes.Equal(before, after) {
		t.Fatal("native index initialization mutated caller state")
	}
	raw, _ := CanonicalStateJSON(next)
	loaded, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	again, err := InitializeNativePlayerIndices(loaded, []string{"player-b", "player-a"})
	if err != nil {
		t.Fatal(err)
	}
	repeated, _ := CanonicalStateJSON(again)
	if !bytes.Equal(raw, repeated) {
		t.Fatal("restart reindexed actors")
	}
	if _, err := InitializeNativePlayerIndices(loaded, []string{"player-a", "player-b"}); err == nil {
		t.Fatal("source player identity rebound to another creation order")
	}
	// Lifecycle/controller changes retain political slot; source gaps are not
	// closed by canonical player sorting, disconnect, death or takeover.
	player, _ := playerByID(&loaded, "player-b")
	player.Controller = ControllerAI
	player.Lifecycle = PlayerLeft
	a, _ = playerByIDValue(loaded, "player-a")
	if *a.NativeIndex != 2 {
		t.Fatal("other actor elimination collapsed native gap")
	}
	normalized := cloneStateForNormalization(next)
	player, _ = playerByID(&normalized, "player-a")
	*player.NativeIndex = 9
	original, _ := playerByIDValue(next, "player-a")
	if *original.NativeIndex != 2 {
		t.Fatal("native player index pointer aliased normalization clone")
	}
}
func TestNativePlayerIndicesUnknownLegacyCannotMigrateAndMalformedSlotsReject(t *testing.T) {
	for _, kind := range []string{"missing", "duplicate", "unknown", "late"} {
		t.Run(kind, func(t *testing.T) {
			state := nativePlayerIndexFixture(t)
			order := []string{"player-b", "player-a"}
			switch kind {
			case "missing":
				order = order[:1]
			case "duplicate":
				order[1] = "player-b"
			case "unknown":
				order[1] = "other"
			case "late":
				state.Revision = 1
			}
			if _, err := InitializeNativePlayerIndices(state, order); err == nil {
				t.Fatal("incomplete/late source roster silently assigned", kind)
			}
		})
	}
	state := nativePlayerIndexFixture(t)
	state, err := InitializeNativePlayerIndices(state, []string{"player-b", "player-a"})
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"zero", "duplicate", "negative", "overflow", "unpinned"} {
		t.Run(kind, func(t *testing.T) {
			changed, err := canonicalClone(state)
			if err != nil {
				t.Fatal(err)
			}
			a, _ := playerByID(&changed, "player-a")
			switch kind {
			case "zero":
				*a.NativeIndex = 0
			case "duplicate":
				*a.NativeIndex = 1
			case "negative":
				*a.NativeIndex = -1
			case "overflow":
				*a.NativeIndex = 32
			case "unpinned":
				r := mustNativeGoalRules(t, changed)
				r.PlayerIndexVersion = ""
				raw, hash, err := rules.CanonicalRuntimeDefinitions(r)
				if err != nil {
					t.Fatal(err)
				}
				changed.Rules.Definitions = raw
				changed.Rules.ContentHash = hash
			}
			if err := ValidateState(changed); err == nil {
				t.Fatal("invalid/unpinned native political index admitted", kind)
			}
		})
	}
}
