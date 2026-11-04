# Orange turn diplomacy rejection loop

User priority before resuming combat/performance/full AI parity. Investigation:
`docs/orange-turn-investigation.md`. No subagents, no live game/database writes.

- [x] Reproduce synthetic barbarian contact and normal-player legal union cases
  RED→GREEN→refactor; derive diplomacy candidates from viewer-safe legal actions.
- [x] Preserve deterministic proposal identity/pending handling and reject malformed,
  mismatched, absent or non-union action permissions; no actor/hidden census guesses.
- [x] Bounded/aggregated safe worker diagnostics for repeated same game/player/
  revision rejection. Do not silently pass or retry an unchanged rejected choice
  unboundedly, or expose raw payload/backend errors/private state in logs.
- [x] Verify read-only saved game137 snapshot can make actual ordinary engine
  progress after fix; never submit live commands or edit live state.
- [x] Relevant planner/driver/worker/mode/privacy/replay tests and source self-review,
  coherent atomic unchanged-hook commit(s), preserving mixed WIP/index.
- [ ] Resume interrupted exact-health/combat, then performance, then entire AI goal.

Evidence/scope: `docs/orange-turn-fix.md`. Live game left unchanged. Full AI goal,
combat/exact-health integration and long-history performance acceptance remain open.
