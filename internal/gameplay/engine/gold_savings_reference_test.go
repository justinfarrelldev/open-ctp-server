package engine

import (
	"context"
	"encoding/json"
	"os"
	"testing"
)

// A context with the same return value as Background may still modify the
// current frame on its second poll. Only the real Background can reuse it.
type goldSavingsPoll struct {
	context.Context
	polls  int
	mutate func()
}

func (c *goldSavingsPoll) Err() error {
	c.polls++
	if c.polls == 2 && c.mutate != nil {
		c.mutate()
	}
	return nil
}

func TestGoldSavingsReopensOnlyAfterBorrowedPoll(t *testing.T) {
	path := os.Getenv("CTP_GOLD_SAVINGS_CAPTURE")
	if path == "" {
		t.Skip("set actual BeginAllCities savings input")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var s State
	if err = json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	actor := s.NativeSourceTurn.Actor
	ref, err := CurrentNativeSourceCallbackReference(s, actor, NativeSourceCallbackBeginAllCities)
	if err != nil {
		t.Fatal(err)
	}
	apply := func(ctx context.Context) {
		if err := SetNativeEconomyPlayerGoldSavings(ctx, &s, ref); err != nil {
			t.Fatal(err)
		}
	}
	apply(context.Background()) // idempotent from here; measure admission, not first publication
	cold := testing.AllocsPerRun(3, func() { apply(&goldSavingsPoll{Context: context.Background()}) })
	warm := testing.AllocsPerRun(3, func() { apply(context.Background()) })
	if warm > cold*0.7 {
		t.Errorf("same savings frame re-opened after a synchronous read: %.0f vs %.0f allocations", warm, cold)
	}
	p := &goldSavingsPoll{Context: context.Background(), mutate: func() { s.NativeSourceTurn.Events.Current.Serial++ }}
	if SetNativeEconomyPlayerGoldSavings(p, &s, ref) == nil || p.polls != 2 {
		t.Fatal("borrowed poll changed reference but reused the previous target")
	}
}
