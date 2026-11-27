package engine

import (
	"bytes"
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
)

func TestParticipantSectionJournal(t *testing.T) {
	s := richState()
	s.Rules.Definitions = []byte("null")
	rng := ctp2rng.New(42)
	s.RetailRNG = &rng
	var seq BatchSnapshotSequence
	prepare := func(base *BatchStateSnapshot, clean bool) *BatchStateSnapshot {
		t.Helper()
		writes := participantPublication{base: base, retailDrawn: !clean}
		snap, e := seq.prepare(s, &writes)
		if e != nil {
			t.Fatal(e)
		}
		got, e := snap.CanonicalJSON()
		want, _ := CanonicalStateJSON(s)
		if e != nil || !bytes.Equal(got, want) {
			t.Fatal("cold canonical differs", e)
		}
		return snap
	}
	first := prepare(nil, true)
	same := prepare(first, true)
	if first.sections["rules"] == nil || first.sections["rules"] != same.sections["rules"] {
		t.Fatal("unchanged rules rewritten")
	}
	rng.Raw()
	changed := prepare(same, false)
	if same.sections["retail_rng"] == changed.sections["retail_rng"] {
		t.Fatal("draw reused RNG section")
	}
	if same.sections["rules"] != changed.sections["rules"] {
		t.Fatal("draw rewrote rules")
	}
	s.Rules.Version += "-changed"
	cold, e := seq.Prepare(s)
	if e != nil {
		t.Fatal(e)
	}
	coldWire, wireErr := cold.CanonicalJSON()
	want, wantErr := CanonicalStateJSON(s)
	if wireErr != nil || wantErr != nil || !bytes.Equal(coldWire, want) || len(cold.sections) != 0 {
		t.Fatal("borrowed write inherited sections", e)
	}
}

func TestParticipantSectionJournalDetachesOnReadNotPreparation(t *testing.T) {
	s := richState()
	s.Generation = &GenerationMetadata{GeneratorVersion: "immutable"}
	var seq BatchSnapshotSequence
	a, e := seq.prepare(s, &participantPublication{})
	if e != nil {
		t.Fatal(e)
	}
	next, e := a.ReadOwned()
	if e != nil {
		t.Fatal(e)
	}
	b, e := seq.prepare(next, &participantPublication{base: a})
	if e != nil {
		t.Fatal(e)
	}
	if b.state.Generation != a.state.Generation {
		t.Fatal("recopied already normalized classified branch")
	}
	out, e := b.ReadOwned()
	if e != nil {
		t.Fatal(e)
	}
	out.Generation.GeneratorVersion = "escaped"
	if a.state.Generation.GeneratorVersion != "immutable" {
		t.Fatal("reader mutated private publication")
	}
}

// Exercise the writer-issued draw count across the real Apply, including its
// continuation check. No command classification is supplied to preparation.
func TestParticipantSectionJournalVerifiedDrawAndRejection(t *testing.T) {
	s := task11State()
	rng := ctp2rng.New(42)
	s.RetailRNG = &rng
	var seq BatchSnapshotSequence
	base, e := seq.prepare(s, &participantPublication{})
	if e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	decision := func() *LockedNativeDecision {
		root, e := base.ReadOwned()
		if e != nil {
			t.Fatal(e)
		}
		return &LockedNativeDecision{frontier: base, root: root, writer: &LockedActorWriter{}, policy: func(context.Context, State) ProjectedNativePolicy { return nil }}
	}
	cmd := Command{SchemaVersion: CommandSchemaV1, ID: "draw", ActorPlayerID: "player-a", Type: CommandStealTechnology, Payload: mustPayload(t, SpecialActionPayload{UnitID: "agent", CityID: "target-city"})}
	var journal LockedParticipantPublication
	apply := func() (State, []Event, Result, error) {
		d := decision()
		sources := fixtureSources()
		return journal.recordApply(ctx, d, sources, func() (State, []Event, Result, error) { return d.Apply(ctx, s.Fog, cmd, s.Rules, sources) })
	}
	next, _, _, e := apply()
	if e != nil {
		t.Fatal(e)
	}
	if next.RetailRNG.Calls == s.RetailRNG.Calls || journal.writes == nil || !journal.writes.retailDrawn {
		t.Fatal("lost actual RNG write")
	}
	snap, e := journal.PrepareObserved(&seq, next.Fog)
	if e != nil {
		t.Fatal(e)
	}
	if snap.sections["retail_rng"] == nil || snap.sections["retail_rng"] == base.sections["retail_rng"] {
		t.Fatal("dirty RNG reused")
	}
	raw, e := snap.CanonicalJSON()
	want, ce := CanonicalStateJSON(next)
	if e != nil || ce != nil || !bytes.Equal(raw, want) {
		t.Fatal("draw differs from cold", e, ce)
	}
	if snap, e = journal.PrepareObserved(&seq, next.Fog); snap != nil || e == nil {
		t.Fatal("reused consumed writes")
	}
	cmd.Payload = []byte(`{}`)
	if _, _, _, e = apply(); e == nil {
		t.Fatal("expected invalid target")
	}
	if snap, e = journal.PrepareObserved(&seq, nil); snap != nil || e == nil {
		t.Fatal("published after rejection")
	}
}
