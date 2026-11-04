# Orange turn stall investigation (game 137)

## Confirmed observations

- Client screenshot: `images/server-possible-issue.png` in the client repository, showing 3480 BC and the orange turn indicator.
- Local database: latest game is 137, `Julius Caesar's Local Game`.
- Canonical phase (not the legacy `world_turn_states.turn_number` column): sequential turn 27, active player index 2, actor `account-404` (Greek AI).
- Revision is 217; last committed event is the human pass at `2026-11-04 17:59:21 UTC`. Repeated reads during investigation showed no progress.
- Barbarians are `account-407`. Greek/barbarian contact was established on turn 27.

## Root cause

`internal/gameplay/ai/ai.go:diplomacyCandidates` synthesizes union proposals directly from projected diplomatic relations, without checking whether the projection advertises a legal union action for that target.

The visibility layer already removes diplomacy actions targeting barbarians (`internal/gameplay/visibility/visibility.go`, legal-action filtering). However, the legacy AI planner bypasses that filter when synthesizing union proposals.

On a read-only copy of the saved state, visibility projection and `ai.Plan` complete in about 0.24 seconds. The highest-ranked candidate is:

```json
{
  "type": "propose-agreement",
  "payload": {
    "proposal_id": "ai-union-account-404-account-407",
    "target_player_id": "account-407",
    "kind": "union"
  }
}
```

Its score is 430, ahead of a valid-looking slaver movement candidate (150) and pass (100). Applying that selected command to the copied state with `engine.Apply` returns `diplomacy proposal is invalid`. `playersCanRelate` excludes barbarians. No live commands or database mutations were used to reproduce this.

The driver returns immediately on submission failure, so it never reaches the lower-ranked candidates. `AIWorker.RunOnce` treats HTTP 403/409/422 failures as harmless and retries. Its next drive reads the same revision and selects the same proposal. `AIWorker.Run` only logs errors returned by `RunOnce`, explaining the missing logs. The running worker's repeated attempts are inferred from this code path and its CPU activity; debugger attachment was denied by the environment.

The original source also treats barbarians specially: `ctp2/ctp2_source_code/ctp2_code/robotcom/FrmState/fsdiplomat.cpp`, around line 174, skips normal diplomatic regard processing for player index zero.

## Recommended correction

1. Generate union candidates only when the viewer-safe projection advertises a corresponding legal union action. Do not infer diplomacy legality from contact alone.
2. Add a regression covering contact with barbarians and another covering normal-player union proposals.
3. Add bounded/aggregated diagnostics for repeated rejected AI choices at the same game/player/revision. Do not simply pass on every rejection: that would hide planner/authority disagreement.
4. Verify the saved snapshot can advance after the correction; restarting the unchanged binary alone will select the same rejected command again.

No production code or live game state was changed during this investigation. The temporary snapshot-specific diagnostic test was removed after use.
