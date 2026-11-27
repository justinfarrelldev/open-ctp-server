# Post-command fog and receipt projection

- [x] Red: `TestCommandObservation` did not build before the producer existed. Green: compare fresh fog state and full AIInput bytes for two viewers, a legacy unidentified queue, local and changed-world paths, invalid incoming fog before viewer selection, and empty viewer after admission. Compare replacement fog overlay/timer errors (including both at once) with the full projector.
- [x] Share the synchronous, post-Apply admission and inspector's read-only pin. Record all players' fog before projecting one ordinary (not controller-only) view. Identify queues after fog, using a new viewer inspector: carry only the city ID index, prepared tile indices and runtime. Recheck overlay and timer constraints on replacement fog without scanning unrelated scheduler history. No validation flag, cached receipt, context from the caller, or proof attached to a mutable State.
- [x] Keep the original storage admission after the timing clock callback. No command prefix, normalization, batch writer, journal, persistence, public projection or receipt format change.
- [x] Review: `Vision.cpp`'s `IsVisible`, `GetLastSeen` and `AddUnseen` distinguish current sight from remembered cells. Neither viewer filtering nor the fog writer's inspection of currently visible cells changed. The full projector still reads fresh retained movement orders; updated its existing selector inventory for the extracted function name.
- [x] Exercise PG97 accept, broken post-Apply fog, and partial rejection/re-admission. Compare ordered SQL receipt/event/outbox/exploration rows plus canonical and part hashes against independent control restores.

## PG97 measurement

Control `c3fb1b2d`, PG16, 9,800 tiles, independent restores of `huge-seven/established-ai/world.dump`. Instrument actual entries into `validateStateWithRuntime` (the full ValidateState body), and actual tile ID lookup scans inside `PrepareTileInspections` after its empty-work guard. Count **only post-Apply through state encoding**, including work later rolled back or repeated in recovery. The counts are invocations, not estimates of individual tile visits.

| PG97 path | Full validations, before → after | Tile-index scans, before → after |
| --- | ---: | ---: |
| Accept rev98–101 (two social policy commands, move, pass) | 12 → 8 | 8 → 4 |
| Rev99 locked suffix rejected by factory; rollback/recover rev98 | 9 → 6 | 6 → 3 |
| Inject bad overlay in incoming post-Apply fog at rev100; recover rev98 | 10 → 7 | 6 → 3 |
| Inject bad overlay in **replacement** fog at rev100, before projection; recover rev98 | 11 → 7 | 7 → 4 |

Bad incoming fog fails in visibility before any tile scan on both arms. Bad replacement fog still fails at projection: on the failed command, 2 → 1 full admissions and 1 → 1 tile scans. Neither failure reaches storage. Final canonical hashes: rev101 `41d0d85a3cf9269386b05953ada2398315b6e6baa63f139a891304b7541bf0e7`, recovered rev98 `bcca6082065ba8320fb4439d148c9c6459bba797180231d6c65ea4c7fa015949`. All ordered SQL row hashes match, including 101 receipts, 102 events, 102 outbox rows and 14 exploration rows on accept.

Summed fog + projection elapsed including replacement fog checks, four-command accept: 243.6 → 183.0 ms; second pair 246.9 → 224.5 ms. Including independent state encoding: 617.9 → 651.4 ms and 636.6 → 778.6 ms. These are shared-host observations, **not an end-to-end latency win**.

Local reproduction: from the repository root set `v=$(git rev-parse --path-format=absolute --git-common-dir)/verification/huge-seven`, `export CTP_AI97_FIXTURE=$v/established-ai`, `d=$v/post-command-observation`. Run `bash "$d/final-run.sh" OUTPUT prefix accept` (also `reject`, `fog`) and `bash "$d/replaced-fog-run.sh" OUTPUT prefix fog` on control and candidate checkouts. Compare `*.rows`, `canonical.sha`, `parts.sha` and trace between `post-start` and `post-finish`/`post-failure` in each log. The helper uses the same native source-prefix dispatcher on both arms. Captures and overlays are in `$d` (`base-check-*`, `final-check-*`, `*-replaced-fog`).

Validation: `go test ./internal/gameplay/{engine,visibility,service}` with the retail data tree, `CTP_ORIGINAL_AI_INSTALLATION=$CTPCLIENT/ctp2` and `CTP_MOVE_ORDER_FRONTIER=$v/shared-rules-rounds/after/move-order.json`; focused command observation tests also pass under `-race`.
