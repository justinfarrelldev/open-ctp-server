package ai

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"testing"
)

func governorLedgerDraft(t *testing.T) (ControllerInput, *GovernorBuildLedger) {
	t.Helper()
	state, policy := ownedGovernorBuildFixture(t)
	in := ownedRallyPassInput(t, state)
	ledger, err := BeginGovernorBuildLedger(context.Background(), in, governorLedgerDemand())
	if err != nil {
		t.Fatal(err)
	}
	facts := governorLedgerFacts()
	facts.Demand, _ = ledger.Demand()
	choice, err := policy.ChooseCityBuild(facts, retail.CityRanks{Production: .5})
	if err != nil {
		t.Fatal(err)
	}
	tracked, err := TrackGovernorBuildRequest(context.Background(), in, *ledger, "city", "source-command", choice)
	if err != nil {
		t.Fatal(err)
	}
	work, err := PrepareGovernorBuildLedgerCheckpoint(context.Background(), in, &tracked)
	if err != nil {
		t.Fatal(err)
	}
	in.Work = &work.Next
	return in, &tracked
}
func TestGovernorLedgerPendingRequestCannotClearOrLaunderRawDemandBaseline(t *testing.T) {
	ctx := context.Background()
	in, ledger := governorLedgerDraft(t)
	if _, err := PrepareGovernorBuildLedgerCheckpoint(ctx, in, nil); err == nil {
		t.Fatal("pending planned source insertion silently cleared")
	}
	batch, err := NewControllerWorkBatch(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	changed, err := cloneGovernorBuildLedger(*ledger)
	if err != nil {
		t.Fatal(err)
	}
	changed.BaseDemand.Roles[0].Desired++
	root, err := controllerWorkRoot(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(governorBuildWork{Schema: governorBuildWorkVersion, Identity: in.Identity(), Generation: ledger.Generation, Ledger: &changed})
	hash := sha256.Sum256(raw)
	work, err := prepareControllerComponentWork(in, root, governorBuildWorkKey, raw, hex.EncodeToString(hash[:]))
	if err != nil {
		t.Fatal(err)
	}
	if err := batch.Append(ctx, work); err == nil {
		t.Fatal("raw opaque CAS rewrote source demand assessment boundary")
	}
}
func TestGovernorLedgerOriginalPostdatedWorkCannotBeLaunderedByBatch(t *testing.T) {
	ctx := context.Background()
	in, _ := governorLedgerDraft(t)
	postdated, err := engine.NewAIPlayerWork(in.Work.PlayerID, in.Work.Turn-1, in.Work.Sequence, in.Work.Data)
	if err != nil {
		t.Fatal(err)
	}
	in.Work = &postdated
	if _, err := NewControllerWorkBatch(ctx, in); err == nil {
		t.Fatal("old source ledger postdated original saved turn but unrelated draft could launder it")
	}
}
func TestGovernorLedgerRawEmptyComponentCannotForgeGeneration(t *testing.T) {
	ctx := context.Background()
	state, _ := ownedGovernorBuildFixture(t)
	in := ownedRallyPassInput(t, state)
	batch, err := NewControllerWorkBatch(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	root, err := controllerWorkRoot(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(governorBuildWork{Schema: governorBuildWorkVersion, Identity: in.Identity(), Generation: 99})
	hash := sha256.Sum256(raw)
	work, err := prepareControllerComponentWork(in, root, governorBuildWorkKey, raw, hex.EncodeToString(hash[:]))
	if err != nil {
		t.Fatal(err)
	}
	if err := batch.Append(ctx, work); err == nil {
		t.Fatal("untracked nil ledger forged accepted-build generation highwater")
	}
}
