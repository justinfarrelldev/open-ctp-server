# Retail AI rewrite

Plan: [retail-ai-rewrite.md](../retail-ai-rewrite.md). **Full retail AI replacement is not implemented.** Foundation evidence: [navigation results](../../docs/retail-ai-navigation-foundation.md).

## Audit and tests
- [x] Read current instructions/plans; verify baseline AI/visibility/freeze suites pass.
- [x] Inventory retail AI/data and identify missing goals/personality/scheduler/durable-state model.
- [x] Inspect retail turn cadence, indexed A*, vision and foreign-data access.
- [x] Record source-verified flaw/cheating exceptions with implemented versus planned mitigation distinguished in `RETAIL_CTP2_AI_FLAWS.md`.
- [x] Write navigation-foundation regression, ownership/privacy, compatibility-oracle and huge-map work tests before implementation; observe 3.18-GB operational allocation RED and missing-API compile RED. Add justified review cases; do not describe already-green invariants as failing.
- [ ] Write all retail decision-policy acceptance tests with source/oracle provenance before replacing decisions.
- [ ] Build independently validated retail trace oracle; exact governor/scheduler/diplomatic/multi-turn outcomes.

## Foundation
- [x] Indexed viewer-only reusable movement context and deterministic priority queue; integrate without changing existing command choices.
- [x] GREEN/refactor/review navigation foundation; focused tests, relevant race suites, full `go test ./...`, exact freeze inventory, vet and offline huge-map measurements pass. Synthetic one-unit/9,800-visible-cell planning:55.8s→70ms; this is not full retail-AI or whole-round acceptance.
- [x] Maintained authoritative per-observer sight arrays/reference counts, shared indexed footprints, exact rebuild/restart and hidden-change/concurrency tests. Existing geometry/range/LOS, stealth gates, canonical fog and pre/post observation boundaries preserved; not a native skew-coordinate migration. [Evidence](../../docs/retail-ai-maintained-visibility.md).

## Original AI data admission (current batch)
- [x] Discover and document that available `aidata` contains post-retail Apolyton modifications; do not use those values as vanilla golden outputs.
- [x] Read the original six AI `.cdb` schemas, generated record parsing and scheduler goal-limit calculation.
- [x] RED: strict complete-schema parser tests, inline fields/bitsets/source order, cross-record closure, malformed data, ownership and source inventory. Record missing-API compile RED separately from later runtime failures.
- [x] GREEN/refactor: explicit versioned original-schema AI catalog and deterministic canonical identity, without switching existing games or silently importing modified data. Add a Go-only `cmd/import-ai` offline admission tool.
- [x] RED/GREEN: source-backed goal-budget limits with 384 literal Go-only expected-outcome fixtures and documented overflow mitigation. Preserve in-range negative limits; remove the initially added C++ experiment and generated fixture. No new C++ code or compiler dependency is retained.
- [x] Source review: reproduce/fix seven original-lexer mismatches, canonical string bypass and signed-floor behavior via failing Go regressions. Record asset provenance and strategy array-deletion risk without claiming the unported controller is fixed.
- [x] Verify full `go test ./...`, relevant rules/importer/AI/visibility race suites, `go vet ./...`, exact 133-file freeze inventory and unchanged normal hook; review source/deviation evidence. Data admission is an atomic Go-only increment, not a controller switch. Evidence: [data admission](../../docs/retail-ai-data.md).
- [ ] Obtain/authenticate original installation AI data; compare complete policy outcomes against a retail reference. Schema-compatible synthetic tests are not retail-value proof. Server's modified installation correctly fails at `Goals.txt:38` with zero stdout. A distinct client installation has now been found: 12 original-schema files/173 records, content hash `748534a8a5056043782e1795ddbd4ec55b86b590c5aebaab939aaf1d4e921142`; provenance/reference validation continues, not yet certified.

- [x] Locate/read-only admit the separate client-installation cohort; explicit opt-in Go test pins all 12 byte digests/173 records, selected defaults and all strategy/diplomacy reconstructions. Fresh repository/race suites run with the installation selected. Native sandbox probe reaches initial progress UI but yields no gameplay trace; authentication/reference checkbox remains open. [Evidence](../../docs/retail-ai-reference-installation.md).

## Retail composition and allocation core (current batch)
- [x] Read generated Strategy/Diplomacy Merge, Diplomat inheritance, Goal/Plan/Squad strength/commitment and scheduler matching/pruning source.
- [x] RED: immutable compiled policy, exact inherited/ordered strategy and diplomacy overlay semantics, constructor/presence behavior, scalar/struct/list replacement, ownership and restart/rebuild. Missing API compile RED recorded separately.
- [x] GREEN/refactor: source-backed static policy composition with owned slices and defensive getters; no map union, deep merge or priority reordering. [Evidence](../../docs/retail-ai-composition.md). Persistent active-strategy selection remains open.
- [x] Composition review/gates: full repository tests, relevant race suites, vet and exact 134-file inventory passed; normal hook retained for the atomic increment.
- [x] RED: strength predicates/scaling, exact priority/bid arithmetic, class masks, plan averaging, pruning and allocation-only rollback with justified Go-only outcomes. Missing-API RED and runtime history/cancellation/admission failures recorded separately.
- [x] GREEN/refactor/review: immutable allocation-phase kernel; retain historical BAD plans and stable match order, reset commitments by source orders/war state, use database-type rollback order and carry demand across passes. Bounded malformed-plan handling and numeric/pointer-tie deviations documented. [Evidence](../../docs/retail-ai-allocation.md).
- [ ] Implement/test Match_Resources(true) completion/failure/transport lifecycle and persistent squad/goal reconciliation. Allocation-only tests are not full scheduler acceptance.
- [x] Composition/core repository tests, relevant race suites, vet and exact 136-file inventory passed; source review and normal hooks retained for atomic increments.

## Maintained authoritative vision
- [x] RED/GREEN: compatibility scanner/lifecycle/rebuild/ownership/privacy/cache tests before counted sight implementation; retain roster gating and request only the acting viewer's sight during projection.
- [x] Runtime allocation RED then GREEN: warm reuse must verify exact current inputs without rebuilding the complete terrain signature/map. No ID/revision-only or unchecked-hash admission.
- [x] Review overlap/count overflow, tiny wraps, extreme coordinates/radii, terrain/effect invalidation, old-revision reads, viewer isolation and bounded/disposable caches.
- [x] Full repository tests, affected race suites, vet and exact 137-file inventory passed; unchanged normal hook retained. Synthetic 9,800-cell/100-source warm sight median 49.46 ms → 0.755 ms; allocation 96.6 kB → 104.8 kB. Not whole-turn or retail-controller parity acceptance.

## Execution lifecycle and scheduler checkpoints (in progress)
- [x] Read Match_Resources, CTPGoal::Execute_Task, rollback, transport-tail insertion and source turn/cycle chronology; identify transport-result accumulation/iterator hazards.
- [x] RED: exact execution status chronology, commitment release/demand, transport tail ordering, no transport, repeated result, cancellation and owned snapshots; missing-API compile RED recorded.
- [x] GREEN/refactor: shared allocation preparation/commitment operations and immutable resumable status transitions; no IO authority, RNG or hidden-world access in the coordinator. Source transport success/cursor flaws explicitly mitigated (AI-011).
- [x] RED/GREEN: explicitly versioned, bounded, game/actor/turn/rules/catalog-bound scheduler-component checkpoints; strict reconstruction, malformed graph/budget/class rejection and restart equality at every task boundary. Runtime admission RED recorded separately.
- [x] Source review; fresh full repository tests, affected race suites, vet and exact 140-file inventory passed; unchanged normal hook retained for atomic commit. Correct prior pointer-tie overstatement using the supplied priority-only operator< evidence (AI-009). [Evidence](../../docs/retail-ai-execution.md).
- [ ] Full task bodies/rally/pathfinding, goal/squad reconciliation, controller orchestration and durable command-plus-memory transactions. Scheduler-component checkpoints alone do not complete these.

## Governor selection and economy algorithms (in progress)
- [x] Read government/research/readiness, build-list selection/sequence, desired-unit and rush-buy source, including unsafe missing-record/default/zero-division paths.
- [x] RED/GREEN: exact ordered government/research/build-list/rush-buy choices, readiness configuration and safe unavailable choices; Go-only source fixtures. Review reproduced/fixed unused inactive agreement argument rejection via runtime RED.
- [x] RED/GREEN: source desired-unit support allocation, queued-unit counts, signed transport/freight/settler/garrison demand, category production weighting, city fallback and sequence matching. Preserve integer division before floor, role ordinals, strict ratio gates and source demand signs. AI-003/AI-012 mitigations documented.
- [x] RED/GREEN/refactor: expectation-relative slider normalization, source minimum/fit/best search order, delta-only comparisons and full last-success rollback; read-only evaluator boundary, bounded equivalent sum repair and cycle/cancellation errors. Initial missing-API and billion-step runtime RED recorded; source flag-copy defect documented (AI-013).
- [ ] Finish economic slider forecast/TestSliderSettings, build-sequence item execution, population/road/public-works/trade/endgame algorithms, viewer-fact producers and authoritative command orchestration; do not mark the whole governor complete from selectors/search alone.
- [x] RED/GREEN/refactor/review: exact build-sequence element dispatch, absent-versus-empty references and bounded defense fallback; population first-match/AND-window rules, integer-happiness/away-from-zero entertainer rounding and bounded food-worker radius interpolation. Source-failure requirements documented (AI-014).
- [ ] Complete specialist benefit/assignment chronology, readonly city forecasts, population conservation and authoritative command execution.
- [x] Fresh repository/affected race/vet suites and exact 146-file inventory passed, including explicit selected-installation acceptance; unchanged normal hook retained for atomic build/population-bounds increment.
- [x] Selection/demand/production-algorithm review; fresh full repository tests, affected race suites, vet and exact 143-file inventory passed; normal hook retained for atomic increment. [Evidence](../../docs/retail-ai-governor.md). This does not complete the full governor.
- [x] Slider increment source review, fresh repository/race/vet suites and exact 144-file inventory passed; unchanged normal hook retained for atomic commit.

## Full replacement — not covered by navigation compatibility tests
- [ ] Complete pinned retail AI data schemas and reference closure.
- [ ] Versioned persistent AI memory, complete action sequencing and save/replay migration policy.
- [ ] Observer-relative retail map analysis and settlement/threat grids.
- [ ] Retail goals, agents, squads, matching/pruning/rally scheduler and failure handling.
- [ ] Full governor/economy/research/readiness/roads/public works/trade/endgame behavior.
- [ ] Full diplomacy/personality/regard/proposal/threat/reaction behavior.
- [ ] Opportunity/escort/transport/air/refuel/bombardment/special/space actions.
- [ ] Versioned authoritative gateway integration, no-cheat bonuses policy and deterministic RNG parity.
- [ ] Independent full-game parity traces with explicit exceptions, restart equality and terminal cleanup.
- [ ] Final source audit, full test/race/vet/freeze/normal-hook validation, atomic commits and huge-map acceptance.
