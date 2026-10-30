package engine

import (
	"context"
	"testing"
)

type nativeCancelAfterChecks struct {
	context.Context
	checks, limit int
}

func (c *nativeCancelAfterChecks) Err() error {
	c.checks++
	if c.checks >= c.limit {
		return context.Canceled
	}
	return nil
}

func TestNativeEconomyContextCancelsDuringLazyIndexWithoutPublication(t *testing.T) {
	state, _ := nativeEconomyState(t)
	inspector, _ := NewInspector(state)
	ctx := &nativeCancelAfterChecks{Context: context.Background(), limit: 5}
	request := OwnEconomicForecastRequest{Version: NativeEconomicForecastVersion, PlayerID: "player-a", Revision: state.Revision, Turn: state.Phase.Turn, RulesHash: state.Rules.ContentHash, CityID: "home"}
	if _, err := inspector.OwnNativeEconomicForecast(ctx, request); err == nil || inspector.nativeEconomy != nil {
		t.Fatal("cancelled during native index construction published full-world cache")
	}
	direct := &nativeCancelAfterChecks{Context: context.Background(), limit: 5}
	if prepared, err := NewNativeEconomicInspectorContext(direct, state); err == nil || prepared != nil {
		t.Fatal("direct cancelled native constructor returned partial indices")
	}
}
