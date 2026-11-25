# Native Gaia countdown and victory

- [x] Verify `GaiaController::StartCountdown`, `TotalCountdownTurns`, `TurnsToComplete`, the final `CtpAi_ProcessMatches` branch and `Player::EndTurn`.
- [x] Start a qualified AI countdown once in the supported final matching path, using the longest pinned duration with checked 32-bit arithmetic.
- [x] Resolve the due countdown after ordinary PlayerEnd ecology. Cancel when the retained prerequisites are lost; consume the real End event and any pending city rush tails without starting another actor or year.
- [x] Keep legacy Gaia activation and victory evaluation off the selected source profile. Validate the source winner, terminal frontier and End callback record on reload.
- [x] Basic maximum-duration, repeat start, overflow and due/pending/cancel tests; focused Gaia/end/score/bombard regressions.
- [x] Expose the qualifying human's ordinary activation command and own retained deadline. Recheck the same source round and prerequisites under the command lock; reject repeats and caller-supplied dates.
- [ ] All positive prerequisite construction and announcement paths, mixed-mode activation, and whole-game replay remain separate.
