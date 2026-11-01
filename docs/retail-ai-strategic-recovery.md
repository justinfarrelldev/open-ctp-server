# Strategic persistent recovery at 23ce

Full scheduler/all40/all45/genericV2/native-games/9800 acceptance remains OPEN.
Recovery is not implementation completion or registry activation.

Persistent artifacts: `/home/justi/Projects/ctp-ai-parity-recovery/strategic/`.
The original clean recovery HEAD was
`23ce35eb9d2b1124664a5c27a8117feb9168e8d3`; branch
`retail-ai-strategic-recovery` has one writer. No resets, stashes, new worktrees,
source/client/assets changes or alternate CLI were used.

## Exact recovered code

`backups/current23ce/files.sha256` verifies ALL nine residual WIP files against
the cfc94f63 transcript's original manifest:

- `internal/gameplay/ai/scheduler_runtime_pending.go`
- `internal/gameplay/ai/scheduler_runtime_pending_guard_test.go`
- `internal/gameplay/ai/scheduler_runtime_pending_queue.go`
- `internal/gameplay/ai/scheduler_runtime_pending_queue_test.go`
- `internal/gameplay/ai/scheduler_runtime_pending_test.go`
- `internal/gameplay/engine/units.go`
- `internal/gameplay/rules/native_order_bodies.go`
- `internal/gameplay/rules/native_order_bodies_test.go`
- `internal/gameplay/rules/original_order_binding.go`

Seven original complete files came from 0a5cd8a0 row822 read results, independently
matched to fcf35240 row28 hashes. The tracked binding hunk was reconstructed from
fcf row27 and matches its original hash. The units marker condition and pending
cohort alias were reconstructed atop committed23ce, matching BOTH later cfc hashes.
Original412 and current23ce versions are separately backed up. Committed changes
were not blindly replayed. These unfinished files remain unactivated and unstaged:
old pending.add still omits Members/source callback/history binding; five registry
entries are NOT45 native bodies, and legacy special bodies are NOT source parity.

The six newest cfc ENV-getter WIP paths were recovered from recorded tool inputs,
then independently matched BYTE-FOR-BYTE to surviving Git blobs referenced by
`metadata/worktrees-before-restart/ctp-retail-ai-strategic-producers/index`:

- `docs/retail-ai-native-cell-environment-read.md`
- `internal/gameplay/engine/engine.go`
- `internal/gameplay/engine/native_public_works_effect.go`
- `internal/gameplay/engine/source_cell_environment.go`
- `internal/gameplay/engine/source_cell_environment_getter_test.go`
- `plans/checklists/retail-ai-strategic-producers.md`

`recovery-cfc-files.json` records exact blob IDs and SHA256s; `backups/cfc-last-index`
retains the originals before current documentation updates. The backup index was
READ ONLY, never installed as this worktree's index. It exposed no additional
founding implementation: cfc contains the grouped-founding source proposal/audit,
NOT a completed profile/body. Its getter preserves current raw environment,
unknown versus known0 and repeated root Tiles-envelope protection.

## Recovered context and unrecoverable artifacts

The full318-line fcf tool-write handoff matches SHA256
`ca28770ed5c0dc271cebb7836c5260ca6e2f4a64de30078e212da7fb97a02db6`.
The prior full handoff was reconstructed from 0a row844 RECOVERY-412 write plus
its recorded concatenation and a7 row788 handoff write; SHA256 is exactly
`7ac54686947d9bb0dcd8858257dccde8b81c3c0f9ca2d86576ed4c2e6d332861`.
The first historical read result was truncated; it was not treated as complete.
Extracted calls/text, complete handoffs and recovery scripts are persistent.

No identified WIP code path remains unrecovered. Deleted `/tmp` tar containers,
old temporary snapshots and complete historical validation log files cannot be
recovered byte-for-byte from code blobs; surviving transcript results are historical
evidence ONLY. Their old test claims are not new acceptance. Fresh validation logs
are saved persistently. Future backups/handoffs must not rely on `/tmp`.

## Fresh validation and remaining gates

Fresh missing-API RED preceded recovered ENV production writes (including a known
old fixture helper spelling error, not a runtime defect). Focused getter tests and
full selected-installation/actual-TEMP-PG engine/rules/AI suites passed in persistent
`logs/env-getter-{api-red,green}.log` and `logs/recovered-engine-rules-ai.log`.

The original hook checksum is preserved; BOTH freeze originals are backed up.
Full repository/race/vet/exact temporary freeze and normal-hook validation are
recorded separately when executed. No legacy fullgame test is native full-controller
acceptance. Actual typed scheduler callbacks, same-original-CAS historical roots,
all40 dynamic producers/all45 bodies, full death/city constructor dependencies,
native four-mode every-command replay/restart and whole-turn9800 remain required.
