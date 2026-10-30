package ai

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"
)

func schedulerRawDraft(t *testing.T, in ControllerInput, r *SchedulerRuntime) ControllerInput {
	t.Helper()
	root, err := controllerWorkRoot(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if r == nil {
		delete(root, schedulerRuntimeWorkKey)
		transition, err := prepareControllerRootWork(in, root)
		if err != nil {
			t.Fatal(err)
		}
		in.Work = &transition.Next
		return in
	}
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	transition, err := prepareControllerComponentWork(in, root, schedulerRuntimeWorkKey, raw, hex.EncodeToString(sum[:]))
	if err != nil {
		t.Fatal(err)
	}
	in.Work = &transition.Next
	return in
}
func TestSchedulerRawDraftCannotRebindBirthOrResurrectGoalTombstones(t *testing.T) {
	in, _, r := schedulerRuntimeBirth(t)
	ctx := context.Background()
	before := schedulerRawDraft(t, in, r)
	if err := ValidateSettlementSchedulerDraft(ctx, in, before); err != nil {
		t.Fatal("valid first source birth", err)
	}
	for _, kind := range []string{"erase", "targets", "cohort", "priority", "requeue", "generation", "identity", "policy", "goal-header"} {
		t.Run(kind, func(t *testing.T) {
			copy, err := cloneSchedulerRuntime(*r)
			if err != nil {
				t.Fatal(err)
			}
			next := &copy
			switch kind {
			case "erase":
				next = nil
			case "targets":
				next.Targets[0].Score.Value++
			case "cohort":
				next.Cohorts[0].UnitIDs = []string{"replacement"}
			case "priority":
				next.Schedule.Input.Goals[0].Priority++
			case "requeue":
				next.Goals.LastSequence++
			case "generation":
				next.Generation++
				next.Schedule.Identity.Pass++
			case "identity":
				next.Goals.Identity.PlayerID = "enemy"
			case "policy":
				next.PolicyHash = ""
			case "goal-header":
				next.Goals.Schema = "unknown"
			}
			after := schedulerRawDraft(t, before, next)
			if err := ValidateSettlementSchedulerDraft(ctx, before, after); err == nil {
				t.Fatal("raw controller draft bypassed immutable source birth", kind)
			}
		})
	}
}
func TestSchedulerResourceKeysUseSameTypedActorAndUnitNamespace(t *testing.T) {
	in, _, r := schedulerRuntimeBirth(t)
	keys, err := SettlementSchedulerResourceKeys(context.Background(), in, *r)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, key := range keys {
		seen[key] = true
	}
	if len(seen) != 2 || !seen["agent:unit:settler"] || !seen["unit:settler"] {
		t.Fatal("scheduler resource map loses native actor/member commitment", keys)
	}
}
