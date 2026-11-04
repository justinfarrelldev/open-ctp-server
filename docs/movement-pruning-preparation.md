# Current-input movement-order pruning

The pruning sweep cannot be skipped merely because a management command left
physical dependencies unchanged. Canonical admission checks wire shape/overlap,
not physical validity: an admitted snapshot can contain stale orders. Those orders
must still stop and emit the existing private notification. A192-order canonical
stale-state regression verifies compaction, duplicate suppression and the bounded
recipient notification window against the frozen original loop.

For eight or more orders, prepare FIRST-ID player/unit/army handles once, for only
the referenced order and ACTUAL first-army cohorts. Missing keys retain explicit
-1 handles and fail the same checks. Scans stop when every requested identity has
been found; unrelated world entities are not retained. Small cohorts preserve
allocation-free linear getters. The threshold changes work only, never legality.

One shared predicate checks the same actual current player lifecycle, primary
unit army, first army membership/count, every member identity/owner/location/
transport/space/sleep/fortification and order membership. It does not cache verdicts
or bypass any member, permission or final invariant. FIRST aliases are retained
for direct legacy helper behavior, not admitted as valid canonical duplicates.

This private synchronous view borrows the existing owned post-command state only
while pruning. That loop mutates orders and notifications, never entity identity,
order, membership or flags. No callbacks run in it. Do not retain the view across
bodies or reorder/replace its entity slices. `movementOrderValid` uses the same
predicate without preparation for single-order callers. No world/controller queue,
history, RNG, clock, viewer authority, receipt, rollback or outbox semantics change.
No original CTP2 behavior is replaced: retained movement is a server feature; the
original physical bodies and source army/reset callbacks are untouched.

## Verification and measurements

RED: structural work-budget test finds the old repeated unprepared getter call
inside pruning; not a timing or missing-API test. Additional genuine runtime RED:
initial broad preparation retained2112 unit handles for64 referenced units.
GREEN: referenced cohorts only; current flag reads still invalidate immediately.
Frozen-loop80-case matrix covers0/1/2/64 orders, stale/missing/captured/transport/
status/member/lifecycle and FIRST aliases; empty/single/small allocation tests,
actual canonical stale-order192 notification-window test. No original CTP2 bug
was found or counted in this optimization.

Isolated1105 engine tests/1916 named normal;106 relevant engine tests/315 named
actual races, exact inventories.690 consumer/freeze normal/668 consumer actual
races/9 actual TEMP-Postgres original-CAS/rollback/restart/replay/receipt/army-order/
foreign-canary races PASS/no SKIP; vet/build/source review pass. Same two known
fullgame failure bodies persist; diplomatic row2 GREEN. Broader root third failure
and full AI acceptance remain open, not waived.

CPU-only9800-cell world with1024 valid singleton orders, three samples: old sweep
2.255–3.110ms/0alloc vs0.123–0.163ms/57720B/6alloc prepared. Maps are transient
and bounded to referenced identities; this spends memory to avoid repeated scans.
Smaller cohorts remain allocation-free; no claim about SQL, complete requests,
native annual pipelines, terminal games or WHOLE AI turns.

Evidence `/tmp/ctp-ai-parity-recovery/pruning-commit-*`; structural and runtime
RED logs are explicitly separate. Complete performance/AI goal remains open.
