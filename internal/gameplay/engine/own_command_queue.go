package engine

import (
	"context"
	"fmt"
	"sort"
)

const OwnCommandQueueVersion = "ctp2-owned-command-queue-v1"
const MaxOwnCommandQueueBytes = 8 << 20

// OwnCommandQueueObservation describes only future executable queue membership,
// NEVER historical success/failure. Complete empty IDs are known absence;
// missing/partial/oversized observations are unavailable. No payloads or foreign
// IDs are disclosed. The locked command verifier independently reads canonical
// queues when accepting any private-memory retirement claim.
type OwnCommandQueueObservation struct {
	Version     string   `json:"version"`
	GameID      int64    `json:"game_id"`
	PlayerID    string   `json:"player_id"`
	RulesHash   string   `json:"rules_hash"`
	CatalogHash string   `json:"catalog_hash"`
	Revision    int64    `json:"revision"`
	Sequence    int64    `json:"sequence"`
	Turn        int      `json:"turn"`
	Complete    bool     `json:"complete"`
	CommandIDs  []string `json:"command_ids"`
}

func (i *Inspector) OwnCommandQueue(ctx context.Context, actor string) (*OwnCommandQueueObservation, error) {
	if ctx == nil {
		return nil, fmt.Errorf("owned command queue requires context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s := i.state
	if s.AIControl == nil || s.AIControl.EvidenceVerificationVersion != AIEvidenceVerificationVersion {
		return nil, nil
	}
	if _, known := playerByIDValue(s, actor); !known {
		return nil, nil
	}
	out := &OwnCommandQueueObservation{Version: OwnCommandQueueVersion, GameID: s.AIControl.GameID, PlayerID: actor, RulesHash: s.Rules.ContentHash, CatalogHash: s.AIControl.CatalogHash, Revision: s.Revision, Sequence: s.EventSequence, Turn: s.Phase.Turn, CommandIDs: []string{}}
	// Conservative JSON escape allowance prevents allocating an oversized result.
	// Never return a truncated list as COMPLETE, including unknown legacy IDs.
	remaining := MaxOwnCommandQueueBytes - 1024
	for _, field := range []string{out.PlayerID, out.RulesHash, out.CatalogHash} {
		if len(field) > remaining/6 {
			return nil, nil
		}
		remaining -= len(field) * 6
	}
	for n, queued := range s.Policy.Queue {
		if n%256 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		if queued.ActorID != actor {
			continue
		}
		if queued.CommandID == "" || len(queued.CommandID) > (remaining-3)/6 {
			out.CommandIDs = nil
			return out, nil
		}
		remaining -= len(queued.CommandID)*6 + 3
		out.CommandIDs = append(out.CommandIDs, queued.CommandID)
	}
	sort.Strings(out.CommandIDs)
	for n := 1; n < len(out.CommandIDs); n++ {
		if n%256 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		if out.CommandIDs[n] == out.CommandIDs[n-1] {
			out.CommandIDs = nil
			return out, nil
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	out.Complete = true
	return out, nil
}
