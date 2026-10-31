package ai

import (
	"context"
	"strings"
	"testing"
)

func TestObservedNativeLifecycleCodecRejectsMalformedRetainedReferences(t *testing.T) {
	for _, kind := range []string{"long-type", "long-tile", "long-carrier", "space-with-tile", "carrier-with-tile", "arrival-without-reference"} {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			in := nativeLifecycleReplayInput(t)
			in.EventSequence = 3
			in.Projection.Revision = 3
			initial, err := InitializeObservedNativeLifecycle(ctx, in)
			if err != nil {
				t.Fatal(err)
			}
			next, err := ReplayObservedNativeLifecycle(ctx, in, initial, nativeLifecycleReplayPage(in))
			if err != nil {
				t.Fatal(err)
			}
			member := &next.Members[1]
			switch kind {
			case "long-type":
				member.Reference.TypeID = strings.Repeat("x", 4097)
			case "long-tile":
				member.Reference.TileID = strings.Repeat("x", 4097)
			case "long-carrier":
				member.Reference.TransportID = strings.Repeat("x", 4097)
				member.Reference.TileID = ""
			case "space-with-tile":
				member.Reference.InSpace = true
			case "carrier-with-tile":
				member.Reference.TransportID = "carrier"
			case "arrival-without-reference":
				member.Reference = nil
			}
			if _, err := EncodeObservedNativeLifecycle(ctx, in, next); err == nil {
				t.Fatal("malformed retained source reference admitted", kind)
			}
		})
	}
}
