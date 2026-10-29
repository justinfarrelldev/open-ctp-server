package ai

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

const SettlementMemoryVersion = "ctp2-observed-settlement-memory-v1"
const MaxSettlementMemoryBytes = 8 << 20

type SettlementIdentity struct {
	GameID    int64  `json:"game_id"`
	PlayerID  string `json:"player_id"`
	RulesHash string `json:"rules_hash"`
	AIHash    string `json:"ai_hash"`
}
type SettlementCityHistory struct {
	ID              string `json:"id"`
	TileID          string `json:"tile_id"`
	X               int    `json:"x"`
	Y               int    `json:"y"`
	Population      int    `json:"population"`
	InfluenceRadius int    `json:"influence_radius"`
}
type SettlementMemory struct {
	Version      string                        `json:"version"`
	Identity     SettlementIdentity            `json:"identity"`
	Grid         retail.AnalysisGridConfig     `json:"grid"`
	OriginX      int                           `json:"origin_x"`
	OriginY      int                           `json:"origin_y"`
	LastRevision int64                         `json:"last_revision"`
	LastTurn     int                           `json:"last_turn"`
	Bounds       retail.EmpireBoundsCheckpoint `json:"bounds"`
	Cities       []SettlementCityHistory       `json:"cities,omitempty"`
}

func settlementHashValid(value string) bool {
	if len(value) != 64 || value != strings.ToLower(value) {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}
func validateSettlementIdentity(identity SettlementIdentity) error {
	if identity.GameID < 1 || strings.TrimSpace(identity.PlayerID) == "" || !utf8.ValidString(identity.PlayerID) || !settlementHashValid(identity.RulesHash) || !settlementHashValid(identity.AIHash) {
		return fmt.Errorf("invalid settlement game/actor/rules/catalog identity")
	}
	return nil
}
func validateSettlementMemory(ctx context.Context, memory SettlementMemory, expected SettlementIdentity) error {
	if ctx == nil {
		return fmt.Errorf("settlement memory requires context")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := validateSettlementIdentity(expected); err != nil {
		return err
	}
	if memory.Version != SettlementMemoryVersion || memory.Identity != expected || memory.LastRevision < 0 || memory.LastTurn < 0 || len(memory.Cities) > retail.MaxAnalysisGridCells {
		return fmt.Errorf("unsupported/foreign settlement memory")
	}
	grid := memory.Grid
	if grid.Width <= 0 || grid.Height <= 0 || grid.Resolution != 1 || grid.Width > retail.MaxAnalysisGridCells/grid.Height {
		return fmt.Errorf("invalid settlement memory geometry")
	}
	bounds, err := retail.RestoreEmpireBounds(memory.Bounds)
	if err != nil {
		return err
	}
	if (memory.Bounds.Initialized && memory.Bounds.Grid != grid) || (bounds == nil && len(memory.Cities) > 0) {
		return fmt.Errorf("settlement history/bounds mismatch")
	}
	previous := ""
	for _, city := range memory.Cities {
		if err := ctx.Err(); err != nil {
			return err
		}
		if strings.TrimSpace(city.ID) == "" || !utf8.ValidString(city.ID) || city.ID <= previous || strings.TrimSpace(city.TileID) == "" || !utf8.ValidString(city.TileID) || city.X < 0 || city.Y < 0 || city.X >= grid.Width || city.Y >= grid.Height || city.Population <= 0 || int64(city.Population) > math.MaxInt32 || city.InfluenceRadius < 0 || city.InfluenceRadius > 64 {
			return fmt.Errorf("invalid/unordered own city settlement history")
		}
		previous = city.ID
	}
	return nil
}

// EncodeSettlementMemory is a bounded component codec, not authentication or a
// complete controller save. Whole command+AI-memory atomicity belongs to the
// ordinary authority gateway; this identifies exactly which component bytes.
func EncodeSettlementMemory(memory SettlementMemory) ([]byte, string, error) {
	if err := validateSettlementMemory(context.Background(), memory, memory.Identity); err != nil {
		return nil, "", err
	}
	raw, err := json.Marshal(memory)
	if err != nil {
		return nil, "", err
	}
	if len(raw) > MaxSettlementMemoryBytes {
		return nil, "", fmt.Errorf("settlement memory exceeds size bound")
	}
	sum := sha256.Sum256(raw)
	return raw, hex.EncodeToString(sum[:]), nil
}
func DecodeSettlementMemory(ctx context.Context, raw []byte, hash string, expected SettlementIdentity) (SettlementMemory, error) {
	if ctx == nil {
		return SettlementMemory{}, fmt.Errorf("settlement memory requires context")
	}
	if err := ctx.Err(); err != nil {
		return SettlementMemory{}, err
	}
	if len(raw) == 0 || len(raw) > MaxSettlementMemoryBytes || !settlementHashValid(hash) {
		return SettlementMemory{}, fmt.Errorf("invalid settlement memory size/digest")
	}
	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != hash {
		return SettlementMemory{}, fmt.Errorf("settlement memory digest mismatch")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var memory SettlementMemory
	if err := decoder.Decode(&memory); err != nil {
		return SettlementMemory{}, fmt.Errorf("settlement memory JSON: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return SettlementMemory{}, fmt.Errorf("settlement memory has trailing data")
	}
	if err := validateSettlementMemory(ctx, memory, expected); err != nil {
		return SettlementMemory{}, err
	}
	canonical, err := json.Marshal(memory)
	if err != nil {
		return SettlementMemory{}, err
	}
	if !bytes.Equal(canonical, raw) {
		return SettlementMemory{}, fmt.Errorf("settlement memory is not canonical")
	}
	return memory, nil
}
