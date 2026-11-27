# Where full scheduler scans still run

At `420df196`, instrumenting `participantValidationRead.scanSchedulerSlots` on the Huge/seven-AI PG16 path counted **3,823 all-slot scans and 1,550 closed live-slot scans** from setup through the third human handoff. These are calls, not CPU timings or individual slot visits. The three intervals (including setup in the first) accounted for 1,781/641, 1,025/455 and 1,017/454 respectively. Header-only checks, validated slot deltas, and certificate hits which do not reach this function are not counted. The diagnostic probe also hashes state for comparison. It is not the acceptance clock.

| Calling boundary (each stack assigned once) | All slots | Closed live slots |
|---|---:|---:|
| Current callback reference | 1,344 | 400 |
| FIFO entry, mutation or completion | 789 | 662 |
| Dispatcher, handler or mutation outside the more specific groups | 558 | 63 |
| Scheduler producer or matching prefix | 359 | 0 |
| Policy request / factory | 183 | 36 |
| End or WorldBegin handoff | 129 | 0 |
| Ordinal ingress / fallback | 111 | 96 |
| Command exit / invariants | 108 | 0 |
| Snapshot admission / publication | 107 | 0 |
| Canonical clone / hashing | 42 | 0 |
| Planning / command ingress | 36 | 0 |
| Inspection | 28 | 0 |
| Other publication, update and setup | 19 | 0 |
| Game initialization | 6 | 0 |
| Canonical decode / restore | 4 | 0 |
| One-use post-body ordinal admission | 0 | 293 |

**Which checks can move?** The 60 all-slot reads from `nativeGoldSavingsTarget` included two consecutive checks of each savings target. `Background.Err()` cannot change the target; a borrowed poll can. BeginProduction similarly reopens the same reference between two read-only operations on a private trial. In contrast, a normalized command/snapshot may change a validator input, observation can replace fog, a cohort may lose a unit, and a policy factory may retain references. Those boundaries require admission of the actual result or an explicit dependency-scoped replacement. Being on the server's call stack does not confer ownership. In particular, the 293 one-use ordinal checks are post-body live scans, not 293 proven duplicates.

**Verification.** `.git/verification/huge-seven/owned-boundary-inventory/rounds/{log,report.txt,comparison.log}` contains the individual stacks, grouped callers, and ordered parity comparison. Instrumentation observed the same 104 command inputs, 107 states, 2,364 logical callbacks and three human handoffs as the reference, plus identical receipt, event, outbox and exploration rows. The counts describe this fixture, not a claim that any unobserved callback is safe to omit.
