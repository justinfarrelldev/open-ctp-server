# Closed source-dispatch scheduler admission

- [x] Reproduce the historical-slot PG97 inventory on current HEAD `0547e500`, not the older sealed-history base. Count only between `SCAN_START` and `SCAN_END` of a real `BatchedAIDriver.Drive` on an independently restored PG16 database.
- [x] Open an engine-private dispatch frontier from the original uninterrupted background context. Consume the raw read at its first known handler input; verify the same pinned rules and discard the read on writer entry, on factory entry, or when the iteration exits. A detached codec copy does not inherit raw admission. Unclassified callbacks, borrowed contexts (including a rebound to background), public reference checks, factory return checks, service verifier and CAS paths retain independent validation.
- [x] Use the same dispatcher scope for Begin/End ordinal transitions, phase/economic/physical FIFO entry and completion, and the accepted matched-move callback writers. On arbitrary changes inside these classified writers, derive live dependencies from the **candidate**: all evaluated goals and all non-constructor Work replay, and every occupied Work slot participates (not just the actor). The only non-nil Work outside this scope is the exact empty constructor for an unoccupied slot under the actual Goal catalog. No reused result for occupied roster, fog, physical, participant, or historical matching joins. Exact FIFO/header-only writers keep their separate dirty Work and generation/FIFO dependency masks; normalized or otherwise unrecognized images get the live replay. Global scheduler envelope, initial birth registry/Work joins, global goal rows, and turn checks around the scheduler keep cold diagnostic order.
- [x] Red/green/refactor: missing scoped APIs failed the first tests. Added controls for exact dormant writer content, a newly occupied slot, global archive versus bad foreign Work and invalid FIFO, same-revision in-place edits after invalidation, entered header parity, failed ordinal rollback, and borrowed dispatcher/session contexts. Refactor shares the original ordered scheduler scanner and per-pass participant read rather than adding a parallel validator implementation.
- [x] Source review: `GameEventManager.cpp:168/174` (AfterCurrent/Tail), `PlayerEvent.cpp:295/624/646/695` (ordinary FIFO tails), `ctpai.cpp:805/1367` (matching order and Begin callbacks), `scheduler.cpp:550/701/934` (Sort, Match, real squad births). The lane changes admission only, not body effects, source order, worker publication, CTP code, persistence, or lock ownership.

## Paired PostgreSQL replay

Evidence and rerunner: `$GIT_COMMON_DIR/verification/huge-seven/historical-slot-1795752184/closed-dispatch-pair/` (`run.sh`, `count.py`, `closed_counts.py`, `baseline/`, `committed/`). Instrumentation is Go overlay only. Counts for the complete Drive on `0547e500` versus `fa0877f9`:

| Metric | Baseline | Closed dispatch |
|---|---:|---:|
| Full scheduler sweeps | 247 | 152 |
| Slot calls in full sweeps | 7,904 | 4,864 |
| Slots in new dispatch live scopes | 0 | 855 |
| Slots in pre-existing selected writer paths | 42 | 42 |
| All `validateSchedulerSlotWork` calls | **7,946** | **5,761** |

2,185 fewer slot calls (27.5%). The 95 newly selected points break down as 31 references, 25 frame/ordinal calls (including candidate checks), 27 completions (including inserted and owned completion forms), and 12 FIFO entries. These groups are disjoint by stack; their definitions include more call sites than the historical checklist's narrow frame and completion origins. All 34 `validateStateWithRuntime` scans remain. The 1,844 archived Matching pass iterations and 247 Sort comparisons are unchanged. The reduction does not imply an equivalent reduction in replay CPU; most skipped slots are exact unoccupied constructors.

Both restores started at rev97 `ccd3540ac35a94b4d7232da07fbb281c77a12714ac1f6b43c6981cbacd0f8215` and submitted `set-social-policy`, `set-social-policy`, `move-unit`, `pass`. Both reached rev101 `41d0d85a3cf9269386b05953ada2398315b6e6baa63f139a891304b7541bf0e7`. The sorted SQL rows compare byte-for-byte: 101 receipts, 102 events, 102 outbox, 14 exploration records. Measured Drive times were 18.150 s on baseline, 14.265 s on the pre-commit candidate and 22.925 s on the committed replay, with concurrent suites. The contention and opposite timing signs preclude a causal latency or three-round handoff claim.

- [x] Engine vet and focused differential tests. No integrated freeze-manifest refresh in this lane.
- [x] With the ignored CTP2 checkout symlink and installed `CTP_ORIGINAL_AI_INSTALLATION`, `CTP_ECONOMIC_FRAME_CAPTURES`, `CTP_MOVE_ORDER_FRONTIER`, and `CTP_NATIVE_BATCH_CAPTURE`, both engine and service suites passed (`installed-final.log`). Source-dispatch engine race controls and the locked-decision/service race suite passed (`race-final.log`, `race-commit-focused.log`, `service-race.log`). The first attempt failed on missing relative retail assets; no engine or fixture expectations changed. Integrated `go test ./...` and the whole-round latency gate were not run in this lane.
