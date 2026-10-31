package world

import (
	"context"
	"errors"
	"testing"
)

func TestCreateV1InTxContextRejectsCanceledConstructionBeforeSQL(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := CreateV1InTxContext(ctx, nil, WorldSnapshot{}, RulesetPin{}, nil); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled world persistence reached SQL or unrelated validation", err)
	}
	if err := CreateV1InTxContext(nil, nil, WorldSnapshot{}, RulesetPin{}, nil); err == nil {
		t.Fatal("nil world context accepted")
	}
}
