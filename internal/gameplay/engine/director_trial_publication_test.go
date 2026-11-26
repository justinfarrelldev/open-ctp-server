package engine

import (
	"bytes"
	"context"
	"errors"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func BenchmarkCapturedDirectorGuard(b *testing.B) {
	s := capturedBatchState(b)
	r, err := runtimeRulesForState(s)
	if err != nil {
		b.Fatal(err)
	}
	session := nativeSourceResolutionSession{state: &s, runtime: r, purpose: nativeParticipantExecute}
	b.Run("wire", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			a, err := nativeWorldRuntimeSnapshot(s, r)
			if err != nil {
				b.Fatal(err)
			}
			z, err := nativeWorldRuntimeSnapshot(s, r)
			if err != nil || !bytes.Equal(a, z) {
				b.Fatal(err)
			}
		}
	})
	for _, mode := range []string{"background", "cancellable"} {
		b.Run(mode, func(b *testing.B) {
			b.ReportAllocs()
			session.ctx = context.Background()
			if mode == "cancellable" {
				ctx, cancel := context.WithCancel(session.ctx)
				defer cancel()
				session.ctx = ctx
			}
			trial := s
			for range b.N {
				g, err := session.captureDirectorGuard()
				if err != nil {
					b.Fatal(err)
				}
				if err := session.publishDirectorTrial(g, &trial); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

type directorPublicationPoll struct {
	context.Context
	poll func() error
}

func (p directorPublicationPoll) Err() error { return p.poll() }
func TestDirectorTrialRechecksFinalPoll(t *testing.T) {
	for _, tc := range []string{"untouched", "edit", "trace", "denied", "cancel", "already changed"} {
		t.Run(tc, func(t *testing.T) {
			s := nativeSourceCallbackCopyFixture()
			s.Tiles = []Tile{{ID: "cell"}}
			r := &rules.RuntimeRules{NativeSourceEventsVersion: rules.NativeSourceEventsVersion}
			session := nativeSourceResolutionSession{state: &s, runtime: r, purpose: nativeParticipantExecute}
			g, e := session.captureDirectorGuard()
			if e != nil {
				t.Fatal(e)
			}
			trial := s
			trial.Revision++
			calls := 0
			session.ctx = directorPublicationPoll{context.Background(), func() error {
				calls++
				switch tc {
				case "edit":
					s.Tiles[0].ID = "intervening"
				case "trace":
					s.AIObservationTrace = &aiObservationTrace{}
				case "denied":
					s.NativePhysicalOrderError = ErrNativeSourceFrameUnavailable
				case "cancel":
					return context.Canceled
				}
				return nil
			}}
			if tc == "already changed" {
				s.Tiles[0].ID = "stale"
			}
			err := session.publishDirectorTrial(g, &trial)
			if tc == "untouched" {
				if err != nil || s.Revision != 1 {
					t.Fatal("unchanged trial not published", err)
				}
				return
			}
			if s.Revision != 0 {
				t.Fatal("published changed trial")
			}
			if tc == "cancel" && !errors.Is(err, context.Canceled) || tc != "cancel" && !errors.Is(err, ErrNativeSourceFrameUnavailable) {
				t.Fatal(err)
			}
			if tc == "already changed" && calls != 0 {
				t.Fatal("changed error order")
			}
		})
	}
}
