package engine

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func scopeTiles() []Tile {
	return []Tile{{ID: "fixed", NativeCellObjects: &NativeCellObjects{Objects: make([]NativeCellObject, 18)}}}
}
func warmScopeTiles(t *testing.T, s *nativeSourceResolutionSession) {
	t.Helper()
	s.sources.actorWriter = new(LockedActorWriter)
	next, err := s.cloneTileReadTrial()
	if err != nil {
		t.Fatal(err)
	}
	*s.state = *next.state
	if s.tileReadLease == nil {
		t.Fatal("missing warm lease")
	}
}
func enlargeScopeInventory(s *nativeSourceResolutionSession) {
	p := s.state.Tiles[0].NativeCellObjects
	objects := make([]NativeCellObject, len(p.Objects), 40)
	copy(objects, p.Objects)
	p.Objects = objects
}
func assertScopeTileCodec(t *testing.T, s *nativeSourceResolutionSession) {
	t.Helper()
	cold, err := copyOwnedStateFields(*s.state)
	if err != nil {
		t.Fatal(err)
	}
	next, err := s.cloneTileReadTrial()
	if err != nil {
		t.Fatal(err)
	}
	assertPublishedSliceStorage(t, "Tiles", reflect.ValueOf(next.state.Tiles), reflect.ValueOf(cold.Tiles))
}

func TestActorTileScopeBorrowedReboundInCityInfluence(t *testing.T) {
	s := phaseTailSession(t)
	s.state.Tiles = scopeTiles()
	current := s.state.NativeSourceTurn.Events.Current
	current.Kind, current.Callback, current.SubjectID = NativeSourceEventCityInfluenceChanged, NativeSourceCallbackCityInfluenceChanged, "expired"
	warmScopeTiles(t, s)
	polled := false
	s.ctx = directorPublicationPoll{context.Background(), func() error {
		if !polled {
			polled = true
			enlargeScopeInventory(s)
			s.ctx = context.Background()
		}
		return nil
	}}
	if err := s.runCityInfluenceChangedEvent(); err != nil {
		t.Fatal(err)
	}
	if !polled {
		t.Fatal("missed borrowed poll")
	}
	cold, err := copyOwnedStateFields(*s.state)
	if err != nil {
		t.Fatal(err)
	}
	assertPublishedSliceStorage(t, "Tiles", reflect.ValueOf(s.state.Tiles), reflect.ValueOf(cold.Tiles))
}

func TestActorTileScopeFactoryKnownNone(t *testing.T) {
	s := unrankedMatchingFixture(t)
	s.state.Tiles = scopeTiles()
	warmScopeTiles(t, s)
	calls := 0
	s.sources.PrepareNativePolicyResult = func(state State, req NativeParticipantProgressRequest) (*NativePolicyFactoryResult, error) {
		calls++
		enlargeScopeInventory(s)
		return NewNativePolicyDecision(req, NativeParticipantPolicyKnownNone, nil)
	}
	admitted, err := requestNativeSourcePolicy(*s.state, s.actor, nil, s.runtime, s.sources, s.purpose)
	if err != nil || admitted == nil || calls != 1 {
		t.Fatal("factory handoff", err, calls)
	}
	assertScopeTileCodec(t, s)
}

func TestActorTileScopeFinishBeginToMotivationCopy(t *testing.T) {
	s := phaseTailSession(t)
	s.sources.actorWriter = new(LockedActorWriter)
	s.state.Tiles = append(scopeTiles(), Tile{ID: "\xff"})
	h := s.state.NativeSourceTurn
	h.Events.Queue = []NativeSourceEvent{{Kind: NativeSourceEventComputeMotivations, Actor: s.actor, Serial: h.Events.NextSerial, Turn: 1, PlayerRound: 1}}
	h.Events.NextSerial++
	var fork phasePolicyFork
	if err := s.runPrivateFIFOWith(privatePhaseTails, callbackNeedsAdmission, &fork); err != nil {
		t.Fatal(err)
	}
	// The dispatcher forwards this proof to ComputeMotivations' actual copier.
	fork.fixed = fork.publishedCopy
	cold, err := s.cloneTrial()
	if err != nil {
		t.Fatal(err)
	}
	next, err := s.cloneTrialWith(&fork)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(next.state, cold.state) {
		t.Fatal("next policy values changed")
	}
	assertPublishedSliceStorage(t, "Tiles", reflect.ValueOf(next.state.Tiles), reflect.ValueOf(cold.state.Tiles))
}

func TestActorTileScopeDelegatedPollAndRootRebind(t *testing.T) {
	for _, mode := range []string{"delegated", "root", "cancelled"} {
		t.Run(mode, func(t *testing.T) {
			s := phaseTailSession(t)
			s.state.Tiles = scopeTiles()
			warmScopeTiles(t, s)
			if mode == "root" {
				alias := *s.state
				s.state = &alias
				enlargeScopeInventory(s)
			} else {
				borrowed := directorPublicationPoll{context.Background(), func() error {
					enlargeScopeInventory(s)
					s.ctx = context.Background()
					if mode == "cancelled" {
						return context.Canceled
					}
					return nil
				}}
				s.ctx = borrowed
				if mode == "delegated" {
					// Check roots before lending the context to an ordinary nested kernel.
					if err := s.checkRoots(); err != nil {
						t.Fatal(err)
					}
					if err := borrowed.Err(); err != nil {
						t.Fatal(err)
					}
				} else if err := s.check(); err != context.Canceled {
					t.Fatal(err)
				}
			}
			assertScopeTileCodec(t, s)
			if s.tileReadLease != nil {
				t.Fatal("interrupted session reacquired a lexical lease")
			}
		})
	}
}

func TestActorTileScopeFactoryRefusal(t *testing.T) {
	s := unrankedMatchingFixture(t)
	s.state.Tiles = scopeTiles()
	warmScopeTiles(t, s)
	refused := errors.New("late policy refusal")
	s.sources.PrepareNativePolicyResult = func(State, NativeParticipantProgressRequest) (*NativePolicyFactoryResult, error) {
		enlargeScopeInventory(s)
		return nil, refused
	}
	if _, err := requestNativeSourcePolicy(*s.state, s.actor, nil, s.runtime, s.sources, s.purpose); err != refused {
		t.Fatal(err)
	}
	assertScopeTileCodec(t, s)
}

func TestActorTileScopePlayerBeginCancellation(t *testing.T) {
	s := phaseTailSession(t)
	s.state.Tiles = scopeTiles()
	warmScopeTiles(t, s)
	polls := 0
	s.ctx = directorPublicationPoll{context.Background(), func() error {
		polls++
		enlargeScopeInventory(s)
		s.ctx = context.Background()
		return context.Canceled
	}}
	if err := runNativeSourcePlayerBegin(s, callbackNeedsAdmission); err != context.Canceled || polls != 1 {
		t.Fatalf("PlayerBegin: err=%v polls=%d", err, polls)
	}
	assertScopeTileCodec(t, s)
}

func TestActorTileScopeFactoryRetainedInventory(t *testing.T) {
	s := phaseTailSession(t)
	current := s.state.NativeSourceTurn.Events.Current
	current.Kind, current.Callback, current.SubjectID = NativeSourceEventCityInfluenceChanged, NativeSourceCallbackCityInfluenceChanged, "expired"
	s.state.Tiles = scopeTiles()
	warmScopeTiles(t, s)
	priorPhase := phasePolicyFork{fixed: true}
	var retained *NativeCellObjects
	s.sources.PrepareNativePolicyResult = func(state State, req NativeParticipantProgressRequest) (*NativePolicyFactoryResult, error) {
		retained = state.Tiles[0].NativeCellObjects
		return NewNativePolicyDecision(req, NativeParticipantPolicyKnownNone, nil)
	}
	admitted, err := requestNativeSourcePolicy(*s.state, s.actor, nil, s.runtime, s.sources, s.purpose)
	if err != nil || admitted == nil || retained == nil {
		t.Fatal("factory handoff", err)
	}
	if err := s.runCityInfluenceChangedEvent(); err != nil {
		t.Fatal(err)
	}
	retained.Objects[0].ID = "post-return"
	if got := s.state.Tiles[0].NativeCellObjects.Objects[0].ID; got != "" {
		t.Fatalf("factory retained successor inventory: %q", got)
	}
	// A phase proof prepared before escape must not bypass the tile copier.
	later, err := s.cloneTrialWith(&priorPhase)
	if err != nil {
		t.Fatal(err)
	}
	s.state.Tiles[0].NativeCellObjects.Objects[0].ID = "second boundary"
	if got := later.state.Tiles[0].NativeCellObjects.Objects[0].ID; got != "" {
		t.Fatalf("sharing resumed on escaped writer: %q", got)
	}
}

func TestActorTileScopeParticipantFactoryRefusalDetaches(t *testing.T) {
	state := nativeCallbackAdmissionBirth(t)
	r, err := runtimeRulesForState(state)
	if err != nil {
		t.Fatal(err)
	}
	command := nativeProgressCommand(t, state)
	s := &nativeSourceResolutionSession{state: &state, runtime: r, ctx: context.Background(), actor: command.ActorPlayerID, processing: true}
	state.Tiles = scopeTiles()
	warmScopeTiles(t, s)
	refused := errors.New("participant factory refusal")
	var retained *NativeCellObjects
	s.sources.PrepareNativeParticipantProgress = func(actual State, _ NativeParticipantProgressRequest) (*NativeParticipantProgressAdmission, error) {
		retained = actual.Tiles[0].NativeCellObjects
		return nil, refused
	}
	if _, err := prepareNativeParticipantProgress(state, command, r, s.sources); err != refused {
		t.Fatal(err)
	}
	next, err := s.cloneTileReadTrial()
	if err != nil {
		t.Fatal(err)
	}
	retained.Objects[0].ID = "retained"
	if next.state.Tiles[0].NativeCellObjects.Objects[0].ID != "" {
		t.Fatal("refused participant factory retained the successor")
	}
}
