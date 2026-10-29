package retail

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"strings"
	"unicode/utf8"
)

const MaxRallyPassCheckpointBytes = 8 << 20

// EncodeRallyPass is a bounded canonical component codec, not an authentication
// signature, physical membership proof or ordinary command/work transaction.
func EncodeRallyPass(pass *RallyPass) ([]byte, string, error) {
	if pass == nil {
		return nil, "", fmt.Errorf("rally pass is unavailable")
	}
	cp := pass.Checkpoint()
	if err := validateRallyPassCheckpoint(context.Background(), cp, cp.Identity, cp.TaskID, cp.Grid); err != nil {
		return nil, "", err
	}
	raw, err := json.Marshal(cp)
	if err != nil {
		return nil, "", err
	}
	if len(raw) > MaxRallyPassCheckpointBytes {
		return nil, "", fmt.Errorf("rally checkpoint exceeds bound")
	}
	sum := sha256.Sum256(raw)
	return raw, hex.EncodeToString(sum[:]), nil
}
func DecodeRallyPass(ctx context.Context, raw []byte, hash string, identity ScheduleIdentity, taskID string, grid AnalysisGridConfig) (*RallyPass, error) {
	if err := scheduleContext(ctx); err != nil {
		return nil, err
	}
	if len(raw) == 0 || len(raw) > MaxRallyPassCheckpointBytes || !validScheduleHash(hash) {
		return nil, fmt.Errorf("invalid rally checkpoint size/hash")
	}
	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != hash {
		return nil, fmt.Errorf("rally checkpoint digest mismatch")
	}
	var cp RallyPassCheckpoint
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&cp); err != nil {
		return nil, err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return nil, fmt.Errorf("rally checkpoint has trailing data")
	}
	if err := validateRallyPassCheckpoint(ctx, cp, identity, taskID, grid); err != nil {
		return nil, err
	}
	canonical, err := json.Marshal(cp)
	if err != nil || !bytes.Equal(raw, canonical) {
		return nil, fmt.Errorf("rally checkpoint is not canonical")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return &RallyPass{checkpoint: cp}, nil
}
func validRallyPassID(id string) bool {
	return strings.TrimSpace(id) != "" && utf8.ValidString(id) && len(id) <= 4096
}
func validRallyActionID(id string) bool {
	const prefix = "retail-rally-action-"
	return strings.HasPrefix(id, prefix) && validScheduleHash(strings.TrimPrefix(id, prefix))
}
func validateRallyPassCheckpoint(ctx context.Context, cp RallyPassCheckpoint, identity ScheduleIdentity, taskID string, grid AnalysisGridConfig) error {
	if err := scheduleContext(ctx); err != nil {
		return err
	}
	if err := validateScheduleIdentity(identity); err != nil {
		return err
	}
	if cp.Schema != RallyPassSchemaVersion || cp.Identity != identity || cp.TaskID != taskID || cp.Grid != grid || !validRallyPassID(taskID) || len(taskID) > 256 || cp.LastRevision < 0 || len(cp.SourceIDs) > MaxRallyPassAgents || len(cp.Order) != len(cp.SourceIDs) || len(cp.Advances) > len(cp.SourceIDs) {
		return fmt.Errorf("foreign/invalid/unbounded rally checkpoint")
	}
	if _, _, err := analysisGridDimensions(grid); err != nil {
		return err
	}
	if grid.Resolution != 1 {
		return fmt.Errorf("rally checkpoint requires exact public geometry")
	}
	seen := make(map[string]bool, len(cp.SourceIDs))
	for _, id := range cp.SourceIDs {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !validRallyPassID(id) || seen[id] {
			return fmt.Errorf("invalid/duplicate original rally slot")
		}
		seen[id] = true
	}
	ordered := make(map[string]bool, len(cp.Order))
	for _, id := range cp.Order {
		if !seen[id] || ordered[id] {
			return fmt.Errorf("rally temporary list is not original-slot permutation")
		}
		ordered[id] = true
	}
	// Replay ONLY source temporary-list bookkeeping, not world actions. A valid
	// digest/permutation alone cannot justify a cursor jump or arbitrary reordering.
	order, cursor, completedPairs, _, err := replayRallyPassProgress(ctx, cp.SourceIDs, cp.Advances)
	if err != nil {
		return err
	}
	if cp.Cursor != cursor || !reflect.DeepEqual(cp.Order, order) {
		return fmt.Errorf("rally cursor/list differs from source progress")
	}
	if cp.ReadyForGoal && !cp.Done || cp.Failed && (!cp.Done || cp.ReadyForGoal) || cp.Done && (cp.Pending != nil || cp.Pair != nil || cp.Stage != "done") || !cp.Done && cp.Stage == "done" || cp.Done && !cp.ReadyForGoal && !cp.Failed && cp.Cursor != len(cp.Order) {
		return fmt.Errorf("invalid rally terminal state")
	}
	if cp.Serial > uint64(len(cp.SourceIDs))*3 || cp.Serial < uint64(completedPairs) || cp.Serial > 0 && cp.Pending == nil && cp.LastReceipt == nil {
		return fmt.Errorf("invalid rally action sequence")
	}
	partialMax := uint64(0)
	if cp.Pair != nil {
		switch cp.Stage {
		case "select":
			partialMax = 1
		case "after-primary":
			partialMax = 1
			if cp.Pending != nil {
				partialMax++
			}
		case "after-counter":
			partialMax = 2
			if cp.Pending != nil {
				partialMax++
			}
		}
	} else if cp.Done && (cp.ReadyForGoal || cp.Failed) {
		partialMax = 3
	}
	if cp.Serial > uint64(completedPairs)*3+partialMax {
		return fmt.Errorf("rally action sequence exceeds historical phase progress")
	}
	if cp.LastReceipt != nil && (cp.Serial == 0 || !validRallyActionID(cp.LastReceipt.ActionID) || !validScheduleHash(cp.LastReceipt.OutcomeHash)) {
		return fmt.Errorf("invalid rally action receipt")
	}
	if cp.Pair == nil {
		if cp.Pending != nil || !cp.Done && cp.Stage != "select" {
			return fmt.Errorf("rally stage has no pair")
		}
	} else {
		pair := cp.Pair
		if cp.Done || cp.Cursor >= len(cp.Order) || pair.PrimaryID != cp.Order[cp.Cursor] || !seen[pair.PartnerID] || pair.PrimaryID == pair.PartnerID || pair.Countermove.Estimated && !pair.Countermove.Known || cp.Stage != "select" && cp.Stage != "after-primary" && cp.Stage != "after-counter" || !pair.Promote && cp.Stage != "select" {
			return fmt.Errorf("invalid rally pair/stage")
		}
		if cp.Stage == "select" && cp.Pending == nil {
			return fmt.Errorf("rally selected pair lacks its first body")
		}
	}
	if cp.Pending != nil {
		action := *cp.Pending
		if cp.Pair == nil || action.Serial != cp.Serial || action.Serial == 0 || action.Revision < 0 || action.Revision > cp.LastRevision || action.ID != rallyActionID(cp, action) || !action.Destination.Known || action.Destination.X < 0 || action.Destination.Y < 0 || action.Destination.X >= grid.Width || action.Destination.Y >= grid.Height || action.ActorUnits < 1 || action.ActorUnits > 12 || action.OtherUnits < 1 || action.OtherUnits > 12 || action.Estimated != cp.Pair.Estimated {
			return fmt.Errorf("invalid/rebound rally pending action")
		}
		primary, partner := cp.Pair.PrimaryID, cp.Pair.PartnerID
		switch action.Kind {
		case RallyMovePrimary:
			if cp.Stage != "select" || !cp.Pair.Promote || action.ActorID != primary || action.OtherID != partner {
				return fmt.Errorf("invalid primary rally action")
			}
		case RallyMoveCounter:
			if cp.Stage != "after-primary" || !cp.Pair.Promote || !cp.Pair.Countermove.Known || !cp.Pair.Countermove.Value || action.ActorID != partner || action.OtherID != primary {
				return fmt.Errorf("invalid reciprocal rally action")
			}
		case RallyGroup:
			if action.ActorID != primary || action.OtherID != partner {
				return fmt.Errorf("invalid rally grouping action")
			}
		default:
			return fmt.Errorf("unsupported rally action kind")
		}
	}
	return ctx.Err()
}
