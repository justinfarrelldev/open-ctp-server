package ctp2rng

import (
	"context"
	"errors"
)

// Limit a single command's replay work, not lifetime draws. This exceeds even
// full-world terrain effects; a corrupt counter cannot force an unbounded loop.
const maxCommandDraws = 1 << 24

// VerifyContinuation proves the post-command state follows from the locked
// prior generator by ordinary draws, not just that its indices and words look
// valid. It never advances either input or depends on an injected RNG provider.
func VerifyContinuation(ctx context.Context, before, after State) error {
	if ctx == nil {
		return errors.New("RNG continuation requires context")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := before.Validate(); err != nil {
		return err
	}
	if err := after.Validate(); err != nil {
		return err
	}
	if after.Seed != before.Seed || after.Calls < before.Calls || after.Calls-before.Calls > maxCommandDraws {
		return errors.New("invalid original CTP2 RNG command window")
	}
	for before.Calls < after.Calls {
		if before.Calls%1024 == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		before.Raw()
	}
	if before != after {
		return errors.New("original CTP2 RNG state detached from prior command")
	}
	return ctx.Err()
}
