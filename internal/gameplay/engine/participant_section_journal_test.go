package engine

import (
	"bytes"
	"context"
	"reflect"
	"testing"
	"time"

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
	s.Fog = []FogObservation{{PlayerID: "player-a", TileID: "a", Turn: 1}}
	s.Generation = &GenerationMetadata{GeneratorVersion: "setup"}
	rng := ctp2rng.New(42)
	s.RetailRNG = &rng
	var seq BatchSnapshotSequence
	base, e := seq.prepare(s, &participantPublication{})
	if e != nil {
		t.Fatal(e)
	}
	priorWorld, published, err := base.PublicationWorld()
	if err != nil || published == nil {
		t.Fatal("no published predecessor", err)
	}
	base = published.Frontier()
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
	// An observer replacing Fog with [] creates different local and stored forms.
	next.Fog = []FogObservation{}
	snap, e := journal.PrepareObserved(&seq, next.Fog)
	if e != nil {
		t.Fatal(e)
	}
	if snap.sections["retail_rng"] == nil || snap.sections["retail_rng"] == base.sections["retail_rng"] {
		t.Fatal("dirty RNG reused")
	}
	checkParticipantSuccessorRead(t, base, snap, next)
	if snap, e = journal.PrepareObserved(&seq, next.Fog); snap != nil || e == nil {
		t.Fatal("reused consumed writes")
	}
	// Leave an acceptance pending: rejection must clear it rather than
	// expose that earlier command through the observation writer.
	if _, _, _, e = apply(); e != nil {
		t.Fatal(e)
	}
	cmd.Payload = []byte(`{}`)
	coldRoot, e := DecodeCanonicalStateJSON(priorWorld.Bytes())
	if e != nil {
		t.Fatal(e)
	}
	_, _, _, coldErr := Apply(coldRoot, cmd, coldRoot.Rules, fixtureSources())
	if _, _, _, e = apply(); coldErr == nil || e == nil || e.Error() != coldErr.Error() {
		t.Fatalf("invalid target: warm=%v, cold=%v", e, coldErr)
	}
	if snap, e = journal.PrepareObserved(&seq, nil); snap != nil || e == nil {
		t.Fatal("published after rejection")
	}
}

func checkParticipantSuccessorRead(t *testing.T, base, snap *BatchStateSnapshot, next State) {
	t.Helper()
	world, successor, e := snap.PublicationWorldFrom(base)
	if e != nil || successor == nil {
		t.Fatal("no typed successor", e)
	}
	frontier := successor.Frontier()
	if sec := base.sections["generation"]; sec == nil || frontier.sections["generation"] != sec {
		t.Fatal("successor did not inherit generation")
	}
	raw := world.Bytes()
	cold, e := DecodeCanonicalStateJSON(raw)
	if e != nil {
		t.Fatal(e)
	}
	local, e := snap.ReadOwned()
	if e != nil || local.Fog == nil || cold.Fog != nil {
		t.Fatal("fixture did not distinguish local and storage fog", e)
	}
	warm, e := frontier.ReadOwned()
	if e != nil || !reflect.DeepEqual(warm, cold) {
		t.Fatal("journal-bearing typed read differs from full decode", e)
	}
	want, ce := CanonicalStateJSON(next)
	if ce != nil || !bytes.Equal(raw, want) {
		t.Fatal("draw differs from cold", ce)
	}
}

func TestParticipantSectionJournalInvalidPreparation(t *testing.T) {
	s := richState()
	s.Rules.Definitions = []byte("null")
	seed, err := new(BatchSnapshotSequence).prepare(s, &participantPublication{})
	if err != nil {
		t.Fatal(err)
	}
	world, typed, err := seed.PublicationWorld()
	if err != nil || typed == nil {
		t.Fatal("no predecessor", err)
	}
	base := typed.Frontier()
	if base.sections["rules"] == nil {
		t.Fatal("fixture needs inheritable rules")
	}
	for _, tc := range []struct {
		name, first string
		corrupt     func(*State)
	}{
		{"inherited pin before revision", "rules pin requires version and SHA-256 content hash", func(s *State) { s.Rules.Version = ""; s.Revision = -1 }},
		{"revision before turn mode", "revision, event sequence, and turn must be nonnegative", func(s *State) { s.Revision = -1; s.Phase.Mode = "broken" }},
		{"late audit encode", "json: error calling MarshalJSON for type time.Time: Time.MarshalJSON: year outside of range [0,9999]", func(s *State) { s.Audit.UpdatedAt = time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			warm, err := base.ReadOwned()
			if err != nil {
				t.Fatal(err)
			}
			cold, err := DecodeCanonicalStateJSON(world.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			tc.corrupt(&warm)
			tc.corrupt(&cold)
			_, want := CanonicalStateJSON(cold)
			if want == nil || want.Error() != tc.first {
				t.Fatalf("cold first error = %v, want %q", want, tc.first)
			}
			// Inject invalid state at the preparation boundary: a predecessor identity
			// is not permission to bypass validation or retain a failed publication.
			journal := LockedParticipantPublication{accepted: &warm, writes: &participantPublication{base: base}}
			// A rejected attempt must not commit the sequence's candidate rows either.
			seq := BatchSnapshotSequence{matching: map[string]matchingWireRow{"prior": {wire: []byte(`{"digest":"prior"}`)}}}
			snap, got := journal.PrepareObserved(&seq, warm.Fog)
			if snap != nil || got == nil || got.Error() != want.Error() {
				t.Fatalf("warm first error = %v, want %v (snapshot present: %t)", got, want, snap != nil)
			}
			if _, retained := seq.matching["prior"]; !retained {
				t.Fatal("failed preparation replaced committed matching rows")
			}
			if journal.accepted != nil || journal.writes != nil {
				t.Fatal("failed preparation retained participant journal")
			}
			if snap, err := journal.PrepareObserved(&seq, nil); snap != nil || err == nil {
				t.Fatal("failed participant publication can be retried")
			}
		})
	}
}
