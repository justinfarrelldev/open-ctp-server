# Scheduler performance work

Acceptance is **every measured playable human-to-human handoff <500 ms**, not a fast acknowledgement, slot sweep or average. Reference workload: Huge (9,800 tiles), seven AI countries plus neutral, PG16, pinned retail rules, two Go processors. Keep this checklist current as specific redundant operations disappear; required validation stays in production. `docs/huge-seven-turn-gate.md` describes the clock.

## Remove work, retaining its required checks

- [x] Identify baseline and the dominant paths. `b1340453`: ordinary 58.586 / 85.403 / 103.470 s, all three correct handoff hashes. Established round sampled 35.28 CPU-s in ownership/trial paths and 28.06 in scheduler validation; independent wall spans show 27.821 s preparing native input and 43.594 s in submitted AI engine applications. Evidence: `.git/verification/huge-seven/{feasibility-final-rounds,final-phase-breakdown}`.
- [ ] Inventory full sweeps by boundary in the current build; distinguish untrusted ingress, persistence restore, borrowed callbacks and real dependency changes from exclusively owned internal transitions.
- [x] Reuse the newest verified closed human Sort transition and five eligible restored founder/completion prefixes. Rev97→101 lane probe: 561→2 archived Sort replays, 23,138→6,338 AI archive opens; current/pending joins retained. See `archived-human-sort-transitions.md`.
- [ ] Stop reopening archived matching passes and historical sorts for unrelated internal writes. Validate immutable evidence at creation/load; independently check current links, exact live dependencies and new successors.
- [x] Stop rebinding a repeated position goal creator to its catalog, slot and chronology within the same admitted group. Rev97 goal-row checks 3,168→46; each row still checks sequence, score, target and bounds. Tests alter actor, serial, definition, sequence, out-of-range coordinates and foreign targets mid-run. Evidence: `huge-seven/position-origins`.
- [x] Bind homogeneous historical Explore runs to their live writer and reuse exact numeric priority operands/results. Full checks per sweep 3,130→8 on rev97; cold/mixed rows and changed inputs checked in order. See `explore-row-seals.md`.
- [ ] Stop reproving unchanged exploration records. Separate immutable recorded facts from viewer knowledge, live unit eligibility, callback clocks and goal order. Do not substitute current fog or capabilities for history.
- [x] Narrow country frame advances, policy callback ordinal advances and newly entered empty-event completion: 561→477 full scans on the rev97→101 lane probe with unchanged ordered bodies and hash. See `private-transition-sweeps.md`.
- [x] Stop reopening country cursors already read for diplomacy inside the same synchronous state validator. Each nation still checks its owner and namespace in the original order. Rev97's second roster pass: 392→0 allocations; detached/new scans still reject mutation (`huge-seven/participant-roster-scan`).
- [ ] Replace full scheduler sweeps at internal callback entries, updates and consumption with scoped checks for the actual changed slots, queue/header, or world dependencies. Cover branches not handled by the existing closed FIFO delta. Keep full fallback on unclassified/borrowed writes.
- [x] Remove serialization of unchanged historical map geometry just to check a scheduler work object's size during a private copy. Record the HTML escape count once on the sealed map; still enforce the exact escaped wire limit and report errors in other fields. Red: 1.77 MB allocated for a mostly frozen 1.00 MB object. Rev97 whole-slot bound benchmark: 7.33–7.76 ms before, 3.99–4.30 ms after (two samples, not handoff timings).
- [x] Remove guard captures and comparisons for four audited non-yielding callback bodies (12 pairs removed on the established four-command replay); normalized ownership copies remain. See `no-borrow-callback-trials.md`.
- [ ] Remove unnecessary full-world/scheduler copies and guarded-world comparisons within owned execution. Retain rollback, normalization, detached mutable outputs and checks on uncontrolled callbacks/factories.
- [ ] Avoid executing deterministic scheduler preparation twice across planning and submission where a private continuation can be verified and resumed from the unchanged authoritative boundary. Reject stale or mismatched commands and never assume a projected decision grants execution authority.
- [x] Drop the second world-wide cell environment check when the same validator has admitted all native object/environment rows with selected connectivity. On rev97: 41,630→31,830 environment checks in `ValidateState`. The ordered 9,800-row world scan no longer constructs an ID→index map just to revisit its current row. Legacy/mixed/unordered/duplicate and malformed inputs retain their checks (`huge-seven/cell-world-admission`).
- [ ] Reuse verified rules, indexes and read-only projections at remaining measured boundaries; invalidate for viewer/fog, topology, movement capabilities, rules and order changes as applicable.
- [ ] Reduce snapshot encode/decode, diff and publication work outside the scheduler as required by the **whole-turn** budget. Preserve the separate actor transactions, CAS, receipt/event/outbox order, cold restore and token-checked warm reads.

## Verification and release

`b08254f8` integrated ordinary PG16: **56.678 / 91.410 / 105.928 s**. All three returned to account-7 at the expected revision, receipt count and handoff hash; **none** met the latency budget. These clocks precede the shared nation/diplomacy cursor change. Source reviews found no acceptance defect but requested additional differential controls for cache replacement and callback ownership/polls.

- [ ] Compare batched Explore with independent row-by-row dispatch on simultaneous faults; race two games with distinct evidence through the shared Explore/Sort windows.
- [ ] Compare callback trials from independently decoded inputs, checking originals for nested mutation; test mixed dispatcher and trial contexts at ordinal continuation.

- [ ] Add failing regression and cost controls before each change; compare against the full validator and ordered legacy execution. Test invalid input, unrelated mutation, wrong actor, stale revision, cancellation, first error, and failed-trial isolation.
- [ ] Integrate and review each lane; reprofile the complete workload and update remaining TODOs. Preserve independent source-mechanics checks; do not rerun unrelated history as a runtime validation shortcut.
- [ ] Verify ordered inputs, callback order, RNG, visibility, canonical results, durable rows, rollback/CAS and restart on the integrated build. Run installed suite, race, vet, freeze and isolated PG gates.
- [ ] Demonstrate fresh and established Huge handoffs below 500 ms each on repeated uninstrumented PG runs; include human command, all seven AI and neutral and next playable human control.
- [ ] Obtain comparable original executable handoffs before claiming a speed advantage. The existing Wine startup failure is not a timing result.
