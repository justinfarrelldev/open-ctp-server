# Scheduler read epochs — engine lane

- [x] Inspect the `private-branches-rounds` third-round CPU profile: 44.00 inclusive CPU seconds in scheduler lanes, 43.97 in slot work. `sweep-overlap` reported 847 sweeps, including 464 consecutive wire-equivalent inputs on its older build. Neither wire equivalence, unchanged revision, pointer identity nor timing proves safe reuse.
- [x] Share matching inputs, callback binding and event-entry scheduler facts under the actual admitted rules. Preserve the separate session-rules check when their values differ. Leave the released `ctpai.cpp:805` ProcessMatches/Process_Squad_Changes order and `scheduler.cpp:1093` processed-only DEFEND semantics unchanged.
- [x] Share raw callback reads and one successor FIFO input on audited whole-world publications. A normalized private trial still binds its own reference. Partial BeginScheduler, partial-field publications, borrowed `Err`, policy calls and unclassified handlers end the group. Every entered candidate is still checked.
- [x] Use one target read through synchronous bounds/budget/goal selection and pre-insertion checks. Reopen after borrowed polls. Between scheduler goal evaluations only carry numeric bounds along a non-writing path; invalid-goal removal drops them. Keep the independent post-squad-write check.
- [x] Use one admission for economic transition input and the mechanical frame advance; retain candidate admission and post-factory checks. Use the FIFO admission for synchronous governor transport and motivation/DEFEND reads, not after governor queue writes or a trial copy.
- [x] Replay PG16 established AI from rev97 through rev101 on `8cb31cb6` and `dc6bf4ad`. Same start `ccd3540ac35a94b4d7232da07fbb281c77a12714ac1f6b43c6981cbacd0f8215`, four observed bodies (`set-social-policy`, `set-social-policy`, `move-unit`, `pass`), final `41d0d85a3cf9269386b05953ada2398315b6e6baa63f139a891304b7541bf0e7`.

## Full sweeps, not estimates

Count one entry into `scanNativeSourceSchedulerWork` before launching lanes, inside `SCAN_START`…`SCAN_END` of `BatchedAIDriver.Drive`. A Go overlay logs the revision and call stack; nothing in production uses the log. Both PG16 instances restored the same `established-ai/world.dump` (SHA256 `d377640fe2323df61a507b032eab727c5d0a76f03679fccff24c6ee275342cb8`) and applied archive migrations 162000–165000 before replay. The older overlap report is not the baseline.

| Drive revision | 97 | 98 | 99 | 100 | 101 | Total |
|---|---:|---:|---:|---:|---:|---:|
| Base | 206 | 50 | 469 | 44 | 4 | 773 |
| Lane | 201 | 38 | 329 | 42 | 4 | 614 |

**159 fewer complete sweeps (20.6%).** Selected stack groups (not separate gains to add to the total):

| Read or boundary | Before | After |
|---|---:|---:|
| Ordinary FIFO input from runInline | 61 | 8 |
| Match input plus callback binding | 38 | 19 |
| Extra match input within already validated FIFO entry | 7 | 0 |
| City goal bounds | 10 | 2 |
| Governor transport / motivation inputs within FIFO entry | 6 | 0 |
| Revolt trial reference | 4 | 2 |
| Full entry candidate validation | 70 | 70 |
| Full consumption candidate validation | 66 | 66 |
| Country advancement rechecking original after policy factory | 8 | 8 |

Keep independent admission of the live command world even when the factory's by-value request snapshot passed its own post-return check. Keep independent Prepare/Apply, clone/codec, candidate-publication and other command/service boundaries. The eight remaining ordinary FIFO input sweeps follow partial ecology publication, vision, matched physical/matching paths; these are not covered by the whole-world completion contract. No claim that every remaining sweep is a lower bound, or that this micro-profile is the three-round latency gate.

Review artifact: `verification/scheduler-read-epochs` in this worktree's private git directory (`git rev-parse --git-dir`). `python summarize.py before/complete.log reviewed/log` checks capture hashes, bodies and counts; `groups.py` inventories selected stack families. The before/after probe overlays and restore runners are included. Use each runner at the corresponding source revision. `economic.log` compares the captured readiness transition to separate validation.

- [x] Red/green controls and final installed engine package (`CTP_ORIGINAL_AI_INSTALLATION=$CTPCLIENT/ctp2`, `CTP_ECONOMIC_FRAME_CAPTURES=.../slider-frames-ai97`), focused race, full-state parity on paired FIFO branches, same-revision last-slot corruption, borrowed context switching itself to background, post-factory mutations and partial-callback stop. Engine/race logs accompany the replay. The aggregate suite, three human handoffs, ordered SQL/trace and ordinary latency gate belong to the parent run.
