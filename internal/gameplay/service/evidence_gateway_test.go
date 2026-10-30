package service

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

// Same original command transaction must supply authentication, overriding any
// externally configured generic callback. Missing records fail closed.
func TestEvidenceGatewaySourcesUseLockedTransactionAndCancellation(t *testing.T) {
	svc, mock := newMockService(t)
	mock.ExpectBegin()
	tx, err := svc.store.BeginCommand()
	if err != nil {
		t.Fatal(err)
	}
	state := privateWorkState()
	state.AIControl.OrdinaryBodyHistoryVersion = engine.AIOrdinaryBodyObservationVersion
	state.AIControl.EvidenceVerificationVersion = engine.AIEvidenceVerificationVersion
	state.Revision = 2
	state.EventSequence = 2
	sources := svc.sources
	sources.VerifyAIEvidence = func(engine.AIEvidenceRequest) error { t.Fatal("untrusted configured callback used"); return nil }
	sources = evidenceSources(context.Background(), tx, state, sources)
	request := engine.AIEvidenceRequest{GameID: 44, PlayerID: "7", RulesHash: state.Rules.ContentHash, CatalogHash: state.AIControl.CatalogHash, Revision: 2, ThroughSequence: 2, Turn: 1, Claims: []engine.AIEvidenceClaim{{Sequence: 1, Revision: 1, Turn: 1, CommandID: "actual", CommandType: engine.CommandSetPublicWorksRate, Payload: []byte(`{"public_works_percent":58}`), Body: &engine.AIEvidenceBody{EventType: engine.EventPublicWorksRateChanged, Payload: []byte(`{"public_works_percent":58}`)}}}}
	mock.ExpectQuery(`SELECT[\s\S]+FROM gameplay_events AS p`).WillReturnError(sql.ErrNoRows)
	if err := sources.VerifyAIEvidence(request); err == nil {
		t.Fatal("absent actual event authenticated")
	}
	changed := request
	changed.GameID++
	if err := sources.VerifyAIEvidence(changed); err == nil {
		t.Fatal("scope rebound")
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	sources = evidenceSources(cancelled, tx, state, sources)
	if err := sources.VerifyAIEvidence(request); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled evidence query", err)
	}
	mock.ExpectRollback()
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestEvidenceGatewayProofParentBoundFailsBeforeQuery(t *testing.T) {
	svc, mock := newMockService(t)
	mock.ExpectBegin()
	tx, err := svc.store.BeginCommand()
	if err != nil {
		t.Fatal(err)
	}
	state := privateWorkState()
	state.AIControl.OrdinaryBodyHistoryVersion = engine.AIOrdinaryBodyObservationVersion
	state.AIControl.EvidenceVerificationVersion = engine.AIEvidenceVerificationVersion
	verify := evidenceSources(context.Background(), tx, state, svc.sources).VerifyAIEvidence
	scope := engine.AIEvidenceRequest{GameID: 44, PlayerID: "7", RulesHash: state.Rules.ContentHash, CatalogHash: state.AIControl.CatalogHash, Turn: 1, Claims: make([]engine.AIEvidenceClaim, engine.MaxAIEvidenceParents+1)}
	if err := verify(scope); err == nil {
		t.Fatal("unbounded parents accepted")
	}
	mock.ExpectRollback()
	tx.Rollback()
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
