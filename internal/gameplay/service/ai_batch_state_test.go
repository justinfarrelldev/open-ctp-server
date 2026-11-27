package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/service/internal/batchowner"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestPrivateBatchReadsTypedRevisionWithoutSerializedWorld(t *testing.T) {
	s := testState()
	s.Revision = 9
	frontier, err := engine.PrepareBatchStateSnapshot(s)
	if err != nil {
		t.Fatal(err)
	}
	b := &aiCommandBatch{aggregate: store.Aggregate{GameID: 44, Revision: 9}, frontier: frontier}
	g := NewAIGateway(&Service{store: store.New(nil), batch: b})
	got, e := g.readAIState(context.Background(), 44, "account-7")
	if e != nil {
		t.Fatal(e)
	}
	if got.Revision != 9 {
		t.Fatal("wrong revision")
	}
	got.Players[0].ID = "changed"
	second, err := b.readOwned(44)
	if err != nil {
		t.Fatal(err)
	}
	if second.Players[0].ID == "changed" {
		t.Fatal("borrowed authoritative state")
	}
	b.aggregate.Revision++
	if _, err := g.readAIState(context.Background(), 44, "account-7"); err == nil {
		t.Fatal("stale typed frontier")
	}
}

func TestBatchFrontierChecksIdentitySequenceAndCancellation(t *testing.T) {
	s := privateWorkState()
	s.EventSequence = 7
	snap, err := engine.PrepareBatchStateSnapshot(s)
	if err != nil {
		t.Fatal(err)
	}
	b := aiCommandBatch{frontier: snap, aggregate: store.Aggregate{GameID: 44, LastEventSequence: 7}}
	if _, err = b.readOwned(45); err == nil {
		t.Fatal("accepted foreign request")
	}
	b.aggregate.GameID = 45
	if _, err = b.readOwned(45); err == nil {
		t.Fatal("accepted foreign controller")
	}
	b.aggregate.GameID = 44
	b.aggregate.LastEventSequence--
	if _, err = b.readOwned(44); err == nil {
		t.Fatal("accepted stale event sequence")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	g := NewAIGateway(&Service{store: store.New(nil), batch: &b})
	if _, err = g.readAIState(ctx, 44, "account-7"); !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation lost", err)
	}
}

// Compare the service reader, not just the engine copier: inserting another
// admission pass anywhere in readOwned must not silently reclaim this saving.
func TestBatchFrontierReadAvoidsWholeValidation(t *testing.T) {
	s := testState()
	for i := 0; i < 256; i++ {
		s.Tiles = append(s.Tiles, engine.Tile{ID: fmt.Sprint(i), X: i, Terrain: engine.TerrainPlains})
	}
	snap, err := engine.PrepareBatchStateSnapshot(s)
	if err != nil {
		t.Fatal(err)
	}
	b := aiCommandBatch{frontier: snap, aggregate: store.Aggregate{GameID: 44}}
	measure := func(f func() error) float64 {
		return testing.AllocsPerRun(5, func() {
			if err := f(); err != nil {
				t.Fatal(err)
			}
		})
	}
	validation := measure(func() error { return engine.ValidateState(s) })
	old := measure(func() error { _, err := engine.CloneCanonicalState(s); return err })
	batch := measure(func() error { _, err := b.readOwned(44); return err })
	if old-batch < validation/2 {
		t.Fatalf("batch read %.0f allocations vs validating clone %.0f (validation alone %.0f)", batch, old, validation)
	}
}

func TestBatchSubmissionTakesOriginalOnce(t *testing.T) {
	s := privateWorkState()
	snap, err := engine.PrepareBatchStateSnapshot(s)
	if err != nil {
		t.Fatal(err)
	}
	b := aiCommandBatch{frontier: snap, aggregate: store.Aggregate{GameID: 44}}
	original, err := b.readOwned(44)
	if err != nil {
		t.Fatal(err)
	}
	hint := new(engine.LockedNativeDecision)
	b.submissionRead = &batchFrontierRead{frontier: snap, state: original, decision: hint}
	got, err := b.takeSubmissionRead(44)
	if err != nil || got.decision != hint || &got.state.Players[0] != &original.Players[0] {
		t.Fatal("copied original submission read", err)
	}
	got.state.Players[0].ID = "changed"
	again, err := b.takeSubmissionRead(44)
	if err != nil || again.decision != nil || again.state.Players[0].ID == "changed" {
		t.Fatal("reused consumed read", err)
	}
	b.submissionRead = &batchFrontierRead{frontier: snap, state: original, decision: hint}
	b.frontier, err = engine.PrepareBatchStateSnapshot(s)
	if err != nil {
		t.Fatal(err)
	}
	again, err = b.takeSubmissionRead(44)
	if err != nil || again.decision != nil || again.state.Players[0].ID == "changed" {
		t.Fatal("same revision but different frontier", err)
	}
	b.submissionRead = &batchFrontierRead{frontier: b.frontier, state: again.state}
	if _, err = b.takeSubmissionRead(45); err == nil {
		t.Fatal("foreign scope")
	}
	b.submissionRead = &batchFrontierRead{frontier: b.frontier, state: again.state}
	b.aggregate.LastEventSequence++
	if _, err = b.takeSubmissionRead(44); err == nil {
		t.Fatal("stale frontier")
	}
	b.aggregate.LastEventSequence--
	b.frontier = nil
	b.submissionRead = &batchFrontierRead{state: again.state}
	if _, err = b.takeSubmissionRead(44); err == nil {
		t.Fatal("execution without an admitted frontier")
	}
}

// Supply a captured canonical frontier with a due native AI, not a synthetic
// planner witness. In particular, dispatch may change the trial's scheduler
// and RNG without advancing its public revision or event cursor.
func TestCapturedNativeBatchSubmissionRead(t *testing.T) {
	path := os.Getenv("CTP_NATIVE_BATCH_CAPTURE")
	if path == "" {
		t.Skip("set CTP_NATIVE_BATCH_CAPTURE to a due native AI frontier")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := engine.DecodeBatchStateSnapshot(raw)
	if err != nil {
		t.Fatal(err)
	}
	want, err := snap.ReadOwned()
	if err != nil {
		t.Fatal(err)
	}
	gameID := want.AIControl.GameID
	due := dueAIPlayersForState(gameID, want)
	if len(due) != 1 {
		t.Fatalf("expected one due AI, got %v", due)
	}
	b := &aiCommandBatch{aggregate: store.Aggregate{GameID: gameID, Revision: want.Revision, LastEventSequence: want.EventSequence}, frontier: snap}
	svc, _ := newMockService(t)
	svc.batch = b
	input, err := NewAIGateway(svc).ControllerInput(context.Background(), gameID, due[0].PlayerID)
	if err != nil {
		t.Fatal(err)
	}
	if b.submissionRead == nil {
		t.Fatal("successful native plan discarded the original read")
	}
	input.Projection.Players[0].ID = "changed"
	input.Projection.OwnNativeParticipant.PlayerID = "changed"
	if input.Work != nil {
		input.Work.Data[0] ^= 0xff
	}
	got, err := b.takeSubmissionRead(gameID)
	if err != nil || !reflect.DeepEqual(got.state, want) {
		t.Fatal("planning or returned input changed the execution root", err)
	}
}

func TestLockedNativeDecisionRequiresPrivatePolicy(t *testing.T) {
	bg := context.Background()
	sources := engine.Sources{}
	if !canDecideNative(bg, sources) {
		t.Fatal("built-in chooser remained cold")
	}
	if canDecideNative(context.WithValue(bg, struct{}{}, true), sources) {
		t.Fatal("borrowed context enabled continuation")
	}
	sources.PrepareNativePolicyResult = func(engine.State, engine.NativeParticipantProgressRequest) (*engine.NativePolicyFactoryResult, error) {
		panic("injected")
	}
	if canDecideNative(bg, sources) {
		t.Fatal("injected policy result enabled continuation")
	}
	sources = engine.Sources{PrepareNativeParticipantProgress: func(engine.State, engine.NativeParticipantProgressRequest) (*engine.NativeParticipantProgressAdmission, error) {
		panic("injected")
	}}
	if canDecideNative(bg, sources) {
		t.Fatal("injected progress factory enabled continuation")
	}
	sources = engine.Sources{}
	sources.VerifyAIEvidence = func(engine.AIEvidenceRequest) error { return nil }
	if canDecideNative(bg, sources) {
		t.Fatal("borrowed evidence callback enabled continuation")
	}
}

func capturedLockedDecisionRoot(t *testing.T) engine.State {
	t.Helper()
	path := os.Getenv("CTP_NATIVE_BATCH_CAPTURE")
	if path == "" {
		t.Skip("set CTP_NATIVE_BATCH_CAPTURE to PG97")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s, err := engine.DecodeCanonicalStateJSON(raw)
	if err != nil || s.Revision != 97 {
		t.Fatal("expected PG97", err)
	}
	return s
}

func TestCapturedLockedDecisionRejectsStaleWork(t *testing.T) {
	s := capturedLockedDecisionRoot(t)
	actor := s.Phase.ActivePlayerOrder[s.Phase.ActivePlayerIndex]
	ctx := context.Background()
	svc, _ := newMockService(t)
	var writer engine.LockedActorWriter
	if p, err := writer.DecideLockedNativeCommand(ctx, batchowner.Owner{}, nil, s, actor, svc.sources, projectedNativePolicy); p.Decision != nil || p.Quiescent != nil || !errors.Is(err, engine.ErrNativeSourceFrameUnavailable) {
		t.Fatal("minted decision without service ownership", err)
	}
	frontier, err := engine.PrepareBatchStateSnapshot(s)
	if err != nil {
		t.Fatal(err)
	}
	read, err := frontier.ReadOwned()
	if err != nil {
		t.Fatal(err)
	}
	before, err := frontier.ReadOwned()
	if err != nil {
		t.Fatal(err)
	}
	p, err := writer.DecideLockedNativeCommand(ctx, batchowner.Locked(), frontier, read, actor, svc.sources, projectedNativePolicy)
	cmd, d := p.Command, p.Decision
	if err != nil || cmd == nil || d == nil {
		t.Fatal("no owned decision", err)
	}
	root, err := d.PreCommandRoot(batchowner.Locked())
	if err != nil || !reflect.DeepEqual(root, before) {
		t.Fatal("planning changed raw apply root", err)
	}
	cmd.AI.ExpectedSequence++
	cold := svc.sources
	cold.VerifyAIEvidence = func(engine.AIEvidenceRequest) error { t.Fatal("evidence after stale work"); return nil }
	_, _, _, want := engine.ApplyProjectedNativeCommand(ctx, s, *cmd, s.Rules, cold, nil, projectedNativePolicy(ctx, s))
	_, _, _, got := d.ApplyLocked(ctx, batchowner.Locked(), s.Fog, *cmd, s.Rules, svc.sources, cold.VerifyAIEvidence)
	if want == nil || got == nil || got.Error() != want.Error() {
		t.Fatal("stale submission", want, got)
	}
	if _, _, _, err = d.Apply(ctx, s.Fog, *cmd, s.Rules, cold); !errors.Is(err, engine.ErrNativeSourceFrameUnavailable) {
		t.Fatal("reused rejected decision", err)
	}
	after, err := frontier.ReadOwned()
	if err != nil || !reflect.DeepEqual(after, before) {
		t.Fatal("rejected work changed snapshot", err)
	}
}

func TestCapturedLockedDecisionRepeatsLegacySliderAfterStateEscape(t *testing.T) {
	root := capturedLockedDecisionRoot(t)
	ctx := context.Background()
	svc, _ := newMockService(t)
	actor := root.Phase.ActivePlayerOrder[root.Phase.ActivePlayerIndex]
	var locked []engine.NativeSourceCallbackKind
	counted := func(ctx context.Context, s engine.State) engine.ProjectedNativePolicy {
		builtin := projectedNativePolicy(ctx, s)
		return func(actual engine.State, r engine.NativeParticipantProgressRequest) (*engine.NativePolicyFactoryResult, error) {
			if !r.IsNativeSourceReadPlan() {
				locked = append(locked, r.SourceCallback.Callback)
			}
			return builtin(actual, r)
		}
	}
	var writer engine.LockedActorWriter
	p, err := writer.DecideLockedNativeCommand(ctx, batchowner.Locked(), nil, root, actor, svc.sources, counted)
	cmd, d := p.Command, p.Decision
	if err != nil || cmd == nil || cmd.Type != engine.CommandSetSocialPolicy {
		t.Fatal("missing real slider decision", err)
	}
	s := svc.sources
	s.VerifyAIEvidence = func(engine.AIEvidenceRequest) error { return nil }
	next, _, _, err := d.Apply(ctx, root.Fog, *cmd, root.Rules, s)
	want := []engine.NativeSourceCallbackKind{engine.NativeSourceCallbackGovernment, engine.NativeSourceCallbackPublicWorks, engine.NativeSourceCallbackScience, engine.NativeSourceCallbackResearch, engine.NativeSourceCallbackMapAnalysis, engine.NativeSourceCallbackBeginReadiness, engine.NativeSourceCallbackBeginSliders}
	if err != nil || next.Revision != 98 || !reflect.DeepEqual(locked, want) {
		t.Fatalf("rev=%d cold execution policy calls=%v err=%v", next.Revision, locked, err)
	}
}

func capturedRootAndDecision(t *testing.T) (engine.State, engine.Sources, engine.LockedNativePlan) {
	t.Helper()
	root := capturedLockedDecisionRoot(t)
	ctx := context.Background()
	svc, _ := newMockService(t)
	actor := root.Phase.ActivePlayerOrder[root.Phase.ActivePlayerIndex]
	var writer engine.LockedActorWriter
	plan, err := writer.DecideLockedNativeCommand(ctx, batchowner.Locked(), nil, root, actor, svc.sources, projectedNativePolicy)
	if err != nil || plan.Decision == nil {
		t.Fatal("missing decision", err)
	}
	return root, svc.sources, plan
}

func TestCapturedLockedRootAdmissionChecksChangedFogBeforeCommand(t *testing.T) {
	root, sources, plan := capturedRootAndDecision(t)
	if _, err := plan.Decision.PreCommandRoot(batchowner.Owner{}); !errors.Is(err, engine.ErrNativeSourceFrameUnavailable) {
		t.Fatal("unowned visibility read", err)
	}
	got, err := visibility.UpdateLockedDecision(batchowner.Locked(), plan.Decision)
	if err != nil {
		t.Fatal(err)
	}
	want, err := visibility.Update(root)
	if err != nil || !reflect.DeepEqual(want.Fog, got.Fog) {
		t.Fatal("pre-command visibility changed", err)
	}
	got.Fog = []engine.FogObservation{{MapOverlays: &engine.NativeMapOverlaySnapshot{}}}
	cmd := *plan.Command
	cmd.AI.ExpectedSequence++
	_, _, _, err = plan.Decision.ApplyLocked(context.Background(), batchowner.Locked(), got.Fog, cmd, engine.RulesPin{}, sources, nil)
	if err == nil || err.Error() != "invalid source map overlay snapshot" {
		t.Fatal("changed root must fail before pin and CAS", err)
	}
	if _, err := plan.Decision.PreCommandRoot(batchowner.Locked()); !errors.Is(err, engine.ErrNativeSourceFrameUnavailable) {
		t.Fatal("consumed root", err)
	}
}

func TestCapturedLockedDecisionRechecksAfterUnrestrictedVerifier(t *testing.T) {
	root, sources, plan := capturedRootAndDecision(t)
	called := 0
	sources.VerifyAIEvidence = func(engine.AIEvidenceRequest) error { called++; root.Tiles[0].ID = ""; return nil }
	_, _, _, err := plan.Decision.ApplyLocked(context.Background(), batchowner.Locked(), root.Fog, *plan.Command, root.Rules, sources, nil)
	want := engine.ValidateState(root)
	if called != 1 || want == nil || err == nil || err.Error() != want.Error() {
		t.Fatal("post-verifier root admission", called, err, want)
	}
}

func TestCapturedLockedDecisionKeepsValidVerifierWrite(t *testing.T) {
	root, sources, plan := capturedRootAndDecision(t)
	const changed = "Changed by verifier"
	sources.VerifyAIEvidence = func(engine.AIEvidenceRequest) error { root.Cities[0].Name = changed; return nil }
	next, _, _, err := plan.Decision.ApplyLocked(context.Background(), batchowner.Locked(), root.Fog, *plan.Command, root.Rules, sources, nil)
	if err != nil || next.Cities[0].Name != changed {
		t.Fatal("lost valid post-verifier input", err)
	}
}

func TestLockedDecisionKeepsUnrestrictedVerifierWrite(t *testing.T) {
	ctx := context.Background()
	root := nativeSliderFixture(t)
	root.AIControl.OrdinaryBodyHistoryVersion = engine.AIOrdinaryBodyObservationVersion
	root.AIControl.EvidenceVerificationVersion = engine.AIEvidenceVerificationVersion
	svc, _ := newMockService(t)
	actor := root.Phase.ActivePlayerOrder[root.Phase.ActivePlayerIndex]
	var writer engine.LockedActorWriter
	plan, err := writer.DecideLockedNativeCommand(ctx, batchowner.Locked(), nil, root, actor, svc.sources, projectedNativePolicy)
	if err != nil || plan.Decision == nil || plan.Command == nil || plan.Command.Type != engine.CommandSetSocialPolicy {
		t.Fatal("expected a planned slider order", err)
	}
	const changed = "Verifier rename"
	calls := 0
	sources := svc.sources
	sources.VerifyAIEvidence = func(engine.AIEvidenceRequest) error {
		calls++
		root.Cities[0].Name = changed
		return nil
	}
	next, _, result, err := plan.Decision.ApplyLocked(ctx, batchowner.Locked(), root.Fog, *plan.Command, root.Rules, sources, nil)
	if err != nil || calls != 1 || result.CommandID != plan.Command.ID || next.Revision != root.Revision+1 {
		t.Fatalf("slider submission: calls=%d result=%+v revision=%d err=%v", calls, result, next.Revision, err)
	}
	if got := next.Cities[0].Name; got != changed {
		t.Fatalf("stale planning trial overwrote verifier rename: got %q", got)
	}
}
