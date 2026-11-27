package engine

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

// Keep the captured scheduler and its two real singleton armies. Give the
// first army a visible adjacent founder to escort at the final opportunity.
func capturedMatchingEscort(t *testing.T) (*nativeSourceResolutionSession, Command) {
	t.Helper()
	s := unrankedMatchingCapture(t)
	u, ok := unitByID(*s.state, "settler-8-1")
	if !ok {
		t.Fatal("capture missing escort")
	}
	u.SettleCityTypeID = ""
	partner, ok := unitByID(*s.state, "settler-8-2")
	if !ok {
		t.Fatal("capture missing founder")
	}
	before := *partner
	partner.TileID = "tile-11-22"
	if err := NativePhysicalUnitMutated(s.state, before); err != nil {
		t.Fatal(err)
	}
	s.state.AIObservationTrace = nil // The fixture move is before the dispatch under test.
	d, err := s.runMatchingPrefix()
	if err != nil || d == nil || d.ref.MatchCycle != 5 {
		t.Fatal(d, err)
	}
	o, err := strategicOpportunityAtCallback(*s.state, d.ref, s.runtime)
	if err != nil || o == nil || o.Kind != CommandMoveUnit || o.Target != partner.ID {
		t.Fatal("strategic chooser", o, err)
	}
	id := NativeStrategicOpportunityCommandID(d.ref)
	cmd := Command{Type: o.Kind, ActorPlayerID: s.actor, ID: id, IdempotencyKey: id, Payload: o.Payload(), AI: &AIWorkTransition{}}
	if s.forkSchedulerSuccessor(finalMatchingWrites) == nil {
		t.Fatal("capture must exercise the owned successor")
	}
	return s, cmd
}

func TestOwnedMatchingStrategicOffer(t *testing.T) {
	base, proposal := capturedMatchingEscort(t)
	factoryErr := errors.New("factory failure")
	for _, tc := range []struct {
		name    string
		wantErr error
	}{
		{"accept", nil},
		{"mutate unrelated tile", ErrNativeSourceFrameUnavailable},
		{"wrong proposal", ErrNativeSourceFrameUnavailable},
		{"factory error", factoryErr},
		{"cancel during factory", context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var reference *NativeParticipantProgressAdmission
			var referenceState *State
			for _, path := range []string{"guarded", "owned successor", "locked probe"} {
				s := *base
				world, err := copyOwnedStateFields(*base.state)
				if err != nil {
					t.Fatal(err)
				}
				s.state = &world
				old := world.NativeSourceTurn
				cmd := proposal
				calls := 0
				var cancel context.CancelFunc
				if tc.wantErr == context.Canceled {
					s.ctx, cancel = context.WithCancel(s.ctx)
					defer cancel()
				}
				s.sources.PrepareNativeParticipantProgress = func(state State, r NativeParticipantProgressRequest) (*NativeParticipantProgressAdmission, error) {
					calls++
					if state.NativeSourceTurn != old {
						t.Fatal("factory received speculative state")
					}
					switch tc.name {
					case "mutate unrelated tile":
						state.Tiles[0].Pollution++
					case "wrong proposal":
						cmd.Payload = []byte(`{}`)
					case "factory error":
						return nil, factoryErr
					case "cancel during factory":
						cancel()
					}
					return &NativeParticipantProgressAdmission{origin: r.origin, disposition: NativeParticipantPolicyProposeBody, proposal: &cmd}, nil
				}
				finish := s.runUnrankedMatchingCycle
				switch path {
				case "owned successor":
					finish = s.finishOwnedMatchingDecision
				case "locked probe":
					s.sources.actorWriter = new(LockedActorWriter)
				}
				got, err := finish()
				if !errors.Is(err, tc.wantErr) || calls != 1 || world.NativeSourceTurn != old {
					t.Fatalf("%s: calls=%d err=%v turn changed=%t", path, calls, err, world.NativeSourceTurn != old)
				}
				if tc.wantErr == nil {
					if got == nil || got.strategicOpportunity == nil {
						t.Fatal("lost positive offer")
					}
				} else if got != nil {
					t.Fatal("unexpected admission on error")
				}
				if path == "guarded" {
					reference, referenceState = got, &world
				} else if !reflect.DeepEqual(got, reference) || !reflect.DeepEqual(world, *referenceState) {
					t.Fatal("admission or published state differs from guarded callback")
				}
			}
		})
	}
}
