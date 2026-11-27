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

## Review repair and held scheduler producer

- [x] `134af405`: keep the 32-slot dispatch mask out of the standalone cold work scan. Direct 33rd-slot and real PG97 DEFEND borrowed-`Err` tests both reproduced a false `nil` before the repair and then returned the same malformed Work diagnostic. The borrowed test does not change its admitted selected slot.
- [x] Audit remaining 152 cold sweeps. The 14 post-factory reference checks, 10 factory projection/state checks, and other unrestricted/state/savepoint boundaries stay cold. Choose the held BeginScheduler → ProcessMatches engine producer: it can re-admit selected Work without traversing every occupied slot. The frontier opens only on the detached actual Director Held event; its first scheduler check is cold. PRIMARY marks selected Work before squad/goal mutations. FIFO changes retain every non-producer witness in order; exact work heads and pending paired/ruin joins replay independently. A different writer/codec image compares actual slot contents and replays changed slots; changed diplomacy codec output, unexpected events, rules or non-writer header changes drop the frontier. Roster, sight, participant and pin writers are outside this scope. Global birth, goal lifetime/ownership and turn checks retain cold diagnostic order. Only the first ProcessMatches input consumes this producer frontier; the existing matching-loop admission owns later cycles. No frontier crosses a factory.
- [x] Red/green/refactor: tests cover missing API, a dirty foreign row plus an independent FIFO error, fallback on an unexpected birth witness, no inherited admission through a borrowed origin, and PRE plus PRIMARY cold-versus-scoped capture parity. Source check: `ctpai.cpp:686–727` nuclear PRE, `scheduler.cpp:364/550/1354–1384` class/sort/goal processing, and `GameEventManager.cpp:168/174` FIFO order; no body effects or queue order changed.

Paired independent PG16 runs (`repair-baseline/` and `producer-held/` in the evidence directory above):

| Whole Drive metric | After cold-mask fix | Held producer scope |
|---|---:|---:|
| Cold sweeps | 152 | 140 |
| Cold `validateSchedulerSlotWork` calls | 4,864 | 4,480 |
| Existing closed-dispatch live slot calls | 855 | 855 |
| Exact selected writer calls (all such paths) | 42 | 52 |
| Total slot calls | **5,761** | **5,387** |
| Archived Matching pass iterations | 1,844 | 1,760 |
| Sort provenance comparisons | 247 | 235 |
| Full archived Sort edge replays | 3 | 3 |

The 12 removed full sweeps saved 374 slot calls net, including historical work in occupied slots, not just dormant constructors. Ordered submissions, rev101 canonical SHA-256 and all four sorted SQL outputs still match byte-for-byte. Instrumented Drive logged 11.263 s vs 10.100 s on a shared host; no elapsed speedup claim. No state/savepoint/SQL changes.

- [x] Engine and service suites passed with installed fixtures; scoped tests and engine vet passed on the final writer code. See `cold-mask-red.log`, `producer-red.log`, `producer-installed.log`, and `producer-held-race.log` in the evidence directory. No integrated freeze-manifest refresh or whole-round timing gate.
