# Native huge-map cycle (row 470 evidence only)

- [x] Use a fresh tmpfs PostgreSQL container and session-local tables; do not patch installed data or read a game save.
- [x] Observe a generated 9,800-cell game through native empire and neutral closeout, then submit a year-two human command.
- [x] Measure and reduce typed per-cell copy work; verify against codec and allocation oracles.
- [x] Profile typed strategy reads; exercise constructor defaults, merged order and ownership against the raw Elements oracle.
- [x] Record timings, scope limits, and reproducible probe command without closing the master gate.

## Probe scope and reproduction

From this machine's worktree root, with `CTPCLIENT` pointing to the documented original-schema installation:

```sh
bash "$(git rev-parse --git-common-dir)/verification/native-huge-map-cycle-470/run.sh"
go test ./internal/gameplay/engine -run '^$' -bench '^BenchmarkOwnedCellEnvironment9800$' -benchmem -benchtime=3x
```

The manual probe builds a disposable entry point via Go overlay and starts the production HTTP router on a random loopback port. It seeds the *setup* roster in session-local tables in a new tmpfs PostgreSQL container; the map and all subsequent gameplay are generated and committed by the server. It does not load a prior save, read `.env`, patch the calendar, override AI decisions, or install SQL functions in a live database. No e2e/integration tests or original binaries run. One human, one AI empire, the managed source-zero participant, sequential mode, seed 991337, 70×140. The probe requests human commands over HTTP and drives each selected AI via the runtime's real driver; it is not a benchmark of worker polling, rate-limit saturation, SSE, or multiplayer networking. The inspector records canonical hashes, actor and timing, not fog, payloads or hidden game facts.

One 9,800-tile offline **copy**, not a whole turn: 274.4→18.6 ms, 75.2→2.67 MB, 2,793,046→29,403 allocations (`GOMAXPROCS=2`, 3 iterations). Cell envelope fixture: 286→5 allocations; two merged typed strategy goals: 22→2. Only typed guard-only cell envelopes avoid a codec round trip; raw duplicate/null/unknown checks, nested ownership and callback revalidation remain. Strategy numeric defaults match `StrategyRecord.cpp:2140` and the existing typed reader. No changed actions, priorities, RNG, map sizes, catalog pins, locks, visibility or scheduler configuration.

Live sample during concurrent development load: startup 11.55 s, first human HTTP PASS 84.84 s, AI empire `found-city` 137.04 s, neutral PASS 89.06 s, year-two human selected after 445.97 s from startup completion. The year-two fiscal HTTP command returned 200 and advanced revision 12→13. First probe's final receipt-count assertion incorrectly excluded the `game-start` receipt at revision one (`start_gameplay.go`); the observed 13 rows were correct for 12 player commands. That run is retained as a failed diagnostic, not reported as a green process exit. Two independently generated prefixes matched the exact canonical SHA256 at revisions 1–5. No inference about later-game, other modes, replay parity across *every* revision, or supported latency budgets.

The corrected probe on a **fresh world** completed: year two selected in **392.23 s** after startup, followed by an accepted **194.33 s** year-two human fiscal command. Total **593.03 s**, revision 13, 13 receipts. Both complete runs matched the canonical SHA256 at every pre-command revision 1–12; final confirmation hash `43c97659eaecad8ab1718c6a567c6a36ead132573a94f80d3e48f27e46c19f55`. This passes functional huge-map progression, **not interactive-speed acceptance**. The shared verification directory contains `confirmed.log`, `confirmed.cpu.pprof`, `confirmed-profile.txt`, offline benchmark logs and the probe command above. Major remaining cost is repeated scheduler and source-frame validation within locked and read-only work; do not replace these checks with trusted client or cached world decisions.

## Scheduler goal cursor validation follow-up

- [x] Exercise per-actor cursor validation cost and reject changed goal/cursor evidence.
- [x] Reuse validated evidence within one read-only goal scan; run the existing huge-map probe.

The confirmed profile charged 177.14 CPU seconds to `nativeParticipantCursorFor` inside the goal loop. With a cursor reused only within one slot's read-only scan for the same actor, the same call site consumed 0.96 CPU seconds. The 32-goal allocation fixture dropped from 940 to 166 allocations. A changed actor, a changed goal identity, and a cursor changed between validations are rejected. No scheduler tasks, auctions or mechanics changed.

Fresh TEMP probe vs saved confirmed run (seconds, one sample each): first human PASS 63.44→32.20, AI `found-city` 147.87→85.38, neutral PASS 85.83→68.51, year-two selection 392.23→274.80, then year-two human fiscal command 194.33→188.04. Total 593.03→466.83; revision 13, 13 receipts, all 13 canonical hashes identical. Not an interactive latency pass. See `cursor-probe.log`, `cursor-profile.txt` and `cursor-incremental.patch` beside `cycle.patch` in the verification directory.

## Sparse route-node admission during historical replay

- [x] Compare indexed admission to ordered visible-tile selection, including aliases.
- [x] Reduce sparse route setup without sharing a decision across callbacks.
- [x] Repeat the huge-map probe and compare all canonical hashes.

The saved cursor profile charged 193.67 CPU s to scheduler-work validation, including 60.07 s in human Sort provenance and 55.85 s in its observed bids (overlapping totals). The A* setup scanned all 9,800 cells even to build a few visible nodes: 42.40 CPU s on `visible[tile.ID]` alone. For a sparse sight set, resolve its actual members against this route's existing unique tile-ID index instead. Preserve ordered last-match selection for ambiguous geometry. No reachability, target, historical bid, actor permission, or scheduler validity is carried across callbacks. Route estimates and entry costs (`unitastar.cpp:834` onward) are unchanged.

**Next proof boundary:** `validateNativeSourceSchedulerWork` runs two ordered scans of the same slot without a caller context or intervening writes. The first scan has already validated every non-nil `Evaluation.Explore`; the second calls the identical validator again (29.29 CPU s in the saved profile). Non-explore cases return nil immediately from that validator. Only that duplicate is redundant; the second scan's separate `LastGoalChanges`, actor and callback checks are not. This is not a grant to skip scheduler validation on the next callback. It is also not a grant to reuse a completed historical Sort based on checkpoint identity: live cursor, map, actor, work and successor/predecessor evidence still bind the projection.

One fresh post-change probe vs saved cursor sample: first human PASS 32.20→31.23 s, empire `found-city` 85.38→85.78 s, neutral PASS 68.51→61.12 s, year-two selection 274.80→264.32 s. The year-two fiscal command fell **188.04→105.38 s**; total **466.83→373.92 s**. Revision 13, 13 receipts, all 13 canonical hashes identical. Sampled A* search fell 52.25→4.31 CPU s; node selection now accounts for 0.37 CPU s. Wall-time gains need not equal CPU gains on a shared machine. Not interactive-speed acceptance. See `visible-probe.log`, `visible.cpu.pprof`, `visible-profile.txt` and `visible-incremental.patch` in the same verification directory.

## Final read-only slot scan

- [x] Remove the duplicate exploration replay while retaining work bindings.
- [x] Check exact static reads, run focused regressions, then compare probe hashes.

The first pass still checks every exploration priority and witness, even without work. The second still checks the work writer, actor, evaluation kind and callback. No goal decision survives the call. Only the program checked at scan entry and the goal elements of the currently bound effective strategy are reused; historical Sort and standalone validators keep their original program reads. No change to CTP2 `Scheduler::Process_Goal_Changes` priorities, pruning or reset semantics.

On the populated capture, 32 more exploration evaluations added 1,360 allocations before this pass, 417 after, and 823 when restoring only the duplicate replay. Tests also reject a mismatched work writer, a changed priority with or without work, and a changed catalog on the next scan. Goal reads match fresh reads when switching between strategies. Focused and race tests passed.

Final generated probe vs `visible-probe.log` (seconds, one sample each): first human PASS 31.23→29.43, empire `found-city` 85.78→59.58, neutral PASS 61.12→50.65, year-two selection 264.32→205.09, then year-two fiscal command 105.38→88.37. Total 373.92→297.28; revision 13, 13 receipts, all 13 canonical hashes identical. Exploration decision validation fell from 68.03 to 14.51 sampled CPU seconds. This is not an interactive-speed pass. See `explore-probe.log`, `explore-hashes.log`, `explore-decision-profile.txt` and `explore-incremental.patch` beside `visible-incremental.patch`. No further micro-optimizations planned.
