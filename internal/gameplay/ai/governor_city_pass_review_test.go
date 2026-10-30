package ai

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func rawGovernorCityPassWork(in ControllerInput, root map[string]json.RawMessage, ledger GovernorBuildLedger) (*engine.AIWorkTransition, error) {
	raw, err := json.Marshal(governorBuildWork{Schema: governorBuildWorkVersion, Identity: in.Identity(), Generation: ledger.Generation, Ledger: &ledger})
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	return prepareControllerComponentWork(in, root, governorBuildWorkKey, raw, hex.EncodeToString(sum[:]))
}
func TestNormalGovernorPassBusyLostUnknownFullAndUnavailableSourceVisits(t *testing.T) {
	for _, kind := range []string{"busy", "lost", "unknown-facts", "stale-facts", "full-no-choice", "unavailable-item", "unavailable-options"} {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			_, batch, ledger := normalCityPassBirth(t)
			in := batch.Input()
			facts := normalCityPassFacts(in, "Z")
			for i := range in.Projection.Cities {
				city := &in.Projection.Cities[i]
				if city.ID != "Z" {
					continue
				}
				switch kind {
				case "busy":
					city.Queue = []engine.ProductionItem{{ID: "U0", Kind: engine.ProductionUnit, Cost: 5}}
				case "lost":
					city.OwnerID = "enemy"
				case "unavailable-item":
					options := *city.ProductionOptions
					options.Items = nil
					city.ProductionOptions = &options
				case "unavailable-options":
					city.ProductionOptions = nil
				}
			}
			switch kind {
			case "unknown-facts":
				facts.Known = false
			case "stale-facts":
				facts.Revision--
			case "full-no-choice":
				facts.Build.Full = true
			}
			step, err := NextNormalGovernorBuild(ctx, in, *ledger, facts, "native-review")
			if kind == "stale-facts" {
				if err == nil {
					t.Fatal("source city facts rebound revision")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if step.Command != nil || len(step.Ledger.Requests) != 0 {
				t.Fatal("non-inserting source branch issued/fabricated request")
			}
			if kind == "unknown-facts" || kind == "unavailable-options" {
				if step.Known || len(step.Ledger.CityPass.Visits) != 0 {
					t.Fatal("missing eligibility/frame became native skipped/successful city")
				}
				return
			}
			if !step.Known || len(step.Ledger.CityPass.Visits) != 1 {
				t.Fatal("known source skip did not advance exact city once")
			}
			want := map[string]string{"busy": "busy", "lost": "lost", "full-no-choice": "no-choice", "unavailable-item": "unavailable"}[kind]
			if step.Ledger.CityPass.Visits[0].Kind != want {
				t.Fatal("native skip kind lost actual source/ordinary reason")
			}
			work, err := PrepareGovernorBuildLedgerCheckpoint(ctx, in, &step.Ledger)
			if err != nil || work == nil {
				t.Fatal("native skip lacked exact current checkpoint", err)
			}
			if ledger.CityPass.Visits != nil {
				t.Fatal("source pure visit mutated previous saved state")
			}
		})
	}
}
func TestNormalGovernorPassCannotClearUnvisitedSourceCitiesOrInventOpaqueBusyVisit(t *testing.T) {
	ctx := context.Background()
	_, batch, ledger := normalCityPassBirth(t)
	in := batch.Input()
	if _, err := PrepareGovernorBuildLedgerCheckpoint(ctx, in, nil); err == nil {
		t.Fatal("empty request ledger silently cleared unvisited native city pass")
	}
	changed, err := cloneGovernorBuildLedger(*ledger)
	if err != nil {
		t.Fatal(err)
	}
	changed.CityPass.Visits = []GovernorCityVisit{{CityID: "Z", Kind: "busy", RequestIndex: -1}}
	root, err := controllerWorkRoot(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	work, err := rawGovernorCityPassWork(in, root, changed)
	if err != nil {
		t.Fatal(err)
	}
	if err := batch.Append(ctx, work); err == nil {
		t.Fatal("opaque valid checksum invented nonempty native queue skip")
	}
}
func TestNormalGovernorPassRejectionKeepsDemandAndSourceNextCity(t *testing.T) {
	ctx := context.Background()
	_, batch, ledger := normalCityPassBirth(t)
	in := batch.Input()
	step, err := NextNormalGovernorBuild(ctx, in, *ledger, normalCityPassFacts(in, "Z"), "failed-normal-city")
	if err != nil {
		t.Fatal(err)
	}
	in.EventSequence++
	in.Projection.Revision++
	for i := range in.Projection.Cities {
		if in.Projection.Cities[i].ProductionOptions != nil {
			options := *in.Projection.Cities[i].ProductionOptions
			options.Revision = in.Projection.Revision
			in.Projection.Cities[i].ProductionOptions = &options
		}
	}
	page := governorPendingPage(in, &step.Ledger)
	page.Production = nil
	consumed, err := ReplayGovernorBuildHistory(ctx, in, step.Ledger, page)
	if err != nil {
		t.Fatal(err)
	}
	in.Projection.Notifications = []engine.Notification{{ID: "order-rejected:" + strings.Repeat("0", 64), PlayerID: "own", Kind: "order.rejected", Turn: in.Projection.Turn, CommandID: "failed-normal-city"}}
	failed, known, err := RejectGovernorBuildRequest(ctx, in, consumed)
	if err != nil || !known {
		t.Fatal(err)
	}
	next, err := NextNormalGovernorBuild(ctx, in, failed, normalCityPassFacts(in, "A"), "next-normal-city")
	if err != nil || next.Command == nil || next.Command.EntityID != "A" || next.Ledger.Requests[1].Decision.Choice.Role != failed.Requests[0].Decision.Choice.Role {
		t.Fatal("failed native insertion consumed role or lost next city", err)
	}
}
func TestNormalGovernorPassCannotOptIntoAlreadyActiveLegacyLedger(t *testing.T) {
	ctx := context.Background()
	in, legacy := governorLedgerDraft(t)
	raw, err := json.Marshal(legacy)
	if err != nil || strings.Contains(string(raw), "city_pass") {
		t.Fatal("accepted-only ledger acquired normal-pass metadata", err)
	}
	_, _, normal := normalCityPassBirth(t)
	changed, err := cloneGovernorBuildLedger(*legacy)
	if err != nil {
		t.Fatal(err)
	}
	changed.CityPass = normal.CityPass
	if _, err := PrepareGovernorBuildLedgerCheckpoint(ctx, in, &changed); err == nil {
		t.Fatal("saved accepted-only ledger was silently rebound to an ordered source pass")
	}
}
func TestNormalGovernorPassPolicyAndCohortCannotRebindOrBorrowLegacyOrder(t *testing.T) {
	ctx := context.Background()
	for _, kind := range []string{"cohort", "policy"} {
		t.Run(kind, func(t *testing.T) {
			_, batch, ledger := normalCityPassBirth(t)
			in := batch.Input()
			changed, err := cloneGovernorBuildLedger(*ledger)
			if err != nil {
				t.Fatal(err)
			}
			if kind == "cohort" {
				changed.CityPass.CityIDs = []string{"A", "Z"}
			} else {
				changed.CityPass.Policy.TransportLevel += .5
			}
			root, err := controllerWorkRoot(ctx, in)
			if err != nil {
				t.Fatal(err)
			}
			work, err := rawGovernorCityPassWork(in, root, changed)
			if err != nil {
				t.Fatal(err)
			}
			if err := batch.Append(ctx, work); err == nil {
				t.Fatal("saved native cohort/static strategy closure rebound")
			}
		})
	}
	state, _ := nativeOrderedCitiesFixture(t)
	in := ownedRallyPassInput(t, state)
	history, err := SettlementHistoryFromWork(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if history.Cursor.Sequence == in.EventSequence {
		t.Fatal("fixture accidentally already current source city chronology")
	}
	program := governorBuildProgram(t, false)
	active, _ := program.Strategy("BASE", nil)
	policy, err := CompileOriginalGovernorBuildPolicy(ctx, program, active)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := BeginNormalGovernorBuildPass(ctx, in, policy, governorLedgerDemand()); err == nil {
		t.Fatal("native source city pass guessed missing latest roster from snapshot")
	}
}
