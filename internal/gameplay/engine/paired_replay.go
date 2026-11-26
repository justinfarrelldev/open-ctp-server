package engine

import (
	"bytes"
	"context"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/replaycache"
)

type pairedReplayBinding struct {
	identity       retail.ScheduleIdentity
	taskID, armyID string
}

type pairedReplayResult struct {
	binding  pairedReplayBinding
	terminal encodedTransitionCheckpoint
}

// Keys and results are bounded separately. Only historical byte equality is
// shared; no mutable coordinator or live callback admission escapes.
var pairedReplays replaycache.Exact[pairedReplayResult]

func (b pairedReplayBinding) check(raw []byte, digest string, terminal []byte, terminalDigest string) error {
	if hit, ok := pairedReplays.Get(raw, digest); ok && hit.binding == b {
		if !hit.terminal.matches(terminal, terminalDigest) {
			return ErrNativeSourceFrameUnavailable
		}
		return nil
	}
	ctx := context.Background()
	first, err := retail.OpenSchedule(ctx, raw, digest, b.identity)
	if err != nil {
		return err
	}
	second, err := nativeSourcePairedPending(ctx, first, b.taskID, b.armyID)
	if err != nil {
		return err
	}
	result, hash, err := retail.EncodeSchedule(second)
	if err != nil {
		return err
	}
	if hash != terminalDigest || !bytes.Equal(result, terminal) {
		return ErrNativeSourceFrameUnavailable
	}
	if replaycache.Eligible(raw, digest) && len(result) <= replaycache.MaxBytes { // Successful decode and traversal bound all binding strings to the input size.
		b.identity.PlayerID = strings.Clone(b.identity.PlayerID)
		b.identity.RulesVersion = strings.Clone(b.identity.RulesVersion)
		b.identity.RulesHash = strings.Clone(b.identity.RulesHash)
		b.identity.AIHash = strings.Clone(b.identity.AIHash)
		b.taskID = strings.Clone(b.taskID)
		b.armyID = strings.Clone(b.armyID)
		pairedReplays.Put(raw, strings.Clone(digest), pairedReplayResult{b, encodedTransitionCheckpoint{string(result), hash}})
	}
	return nil
}
