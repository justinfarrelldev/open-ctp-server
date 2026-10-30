package ai_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

// Real queued research is invalidated by an earlier actual theft, not an injected
// rejection. After expiry, its exact older reference still recovers the real
// failed request; archive and unrelated current source phases remain immutable.
func TestEarlyCadenceV2ActualPostgresLateRejectedReferenceAfterTheft(t *testing.T) {
	f := newEvidenceDatabase(t, "simultaneous", func(s *engine.State) {
		for n := range s.Players {
			s.Players[n].Controller = engine.ControllerAI
		}
		s.Tiles = append(s.Tiles, engine.Tile{ID: "evidence-adjacent", X: 1, Terrain: engine.TerrainPlains, OwnerID: "account-8", Open: true})
		for n := range s.Nations {
			nation := &s.Nations[n]
			if nation.ID == "account-7" {
				pw, sci := 58, 50
				nation.GovernmentID = "NEXT_G"
				nation.PublicWorksPercent = &pw
				nation.SciencePercent = &sci
			} else {
				nation.Advances = []string{"Z"}
			}
		}
		for n := range s.Units {
			if s.Units[n].OwnerID == "account-7" {
				s.Units[n].Effects = append(s.Units[n].Effects, engine.Effect{ID: "evidence-spy", Kind: engine.EffectSpecialSteal, Value: 100})
				s.Units[n].Movement = 800
				s.Cities = []engine.City{{ID: "evidence-target", OwnerID: "account-8", TileID: "evidence-adjacent", Population: 1, Happiness: 100}}
				break
			}
		}
	})
	ctx := context.Background()
	in := f.input(t)
	constructor, err := ai.BindEarlyCadenceConstructor(ctx, in, f.program, "LEADER")
	if err != nil {
		t.Fatal(err)
	}
	issued, err := ai.PlanEarlyCadence(ctx, in, f.program, ai.EarlyCadenceRequest{Constructor: &constructor, ReconciliationVersion: ai.EarlyCadenceReconciliationVersion})
	if err != nil || issued.Command == nil || issued.Command.Type != engine.CommandSetResearch {
		t.Fatal("fixture research birth", issued, err)
	}
	f.submit(t, issued.CommandID, issued.Command.Type, []byte(`{"advance_id":"Z","unit_id":"zz-last"}`), issued.Work)
	var spy string
	for _, u := range f.state.Units {
		if u.OwnerID == "account-7" {
			spy = u.ID
			break
		}
	}
	theft, _ := json.Marshal(engine.SpecialActionPayload{UnitID: spy, CityID: "evidence-target"})
	f.submit(t, "real-ordered-theft", engine.CommandStealTechnology, theft, nil)
	closeEvidenceRound(t, f)
	in = f.input(t)
	page, err := f.gateway.RejectionObservationHistory(ctx, 44, "account-7", in.EventSequence, ai.RejectionHistoryCursor{ActorOrdinal: -1}, 128)
	if err != nil || !page.Complete {
		t.Fatal(err)
	}
	var entry *ai.RejectionHistoryEntry
	for n := range page.Rejections {
		if page.Rejections[n].Observation.Notification.CommandID == issued.CommandID {
			entry = &page.Rejections[n]
		}
	}
	if entry == nil {
		t.Fatal("actual queued failure unavailable")
	}
	// Deliberately unavailable readonly queue source retains the exact old ref.
	in.Projection.OwnCommandQueue = nil
	expired, err := ai.PlanEarlyCadence(ctx, in, f.program, ai.EarlyCadenceRequest{YieldBefore: ai.EarlyCadenceSelection})
	if err != nil || expired.Command != nil || expired.Work == nil {
		t.Fatal("expiry must yield without claiming missing failure", expired, err)
	}
	war := []byte(`{"target_player_id":"account-8","at_war":true}`)
	f.submit(t, "actual-independent-war", engine.CommandSetWar, war, expired.Work)
	fresh := f.input(t)
	saved, err := ai.StrategicCheckpointFromWork(ctx, fresh)
	if err != nil || saved.Pending != nil || len(saved.Reconciliation.Outstanding) != 1 {
		t.Fatal("late rejected ref discarded", err)
	}
	rejected, err := ai.EarlyCadenceOutcomeFromRejection(ctx, fresh, *entry)
	if err != nil {
		t.Fatal("older outstanding rejection adapter", err)
	}
	progress, err := ai.PlanEarlyCadence(ctx, fresh, f.program, ai.EarlyCadenceRequest{Outcomes: []ai.EarlyCadenceOutcome{rejected}, YieldBefore: ai.EarlyCadenceSelection})
	if err != nil || progress.Work == nil || progress.Command != nil {
		t.Fatal("late actual rejection could not settle", err)
	}
	bad := ai.EvidenceGatewayMutateTestWork(t, progress.Work, func(m *ai.StrategicCheckpoint) {
		m.Reconciliation.Settled[0].Outcome.Rejection.Observation.CommandPayload = []byte(`{"advance_id":"A"}`)
	})
	peace := []byte(`{"target_player_id":"account-8","at_war":false}`)
	f.reject(t, "forged-late-rejected-payload", engine.CommandSetWar, peace, bad)
	f.submit(t, "actual-independent-peace", engine.CommandSetWar, peace, progress.Work)
	final, err := ai.StrategicCheckpointFromWork(ctx, f.input(t))
	if err != nil || len(final.Reconciliation.Outstanding) != 0 || final.Reconciliation.Settled[0].Disposition != "REJECTED" || final.Reconciliation.Settled[0].Outcome.Rejection == nil || final.Reconciliation.UnknownCount != 0 {
		t.Fatal("positive actual rejection became unknown/success", err)
	}
}
