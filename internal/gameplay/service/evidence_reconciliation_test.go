package service

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestEvidenceGatewayRetirementUsesActualLockedQueueNotTurnOrCaller(t *testing.T) {
	for _, stage := range []string{"planning", "conflict"} {
		t.Run(stage, func(t *testing.T) {
			state := privateWorkState()
			state.AIControl.OrdinaryBodyHistoryVersion = engine.AIOrdinaryBodyObservationVersion
			state.AIControl.EvidenceVerificationVersion = engine.AIEvidenceVerificationVersion
			state.Phase.Mode = "hybrid"
			state.Phase.ModeVersion = "turn-policy-v1"
			state.Policy.Stage = stage
			request := engine.AIEvidenceRequest{GameID: 44, PlayerID: "7", RulesHash: state.Rules.ContentHash, CatalogHash: state.AIControl.CatalogHash, Turn: state.Phase.Turn, Retirements: []engine.AIEvidenceQueueAbsence{{CommandID: "old", CommandType: engine.CommandSetGovernment}}}
			// A fresh DTO can lie. Only the untouched canonical transaction baseline
			// counts, including same-global-turn hybrid before/after actual drain.
			state.Policy.Queue = []engine.TurnPolicyCommand{{ActorID: "7", CommandID: "old"}}
			if err := evidenceSources(context.Background(), nil, state, engine.Sources{}).VerifyAIEvidence(request); err == nil {
				t.Fatal("live canonical token retired")
			}
			state.Policy.Queue = []engine.TurnPolicyCommand{{ActorID: "other", CommandID: "old", Payload: []byte(`{"foreign":"CANARY"}`)}}
			if err := evidenceSources(context.Background(), nil, state, engine.Sources{}).VerifyAIEvidence(request); err != nil {
				t.Fatal("foreign queue affected own retirement", err)
			}
			state.Policy.Queue = append(state.Policy.Queue, engine.TurnPolicyCommand{ActorID: "7", CommandID: "old"})
			if err := evidenceSources(context.Background(), nil, state, engine.Sources{}).VerifyAIEvidence(request); err == nil {
				t.Fatal("reinserted canonical token retired")
			}
			state.Policy.Queue = nil
			state.Phase.ModeVersion = "future"
			if err := evidenceSources(context.Background(), nil, state, engine.Sources{}).VerifyAIEvidence(request); err == nil {
				t.Fatal("unknown drain semantics treated as absence")
			}
		})
	}
}

type lockedQueueCancelContext struct {
	context.Context
	calls int
}

func (c *lockedQueueCancelContext) Err() error {
	c.calls++
	if c.calls >= 3 {
		return context.Canceled
	}
	return nil
}

func TestEvidenceGatewayQueueAbsenceBoundsFamiliesBirthAndCancellation(t *testing.T) {
	state := privateWorkState()
	state.AIControl.OrdinaryBodyHistoryVersion = engine.AIOrdinaryBodyObservationVersion
	state.AIControl.EvidenceVerificationVersion = engine.AIEvidenceVerificationVersion
	state.Phase.ModeVersion = "turn-policy-v1"
	request := engine.AIEvidenceRequest{GameID: 44, PlayerID: "7", RulesHash: state.Rules.ContentHash, CatalogHash: state.AIControl.CatalogHash, Turn: state.Phase.Turn, NewPending: &engine.AIEvidenceQueueAbsence{CommandID: "new", CommandType: engine.CommandSetGovernment}}
	state.Policy.Queue = []engine.TurnPolicyCommand{{ActorID: "7", CommandID: "new"}}
	if err := evidenceSources(context.Background(), nil, state, engine.Sources{}).VerifyAIEvidence(request); err == nil {
		t.Fatal("new birth collided with actual queue")
	}
	state.Policy.Queue = nil
	for _, kind := range []string{"oversized", "duplicate", "physical"} {
		bad := request
		bad.NewPending = nil
		bad.Retirements = []engine.AIEvidenceQueueAbsence{{CommandID: "one", CommandType: engine.CommandSetResearch}}
		switch kind {
		case "oversized":
			bad.Retirements = make([]engine.AIEvidenceQueueAbsence, 6)
		case "duplicate":
			bad.Retirements = append(bad.Retirements, bad.Retirements[0])
		case "physical":
			bad.Retirements[0].CommandType = engine.CommandMoveUnit
		}
		if err := evidenceSources(context.Background(), nil, state, engine.Sources{}).VerifyAIEvidence(bad); err == nil {
			t.Fatal("unsupported absence proof admitted", kind)
		}
	}
	for n := 0; n < 600; n++ {
		state.Policy.Queue = append(state.Policy.Queue, engine.TurnPolicyCommand{ActorID: "foreign", CommandID: "CANARY"})
	}
	ctx := &lockedQueueCancelContext{Context: context.Background()}
	if err := evidenceSources(ctx, nil, state, engine.Sources{}).VerifyAIEvidence(request); err != context.Canceled {
		t.Fatal("locked queue scan not canceled inside loop", err)
	}
}
