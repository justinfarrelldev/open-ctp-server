package service

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	auth "github.com/justinfarrelldev/open-ctp-server/internal/auth"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
)

// DeadlineWorker submits one ordinary close per expired human window. A
// planning expiry is a round-complete, never an AI or conflict PASS.
type DeadlineWorker struct {
	service     *Service
	Clock       engine.Clock
	AfterCommit func(context.Context) error
}

func NewDeadlineWorker(service *Service) *DeadlineWorker {
	return &DeadlineWorker{service: service, Clock: service.sources.Clock}
}

func (w *DeadlineWorker) RunOnce(ctx context.Context) error {
	if w == nil || w.service == nil || w.service.store == nil || w.Clock == nil {
		return fmt.Errorf("gameplay deadline worker is not configured")
	}
	deadlines, err := w.service.store.FindDueGameplayDeadlines(w.Clock.Now().UTC().Unix())
	if err != nil {
		return err
	}
	for _, deadline := range deadlines {
		accountID, err := deadlineAccountID(deadline.PlayerID)
		if err != nil {
			return err
		}
		key := deadlineReceiptKey(deadline.GameID, deadline.PlayerID, deadline.DeadlineAt)
		kind := engine.CommandPass
		if deadline.PlanningTurn != 0 {
			kind = engine.CommandRoundComplete
			key = fmt.Sprintf("%s:plan:%d:%d", key, deadline.PlanningTurn, deadline.Revision)
		}
		_, err = w.service.ExecuteCommand(ctx, &auth.Session{AccountID: int(accountID), ExpiresAt: time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)}, CommandRequest{
			deadline:         &deadline,
			GameID:           deadline.GameID,
			ExpectedRevision: deadline.Revision,
			IdempotencyKey:   key,
			CommandID:        key,
			Type:             kind,
			Payload:          json.RawMessage(`{}`),
		})
		if err != nil {
			if StatusCode(err) == 409 {
				continue
			}
			return fmt.Errorf("closing due gameplay deadline for game %d: %w", deadline.GameID, err)
		}
		if w.AfterCommit != nil {
			if err := w.AfterCommit(ctx); err != nil {
				return fmt.Errorf("dispatching due gameplay deadline for game %d: %w", deadline.GameID, err)
			}
		}
	}
	return nil
}

func deadlineReceiptKey(gameID int64, playerID string, deadlineAt int64) string {
	return fmt.Sprintf("deadline:%d:%s:%d", gameID, playerID, deadlineAt)
}

func deadlineAccountID(playerID string) (int64, error) {
	accountID, ok := strings.CutPrefix(playerID, "account-")
	if !ok || accountID == "" {
		return 0, fmt.Errorf("due deadline has invalid player %q", playerID)
	}
	parsed, err := strconv.ParseInt(accountID, 10, 64)
	if err != nil || parsed < 1 {
		return 0, fmt.Errorf("due deadline has invalid player %q", playerID)
	}
	return parsed, nil
}

func deadlineMatches(s engine.State, actor, kind string, d store.DueDeadline, now time.Time) bool {
	current := s.Policy.Deadline
	p, ok := statePlayer(s, actor)
	if !ok || p.Controller != engine.ControllerHuman || p.Lifecycle != engine.PlayerActive || s.Terminal.Ended || s.Phase.ResolutionLocked || current == nil || current.PlayerID != actor || d.PlayerID != actor || current.AtUnix != d.DeadlineAt || current.PlanningTurn != d.PlanningTurn || current.AtUnix > now.Unix() {
		return false
	}
	if d.PlanningTurn != 0 {
		return kind == engine.CommandRoundComplete && d.PlanningTurn == s.Phase.Turn && (s.Phase.Mode == "hybrid" || s.Phase.Mode == "simultaneous") && (s.Policy.Stage == "" || s.Policy.Stage == "planning") && !slices.Contains(s.Policy.EarlyEnds, actor)
	}
	return kind == engine.CommandPass && s.Phase.Mode == "long_turn" && s.AsTurnPolicyState().ActivePlayer() == actor
}
