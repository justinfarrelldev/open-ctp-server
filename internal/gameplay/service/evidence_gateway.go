package service

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"reflect"
	"strconv"

	"github.com/jmoiron/sqlx"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
)

// Authentication is installed after locking the canonical aggregate and is
// scoped to that exact old frontier. Never delegate to an AI/controller callback
// or open a second connection outside the command transaction.
func evidenceSources(ctx context.Context, tx *sqlx.Tx, state engine.State, sources engine.Sources) engine.Sources {
	return evidenceAdmissionSources(ctx, tx, engine.ReadCommandAdmission(state), sources)
}
func evidenceAdmissionSources(ctx context.Context, tx *sqlx.Tx, state engine.CommandAdmissionRead, sources engine.Sources) engine.Sources {
	if !state.HasAIControl || state.EvidenceVerificationVersion == "" {
		return sources
	}
	game, rules, catalog := state.GameID, state.RulesHash, state.CatalogHash
	sources.VerifyAIEvidence = func(request engine.AIEvidenceRequest) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		player, ok := state.Player(request.PlayerID)
		if !ok || player.Controller != engine.ControllerAI || player.Lifecycle != engine.PlayerActive || request.GameID != game || request.RulesHash != rules || request.CatalogHash != catalog || request.Revision != state.Revision || request.ThroughSequence != state.EventSequence || request.Turn != state.Phase.Turn {
			return fmt.Errorf("evidence verifier lost locked command scope")
		}
		if err := verifyLockedEarlyQueueAbsences(ctx, state, request); err != nil {
			return err
		}
		if len(request.Claims) > engine.MaxAIEvidenceParents {
			return fmt.Errorf("evidence proof parent bound exceeded")
		}
		bytesRead := 0
		seen := make(map[string]bool, len(request.Claims))
		for _, claim := range request.Claims {
			if err := ctx.Err(); err != nil {
				return err
			}
			key := strconv.FormatInt(claim.Sequence, 10) + ":" + claim.CommandID
			if seen[key] || claim.Sequence < 1 || claim.Sequence > request.ThroughSequence || claim.Revision < 1 || claim.Revision > request.Revision || claim.Turn < 1 || claim.Turn > request.Turn {
				return fmt.Errorf("duplicate/future evidence parent claim")
			}
			seen[key] = true
			parent, err := store.LoadAIEvidenceParent(ctx, tx, game, request.PlayerID, claim.Sequence, claim.CommandID)
			if err != nil {
				return fmt.Errorf("reading actual early evidence: %w", err)
			}
			bytesRead += len(parent.BodiesJSON) + len(parent.RejectionsJSON)
			if bytesRead > store.MaxAIObservationReadBytes {
				return fmt.Errorf("early evidence total byte bound exceeded")
			}
			if err := verifyEvidenceParent(request, claim, parent); err != nil {
				return err
			}
		}
		return ctx.Err()
	}
	return sources
}
func verifyEvidenceParent(scope engine.AIEvidenceRequest, claim engine.AIEvidenceClaim, parent store.AIEvidenceParent) error {
	if parent.Sequence != claim.Sequence || parent.Revision != claim.Revision || parent.EventSchema != strconv.Itoa(engine.EventSchemaV1) || parent.EventSequence != strconv.FormatInt(claim.Sequence, 10) || parent.Schema != engine.AIObservationVersion || parent.GameID != strconv.FormatInt(scope.GameID, 10) || parent.RulesHash != scope.RulesHash || parent.CatalogHash != scope.CatalogHash {
		return fmt.Errorf("actual early evidence parent identity/clock mismatch")
	}
	var bodies, rejections []actorCityHistoryWire
	if err := decodeCityHistoryJSON(parent.BodiesJSON, &bodies); err != nil {
		return err
	}
	if err := decodeCityHistoryJSON(parent.RejectionsJSON, &rejections); err != nil {
		return err
	}
	payload, err := engine.NormalizeAIEvidencePayload(claim.CommandType, claim.Payload)
	if err != nil {
		return err
	}
	ordinal := func(w actorCityHistoryWire) (int, error) {
		if w.ActorOrdinal == nil || *w.ActorOrdinal < 0 || *w.ActorOrdinal > math.MaxInt32 {
			return 0, fmt.Errorf("invalid actual evidence actor ordinal")
		}
		return int(*w.ActorOrdinal), nil
	}
	if claim.Body != nil && claim.Rejection == nil {
		if len(bodies) != 1 || len(rejections) != 0 || parent.BodySchema != engine.AIOrdinaryBodyObservationVersion {
			return fmt.Errorf("actual early successful body unavailable/ambiguous")
		}
		n, err := ordinal(bodies[0])
		if err != nil {
			return err
		}
		fact, err := admitActorOrdinaryBodyFact(bodies[0].Observation, scope.PlayerID, n, scope.Turn)
		if err != nil {
			return err
		}
		body, err := engine.NormalizeAIEvidencePayload(claim.CommandType, claim.Body.Payload)
		if err != nil {
			return err
		}
		if fact.Turn != claim.Turn || fact.CommandID != claim.CommandID || fact.CommandType != claim.CommandType || fact.EventType != claim.Body.EventType || !bytes.Equal(payload, fact.CommandPayload) || !bytes.Equal(payload, fact.BodyPayload) || !bytes.Equal(payload, body) {
			return fmt.Errorf("actual early body differs from consumed evidence")
		}
	} else if claim.Rejection != nil && claim.Body == nil {
		if len(rejections) != 1 || len(bodies) != 0 || parent.RejectionSchema != engine.AIRejectionObservationVersion {
			return fmt.Errorf("actual early rejection unavailable/ambiguous")
		}
		n, err := ordinal(rejections[0])
		if err != nil {
			return err
		}
		fact, err := admitActorRejectionFact(rejections[0].Observation, scope.PlayerID, n, scope.Turn)
		if err != nil {
			return err
		}
		body, err := engine.NormalizeAIEvidencePayload(claim.CommandType, fact.CommandPayload)
		if err != nil {
			return fmt.Errorf("actual rejected request payload unavailable: %w", err)
		}
		wanted := *claim.Rejection
		wanted.CommandPayload, err = engine.NormalizeAIEvidencePayload(claim.CommandType, wanted.CommandPayload)
		if err != nil {
			return err
		}
		if fact.Notification.Turn != claim.Turn || fact.Notification.CommandID != claim.CommandID || fact.CommandType != claim.CommandType || !bytes.Equal(body, payload) || !reflect.DeepEqual(fact, wanted) {
			return fmt.Errorf("actual early rejection differs from consumed evidence")
		}
	} else {
		return fmt.Errorf("invalid consumed early evidence disposition")
	}
	return nil
}
