package engine

import (
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func TestNativeLateRuinBirthInitializesRealArmyAndContinuingLifecycle(t *testing.T) {
	state := nativeLatePhysicalBirthFixture(t, func(rt *rules.RuntimeRules) {
		rt.NativeArmyRosterVersion = rules.NativeArmyRosterVersion
		rt.NativePhysicalQueueVersion = rules.NativePhysicalQueueVersion
		rt.NativeTransitVersion = rules.NativeTransitVersion
	})
	body, _ := json.Marshal(map[string]any{"unit_id": "traveller", "path": []string{fmtTile(1, 1)}})
	next, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "source-late-full-physical-birth", ActorPlayerID: "human", Type: CommandMoveUnit, Payload: body}, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	const actor = "actual-managed-neutral"
	armies, err := SourceActorArmyRoster(next, actor)
	if err != nil || len(armies) != 1 {
		t.Fatal("not actual singleton army birth", armies, err)
	}
	cursor, err := OwnNativeLifecycleCursor(next, actor)
	if err != nil || cursor == nil || cursor.LastMutation != 0 || len(cursor.Baseline.UnitIDs) != 1 || cursor.Baseline.BirthRevision != 42 || cursor.Baseline.BirthSequence != 71 {
		t.Fatal("late true baseline not captured after real appends", cursor, err)
	}
	inWormhole, err := SourceUnitInWormhole(next, cursor.Baseline.UnitIDs[0])
	if err != nil || inWormhole {
		t.Fatal(inWormhole, err)
	}
	raw, err := CanonicalStateJSON(next)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeCanonicalStateJSON(raw); err != nil {
		t.Fatal(err)
	}
}
