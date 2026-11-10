# Complete-journal fixture reading without whole Event copies

This is a **test-harness improvement**, not a server runtime optimization or AI parity completion.

The unchanged `TestPersistentDiplomacyActualLongNegotiationHistoryIsNotLifetimeMemory` performs all2,050 actual negotiations, ordinary Apply calls, source checkpoint/planner work, canonical restarts and the final >4,096-event journal assertions. Its test-only `persistentActualHistory` reader still scans the ENTIRE retained journal on every request. Only its range loop changed: read `&events[index]` rather than copy the complete Event (including unrelated payload/observation/time headers) before testing its sequence.

There is no binary search, history truncation, shortened game, reduced iteration count, cursor/limit change, removed assertion, deadline increase, admission change or race suppression. The production history/SQL gateway and all production files are unchanged. The provider's source observations still copy each selected fact before assigning its local actor ordinal; it does not mutate the original event or observation. The input is immutable during the synchronous scan, as before.

## Verification

- Structural performance RED identifies the old whole-Event value-copy loop. GREEN requires the original complete retained-journal scan remain present without a value range variable.
- A frozen original reader is compared over34,848 ordered/reversed/duplicate-gap/nil-observation, actor, through-sequence, cursor/ordinal and limit combinations, including original unsupported-input outcomes. Exact page fields, order, ordinals, cursor/completeness, cancellation and unchanged serialized journal are checked. This is not a looser acceptance source.
- Same4,101-event complete-scan benchmark: normal original16.0–17.8µs versus indexed-row2.85–2.88µs; race original120–136µs versus30.9–43.3µs, both576B/2allocs. These are fixture-loop measurements only.
- Working-tree unchanged whole-test race profile baseline44.93s PASS. After the fixture change:44.34s with profile and two further unchanged working-tree passes (see retained logs), under the ORIGINAL45s internal/55s wall limits. The separate565-production-file published candidate still TIMEOUTS at45s; it does not include the mixed native/decoder WIP. This failure is retained and the long-history gate remains OPEN. The working-tree margin is also small. No general runtime speedup, safe production deadline margin or whole9,800-cell/request/turn acceptance is inferred. Prior timeouts remain recorded, not waived.

Atomic normal-hook publication: `98d04f1b97e7d72f2b83a77995fa3223795c4e30` (five test/docs paths, ZERO production changes), preserving3,178 unrelated staged entries and3,807 working hashes. Candidate565-production Git-blob closure, full real standard vet/build, new focused races and the actual multi-turn consumer pass. The published candidate's separate unchanged2,050-case45s TIMEOUT remains an open required gate; working-tree passes do not repair or waive it.

**Subsequent runtime result:** follow-up `debb58cdaba90893dacb66bcd67b571f5840e49a` [validation-local RNG policy reuse](validation-rng-rule-reuse.md) passes the unchanged published-candidate2,050-negotiation race44.29/43.51/43.94s under the original45s/55s limits. The earlier fixture/cache-only timeouts remain historical failures, not waived; this narrow case is not whole9800/default/full-game acceptance.

Evidence: `.git/verification/history159/`. No CTP2 source bug, production behavior or flaw count changed. Whole native/default/Driver/full-game performance and the complete AI/six-issue checklist remain open.
