package ai

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

const StrategicDemandVersion = "ctp2-source-strategic-demand-cache-v1"

// Component value only. The owning actor-state phase must persist/replace this
// with its ordinary command CAS; this lane intentionally owns no checkpoint root.
type StrategicDemandCache struct {
	Schema           string                     `json:"schema"`
	Identity         ControllerIdentity         `json:"identity"`
	Generation       uint64                     `json:"generation"`
	AssessedRevision int64                      `json:"assessed_revision"`
	AssessedTurn     int                        `json:"assessed_turn"`
	CapturedRevision int64                      `json:"captured_revision"`
	CapturedTurn     int                        `json:"captured_turn"`
	ThroughSequence  int64                      `json:"through_sequence"`
	Baseline         ProductionHistoryCursor    `json:"baseline"`
	Offense          retail.StrategicUnitDemand `json:"offense"`
	Defense          retail.StrategicUnitDemand `json:"defense"`
	Ranged           retail.StrategicUnitDemand `json:"ranged"`
}

// CaptureStrategicDemand reads ONLY the admitted saved owner ledger, not a
// caller-provided census/demand. Pending or undrained outcome history is unknown.
func CaptureStrategicDemand(ctx context.Context, in ControllerInput) (StrategicDemandCache, bool, error) {
	ledger, err := GovernorBuildLedgerFromWork(ctx, in)
	if err != nil || ledger == nil {
		return StrategicDemandCache{}, false, err
	}
	resolved, err := resolvedGovernorBuildRequests(*ledger)
	if err != nil {
		return StrategicDemandCache{}, false, err
	}
	historical := in
	historical.EventSequence = ledger.Cursor.Sequence
	if resolved != len(ledger.Requests) || ledger.Draining || !governorRejectionsCurrent(historical, *ledger) || ledger.Cursor.ActorOrdinal != -1 {
		return StrategicDemandCache{}, false, nil
	}
	demand, err := ledger.Demand()
	if err != nil {
		return StrategicDemandCache{}, false, err
	}
	convert := func(role retail.UnitRole) retail.StrategicUnitDemand {
		d := demand.Roles[role]
		return retail.StrategicUnitDemand{BestAvailable: d.BestID != "", Desired: d.Desired, Maximum: d.Maximum}
	}
	cache := StrategicDemandCache{Schema: StrategicDemandVersion, Identity: in.Identity(), Generation: ledger.Generation, AssessedRevision: ledger.CreatedRevision, AssessedTurn: ledger.CreatedTurn, CapturedRevision: ledger.LastRevision, CapturedTurn: ledger.LastTurn, ThroughSequence: ledger.Cursor.Sequence, Baseline: ledger.Baseline, Offense: convert(retail.RoleOffense), Defense: convert(retail.RoleDefense), Ranged: convert(retail.RoleRanged)}
	if err := validateStrategicDemand(ctx, cache); err != nil {
		return StrategicDemandCache{}, false, err
	}
	return cache, true, nil
}
func validateStrategicDemand(ctx context.Context, c StrategicDemandCache) error {
	if ctx == nil {
		return fmt.Errorf("strategic demand requires context")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := validateControllerIdentity(c.Identity); err != nil {
		return err
	}
	if c.Schema != StrategicDemandVersion || c.Generation == 0 || c.AssessedRevision < 0 || c.CapturedRevision < c.AssessedRevision || c.AssessedTurn < 0 || c.CapturedTurn < c.AssessedTurn || c.CapturedTurn > math.MaxInt32 || c.ThroughSequence < 0 || !validProductionCursor(c.Baseline) || c.Baseline.ActorOrdinal != -1 || c.Baseline.Sequence > c.ThroughSequence {
		return fmt.Errorf("invalid strategic demand identity/chronology")
	}
	for _, d := range []retail.StrategicUnitDemand{c.Offense, c.Defense, c.Ranged} {
		if d.Desired < math.MinInt32 || d.Desired > math.MaxInt32 || d.Maximum < -1 || d.Maximum > math.MaxInt32 {
			return fmt.Errorf("strategic demand outside source bounds")
		}
	}
	return nil
}
func validateStrategicDemandInput(ctx context.Context, c StrategicDemandCache, in ControllerInput) error {
	if err := validateOwnedTransportInput(ctx, in); err != nil {
		return err
	}
	if err := validateStrategicDemand(ctx, c); err != nil {
		return err
	}
	if c.Identity != in.Identity() || c.CapturedRevision > in.Projection.Revision || c.CapturedTurn > in.Projection.Turn || c.ThroughSequence > in.EventSequence {
		return fmt.Errorf("foreign/future strategic demand cache")
	}
	return nil
}
func EncodeStrategicDemand(ctx context.Context, c StrategicDemandCache) ([]byte, string, error) {
	if err := validateStrategicDemand(ctx, c); err != nil {
		return nil, "", err
	}
	raw, err := json.Marshal(c)
	if err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(raw)
	return raw, hex.EncodeToString(sum[:]), nil
}
func DecodeStrategicDemand(ctx context.Context, raw []byte, hash string, in ControllerInput) (StrategicDemandCache, error) {
	var c StrategicDemandCache
	if len(raw) == 0 || len(raw) > 8192 {
		return c, fmt.Errorf("strategic demand cache byte bound")
	}
	sum := sha256.Sum256(raw)
	if hash != hex.EncodeToString(sum[:]) {
		return c, fmt.Errorf("strategic demand cache digest mismatch")
	}
	if err := decodeStrictControllerJSON(raw, &c); err != nil {
		return c, err
	}
	if err := validateStrategicDemandInput(ctx, c, in); err != nil {
		return StrategicDemandCache{}, err
	}
	canonical, _, err := EncodeStrategicDemand(ctx, c)
	if err != nil || string(canonical) != string(raw) {
		return StrategicDemandCache{}, fmt.Errorf("noncanonical strategic demand cache")
	}
	return c, nil
}
