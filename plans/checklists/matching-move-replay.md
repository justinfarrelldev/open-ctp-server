# Established scheduler matching replay

- [x] Inspect rev67 in the huge-seven database. Five other AI owners have retired founder/completion chains and a current matched Move. Measure both the matching subtree of the real command pair and validation of the six foreign AI slots in isolation.
- [x] Red/green: warm singleton matched Move required 29 allocations (budget 3); established completion capture required 429 per validation (budget 375). Final ordinary completion capture: 271; race: 289. Cover changed bytes with unchanged digest, live schedule identity, task and army bindings, terminal receipt/commitment, event frontier, and a now-invalid historical actor cursor at the same revision.
- [x] Reuse the existing bounded move transition receipt for the immutable predecessor **and** result. The pending-task kernel has no `State`, runtime, pass or current-frame parameter: it decodes only exact predecessor data and consumes a comparable binding (whole schedule identity, task, army, first-task requirement). The hit compares the entire binding and exact terminal bytes/digest. The caller's terminal projection, physical serials, callback fields, scope, step ordering and generation bounds are still checked. The no-action-tail path still validates its independent proof.
- [x] Reuse the slot's existing lexical reference reader for its matching pass, history, and retired-founder prefix endpoints. Full participant cursor validation still runs lazily in each read-only walk; retain only its scalars, never a cursor graph across calls. Matching references keep their own namespace and range checks. Existing policy, removal, death, physical, sort, paired and waiting-event joins are unchanged. Neither revision nor pointer identity admits a foreign slot, even if the matching kernel hit.
- [x] Review source mechanics: `Scheduler::Match_Resources` (`scheduler.cpp:701`) traverses plans/commitments; `CTPAgent::Follow_Path` (`ctpagent.cpp:542`) enqueues MoveOrder and marks the acting agent non-executable. This change reuses validation of that past transition, not the transition itself. No action, codec, schema or serialization change.
- [x] Isolate the existing private-vision work test from common ingress. The original <50% ratio failed even on base 596ab447 (369070 full vs 186610 inherited allocations including setup). Compare only the 14 callbacks, keeping independent owned+validated trials and the same assertion: 284301 full vs 115444 inherited. Absolute inherited cost **including** ingress also fell (186088 vs 186610).
- [x] Verify real persisted outcomes, capture regressions, focused race tests and freeze hashes. No staging/commit.

## Real command differential

Run `$CTPSERVER/.git/verification/huge-seven/owned-ai67/run.sh` from the worktree root. With the same persisted rev67 (`29389c0666bd0946ed2666685619460035571df38bee37bebb2da0aa4869215c`) all runs executed move-unit then pass and reached rev69 hash `03907cbb52ef1c27a06038320110aad60d3fe0edfd6e9af2ef52aabb015ef598`.

| Profile (sampled CPU seconds) | Total | Matching work | History | Matched move |
|---|---:|---:|---:|---:|
| Earlier sort-ai67 (`/tmp/ctp470-run.mu2bw7`) | 51.81 | 9.31 | 2.42 | 0.39 |
| Base 596ab447 owned-ai67 (`/tmp/ctp470-run.SzKwZ3`) | 68.85 | 11.82 | 3.49 | 0.31 |
| This work (`/tmp/ctp470-run.c0T2QS`) | 62.31 | 10.12 | 2.51 | 0.18 |

`go tool pprof -peek 'validateMatchingWork|validateNativeSourceMatchingWork|validateHistoryWithCache|validateNativeSourceMatchedMoveRecord' <probe> <cpu.pprof>`. The sampled whole-pair times are contention-sensitive; this is not a claimed end-to-end latency guarantee. Human Sort still accounts for 6.29 s of the final matching subtree and was not bypassed.

Direct differential: `/tmp/ctp-established-slots.clLOXg/{old,new}.json` overlays and `slot_test.go`. The probe reads rev67 `world_turn_states.canonical_state_json`, decodes it, warms each six-owner walk and runs 100 more, excluding the human and the active AI. Old/new/old/new builds (base files from `git show HEAD:<path>`, no change in fixtures) used **5626–5627 → 4496 allocations**, **2.127 MB → 1.182 MB per walk**. Wall-time samples were noisy (5.2, 3.7, 7.4, 13.1 ms respectively); use the allocation measurements for reproducible evidence of eliminated work, not this short benchmark for wall latency.
