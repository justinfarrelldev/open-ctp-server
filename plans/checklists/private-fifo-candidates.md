# Private FIFO candidates — engine lane

- [x] Count complete `scanNativeSourceSchedulerWork` calls in real PG16 command replay on isolated `e253f91e`. Do not use a prior branch count as this base.
- [x] Keep actor, selected participant, rules, turn and world fixed. Admit only a closed entry delta (actual head to Current, original tail in order, exact callback ordinal/generation and entered clocks). Still run the header/Director before the scheduler, and empire/wormhole/FIFO/year validation after it. Preserve all manual writer/codec copies. A changed writer representation gets full validation; no durable receipt or revision cache.
- [x] Check the released `PlayerEvent.cpp:295–387` phase tail sequence. The normalized private trial's reference admission precedes insertion; insertion **only** validates the FIFO. Compare the combined exact tail append + consumption to the *pre-insertion* image, not to an assumed-admitted post-body state. No reuse on a borrowed poll or different runtime.
- [x] Audit scheduler dependencies. No bodies, sight, rosters, cursor fields, strategy inputs, or histories change. Historical reference `Generation`/`NextSerial` upper bounds can only widen. Active matching `Batch` (exact generation), `Paired` (pending head/queue/entered clocks) and `RuinFollowup` (exact callback) replay **their own slot**, in source index order. Archived passes can't be pending: the paired/ruin pending paths require the current pass, and archived batch work skips the live-body equality check. Initial archives, cross-slot goal assignment/sequence uniqueness and scalar observer/cache header have no new facts.
- [x] Keep the full path for proposal lifecycles/pending diplomacy, first Begin/round and invocation writes, foreign BuyFront, CreatedArmy/CreateUnit transitions, non-allowlisted entries and general handler outputs. Waiting human Sort binds the same ProcessMatches serial across Queue + Current, and neither phase-tail delta creates or removes one. City/annual/ruin created-army witnesses stay in place. Actual vision *writes* still have their separate guarded vision receipt.
- [x] Test exact deltas, last-slot corruption, error ordering/rollback, sensitive matching rows, Sort and excluded heads. Full-vs-incremental work control with identical admitted input: full-path overlay RED (70 vs 70 allocations); GREEN (31 vs 70). Installed engine, vet, focused race and actual captured vision equivalence passed. Initial engine invocation lacked the ignored `ctp2` fixture directory; rerun used a symlink to the main checkout's released data.
- [x] Finish comparing three-round sweep counts and identical ordered input/handoff hashes. Aggregate freeze/latency gate belongs to the parent.

## Captured counts, not latency estimates

`git rev-parse --absolute-git-dir` → `verification/fifo-candidates/` contains `instrument.py`, graph overlays, PG restore runners, logs, `summarize.py` and `rounds.py`. Restore the same `huge-seven/established-ai/world.dump` with migrations 162000–165000. Count inside `SCAN_START`…`SCAN_END` of `Drive`, including rev101 closure:

| Drive revision | 97 | 98 | 99 | 100 | 101 | Total | Entry candidates | Consumption candidates |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| e253f91e | 201 | 38 | 333 | 42 | 4 | 618 | 70 | 66 |
| Lane | 201 | 38 | 275 | 42 | 4 | 560 | 18 | 60 |

**58 fewer full sweeps (9.4%)**, with unchanged four bodies (`set-social-policy`, `set-social-policy`, `move-unit`, `pass`) and rev101 canonical hash `41d0d85a3cf9269386b05953ada2398315b6e6baa63f139a891304b7541bf0e7`. The previous 614 was from the pre-combination read-epochs lane: this base has two input sweeps each under `runSchedulerMatchingPrefix` and `continueStrategicSelection` → `beginPrivateWriterSuccessor`. Count entry candidates by the entire stack (four remaining full sweeps call through the new FIFO publisher).

Ordinary world-writing consumptions still require independent candidate admission **in this lane**. For example matched-move processing can change orders/army work after insertion, motivation processing changes a diplomatic row before insertion, and a phase wrap changes the server turn. None can inherit admission merely because `finishPrivateInsertedEvent` or `finishOwnedEvent` was called. This is not a lower bound on further structural reductions.

## Three real human handoffs

Using the `move-prefix-rounds/after/probe.go` game/worker driver against each build (no service, plan or matching overlays), count from `generated and started` through each `PLAYABLE` marker. This includes each pass, the AI worker and handoff decode. Eight nonhuman participants and the same 104 ordered submission hashes. Captured handoff canonical hashes at revisions 44, 76 and 108 match byte-for-byte.

| Round → revision | Full sweeps before → after | Entry before → after | Consumption before → after |
|---|---:|---:|---:|
| 1 → 44 | 5005 → 4573 | 606 → 222 | 573 → 525 |
| 2 → 76 | 5177 → 4717 | 582 → 170 | 549 → 501 |
| 3 → 108 | 5201 → 4741 | 582 → 170 | 549 → 501 |

**15,383 → 14,031** (1,352 fewer complete sweeps, 8.8%). The last two established rounds each remove 460. These are counters from instrumented, concurrent runs, not latency measurements or an aggregate release gate.
