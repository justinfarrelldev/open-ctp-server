# City economy writer — Huge, revision 97

- [x] Count **both** full-State codec entry points. The prior 49 named forks did not count the direct codec calls from AllCities, CityPreProduction and BeginProduction. On the restored PG16 rev97 drive those are consecutive private writers, each also capturing and matching the full guarded world.
- [x] Red: `TestEconomyWriterProductionSavepoint` could not compile without the shared transaction. Green: match the guarded individual handlers' entire Go states on publication and late failure; only the scoped successor retains the private tiles. Refactor: one lexical run; don't pass an ownership token through the general dispatcher.
- [x] Keep each real FIFO entry and consume each event independently. One guarded ingress establishes private world storage. Compare the immutable complement with the real codec result there; a successful successor copies/codec-normalizes the city, nation, source-turn and retail-RNG branches only. Reads of the untouched world do not copy it. Preserve borrowed/unavailable/error ordering; do not aggregate publication or rollback across callbacks.
- [x] Check mechanics against `PlayerEvent.cpp:138–199`, `CityEvent.cpp:119–129` and `Player.cpp:2091–2191`. The production writer can pay franchise owners and can kill units on a readiness shortfall. Before the latter leaves the scoped region, discard the production savepoint and repeat that single entered body with full ownership. Do not change policy, physics, RNG, receipts or dispatch to the next (CityBegin) handler.
- [x] Test actual late production failure in the lexical run (previous city receipt + entered production frontier survive), borrowed context stop, and refusal before any physical departure. Installed focused runner: `reviewed.log`.
- [x] Review the nested write paths and compare final PG profiles and durable publication. All three economic callbacks now use one ingress/rollback contract. Public APIs and every non-economic FIFO body retain their prior path.

| PG16 rev97 → 101, four commands | Baseline | Reviewed |
|---|---:|---:|
| Full world forks, including direct codec calls | 52 | 50 |
| Full guarded captures | 26 | 24 |
| Forks at rev99 | 31 | 29 |
| CPU sampled under these three callbacks | 0.34 s | 0.22 s |
| Instrumented drive elapsed | 15.882 s | 33.938 s |

Both restored drives submitted `set-social-policy`, `set-social-policy`, `move-unit`, `pass`. Revision 101 SHA-256: `41d0d85a3cf9269386b05953ada2398315b6e6baa63f139a891304b7541bf0e7`. All 12 newly published receipt/event/outbox rows (excluding insertion timestamps) compare byte-for-byte. The pre-production and production successor bodies no longer fork or compare the whole world. The initial all-cities writer still forks and proves ownership. No end-to-end speedup claim.

Evidence: `$GIT_COMMON_DIR/verification/huge-seven/economy-writer-97`. `run.sh` builds an overlay outside the tree, restores the same Huge 9,800-tile dump, drives revision 97→101 and captures stacks, CPU profile and durable result rows. `compare.py` compares the baseline and reviewed runs. Elapsed times include instrumentation and competing processes; this is not the complete playable handoff gate.

- [x] Review P2: `TestEconomyCallbackRunRetriesOverBudgetProduction` runs the queued city → production pair against two individual guarded callbacks. Two 4.5-cost warriors exceed the six-shield budget; only the first survives, with two shields paid to readiness and two to public works. A public-works overflow compares the first error and the entire rolled-back world. Mutating the scoped retry to `return err` failed both subtests (sentinel instead of success or materials overflow); restoring it passed the focused economy, ordinal and physical tests.
