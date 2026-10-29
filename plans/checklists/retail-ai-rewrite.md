# Retail AI rewrite

Plan: [retail-ai-rewrite.md](../retail-ai-rewrite.md). **Full retail AI replacement is not implemented.** Foundation evidence: [navigation results](../../docs/retail-ai-navigation-foundation.md).

## Deferred by explicit user instruction (not implementation completion gates)
- Independent original-binary traces, vendor authenticity certification and external retail parity verification are deferred, **not verified**. Do not check them as proven or block remaining implementation on Wine/reference setup. All non-independent implementation/test/privacy/replay/compatibility requirements remain in scope.

## Audit and tests
- [x] Read current instructions/plans; verify baseline AI/visibility/freeze suites pass.
- [x] Inventory retail AI/data and identify missing goals/personality/scheduler/durable-state model.
- [x] Inspect retail turn cadence, indexed A*, vision and foreign-data access.
- [x] Record source-verified flaw/cheating exceptions with implemented versus planned mitigation distinguished in `RETAIL_CTP2_AI_FLAWS.md`.
- [x] Write navigation-foundation regression, ownership/privacy, compatibility-oracle and huge-map work tests before implementation; observe 3.18-GB operational allocation RED and missing-API compile RED. Add justified review cases; do not describe already-green invariants as failing.
- [ ] Write all retail decision-policy acceptance tests with source/oracle provenance before replacing decisions.
- Deferred: independently validated retail trace oracle. Source-backed exact governor/scheduler/diplomatic/multi-turn implementation tests remain required.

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
- Deferred: vendor authentication and independent retail comparison. Implementation uses an explicitly selected, content-pinned original-schema installation without claiming vendor-certified provenance. Schema-compatible synthetic tests are not retail-value proof. Server's modified installation correctly fails at `Goals.txt:38` with zero stdout. A distinct client installation has now been found: 12 original-schema files/173 records, content hash `748534a8a5056043782e1795ddbd4ec55b86b590c5aebaab939aaf1d4e921142`; independent provenance/reference validation is deferred, not certified.

- [x] Locate/read-only admit the separate client-installation cohort; explicit opt-in Go test pins all 12 byte digests/173 records, selected defaults and all strategy/diplomacy reconstructions. Fresh repository/race suites run with the installation selected. Native sandbox probe reaches initial progress UI but yields no gameplay trace; independent authentication/reference verification is deferred. [Evidence](../../docs/retail-ai-reference-installation.md).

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

## Observer-relative map analysis (in progress)
- [x] Source-first missing-API RED/GREEN/refactor: bounded immutable integer influence grids, source two-stage double/float32 attenuation, shape-correct wrapping/ceil cells, ownership/cancellation/work limits and rebuild equality. Genuine runtime zero-value-panic RED fixed. AI-016 grid flaws excluded; other analysis paths remain unfinished. [Evidence](../../docs/retail-ai-map-analysis.md).
- [x] Source-first missing-API RED/GREEN: explicit-observation threat/value/own-rank/conventional-risk core, contact-gated fields/extrema, owned metrics/values, missing/estimated facts explicit, correct value-grid maxima and selected-city risk. AI-001/016 deviations documented. Runtime RED corrected accidental coupling of independent allied/neutral regard predicates; source cache-style O(1) rank queries corrected a genuine 19.55x cost increase on a 20x city roster.
- [x] Missing-API RED/GREEN: viewer-only per-unit force contributions, owned projected statistics, labelled foreign public-type estimates, source carrier suppression and AI-018 own-cargo-HP correction. Unknown public type/health/position, overflow, unsupported nested/cyclic cargo and cancellation fail closed. Runtime admission RED recorded; real-projector hidden health/attack/undetected-unit noninterference review stays green. Full army/modifier/nested transport/frame integration remains unfinished.
- [x] Missing-API RED/GREEN: observed trade-risk/piracy loss/income/value credits, source per-cell scaling/truncation, no-relax trade fields and AI-019 actor-clear-order correction. Bounded empty/unknown paths and distinct knowledge flags exclude AI-004 division. Viewer-only route producer retains omitted geography, ignores unauthorized foreign gold, locates only projected pirate armies and rejects stale endpoints. Runtime known-absence/private-amount REDs and producer-to-core/cancellation/overflow tests pass. Full path production, trade planning/commands remain unfinished.
- [x] Missing-API RED/GREEN: sparse current-observation eight-neighbor continent connectivity, pinned wrap, exact-versus-partial sizes/share decisions and source per-city truncated settled-continent average. Wider territory counts retain source ownership of water cells too; unknown/stale ownership never becomes a global census. Viewer-only public-domain classification keeps unknown/ambiguous terrain unclassified. Runtime zero-value-knowledge RED corrected; source iterator/growth-center settlement hazards recorded as AI-020, not copied.
- [ ] Complete authorized observation/city/army-modifier producers, strategic-weapon/risk, empire summaries, native port/canal/tunnel connectivity, and end-to-end missing-intelligence/noninterference semantics; finish path production/trade orchestration. No global foreign army census or hidden global own-city rank fallback.
- [ ] Settlement evaluation and complete observer-relative analysis integrated with goal/governor producers, source/deviation tests and huge-map bounds.
- [x] Influence-grid increment reviewed against active mapgrid source; fresh full selected-installation repository tests, affected race suites, vet, exact 151-file inventory and normal-hook atomic-commit gates pass. Source wrong-extrema/risk, road squared-distance/rank and carrier-versus-cargo-health findings recorded in AI-016/017/018 with unfinished implementations explicit.
- [x] Threat/value/rank/conventional-risk core reviewed against mapanalysis/scheduler/Diplomat source; fresh full selected-installation repository tests, affected race suites, vet and exact 152-file inventory pass; unchanged normal hook used for atomic commit. O(1) rank lookup now measured17ns/22ns for100/2,000 cities (was4,093ns/80,002ns). Not full-turn acceptance.
- [x] Viewer-force increment reviewed against source cargo strength and current ordinary firepower defaults; fresh selected-installation full repository tests, affected race suites, vet, exact 153-file inventory and normal-hook atomic-commit gates pass. No live policy switch.
- [x] Trade/piracy increment source/ownership/privacy/numeric review; fresh full selected-installation repository tests, affected race suites, vet and exact 155-file inventory pass. Normal hook retained. Source-boundary runtime RED additionally corrected per-cell fractional truncation before range validation. These are component/producer gates, not full trade or policy acceptance.
- [x] Base-terrain observer geography/territory increment reviewed against GrowLand/GrowWater, source averaging and Cell::SetOwner counts; fresh full selected-installation repository tests, affected race suites, vet and exact 157-file inventory pass. Normal hook retained for atomic commit. Sparse public-map and concurrent ownership/query review checks remain green; complete native port/canal/tunnel/player-summary semantics remain unfinished.
- [ ] Complete map-analysis producer/integration review/test/race/vet/freeze/normal-hook gates and acceptance. Grid/core primitives alone are not complete retail map analysis.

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
- [ ] Finish economic slider forecast/TestSliderSettings, build-sequence item execution, population/road/public-works/trade/endgame algorithms, viewer-fact producers and authoritative command orchestration; do not mark the whole governor complete from selectors/search alone. Empire assessment is implemented below; complete fresh economic forecasts/producers remain unfinished.
- [x] RED/GREEN/refactor/review: exact build-sequence element dispatch, absent-versus-empty references and bounded defense fallback; population first-match/AND-window rules, integer-happiness/away-from-zero entertainer rounding and bounded food-worker radius interpolation. Source-failure requirements documented (AI-014).
- [x] Source-first missing-API RED/GREEN/refactor: specialist category/benefit chronology, source budget/fraction rounding, direct science, retained-count accounting and absolute owned metric-specific forecast boundary. Preserve slaves/mandatory entertainers/minimum workers; explicit infeasible minima and nonproductive workers; cancellation/error/admission/conservation review tests. AI-014 deviations documented. Fresh full repository/selected-installation, affected race, vet and exact 149-file freeze gates pass; normal hook retained. Full forecast producers/commands remain unfinished.
- [x] Missing-API RED/GREEN: source TestSliderSettings empire assessment from fresh supplied own-city forecasts; city-local food/happiness, franchise/readiness, source wage-ratio boundaries and checked arithmetic. Explicit AI-015 corrections for reversed deficit/insolvency, net-versus-gross affordability, zero income and unsafe stateful probes documented. Forecast producers/live integration remain unfinished.
- [ ] Complete readonly economic specialist/city forecasts, viewer-fact production and authoritative population command execution; pure assignment/assessment does not complete the governor.
- [x] Fresh repository/affected race/vet suites and exact 146-file inventory passed, including explicit selected-installation acceptance; unchanged normal hook retained for atomic build/population-bounds increment.
- [x] Selection/demand/production-algorithm review; fresh full repository tests, affected race suites, vet and exact 143-file inventory passed; normal hook retained for atomic increment. [Evidence](../../docs/retail-ai-governor.md). This does not complete the full governor.
- [x] Slider increment source review, fresh repository/race/vet suites and exact 144-file inventory passed; unchanged normal hook retained for atomic commit.

## Durable actor-scoped controller work (in progress)
- [x] Missing-API RED: engine command+private-AI-checkpoint atomicity/CAS, legacy-byte stability, bounded canonical ownership/identity admission. Genuine runtime RED: JSONB reformats embedded checkpoint bytes; corrected with opaque base64 storage. Queue/replay/terminal/hash/cache review invariants were already green, not fabricated failures.
- [x] GREEN/refactor: explicitly versioned private controller-state envelope on the canonical aggregate; attach work only through AI-authorized ordinary commands, not an independent mutable store. Complete typed controller memory/producers and policy activation remain unfinished.
- [x] Missing-API RED/GREEN: shared service receipt payload binds the checkpoint; human/foreign/cross-game writes fail, replay returns original receipt, state/command commit or roll back together; own-work-only input and viewer/SSE privacy. SQL transaction tests are mocked, not an independent database/reference oracle. [Evidence](../../docs/retail-ai-durable-work.md).
- [x] Full authority/privacy/ownership/queue/hash review; fresh full repository tests with selected-installation acceptance, affected race suites, vet, exact 148-file freeze inventory and unchanged normal-hook gates pass. Atomic increment records only this boundary, not complete typed controller policies, historical command-ledger reconstruction or activation.

## Full replacement — not covered by navigation compatibility tests
- [ ] Integrate the admitted/pinned complete retail AI schemas and reference closure into the activated controller; admission/composition alone are completed above.
- [ ] Versioned persistent AI memory, complete action sequencing and save/replay migration policy.
- [ ] Observer-relative retail map analysis and settlement/threat grids.
- [ ] Retail goals, agents, squads, matching/pruning/rally scheduler and failure handling.
- [ ] Full governor/economy/research/readiness/roads/public works/trade/endgame behavior.
- [ ] Full diplomacy/personality/regard/proposal/threat/reaction behavior.
- [ ] Opportunity/escort/transport/air/refuel/bombardment/special/space actions.
- [ ] Versioned authoritative gateway integration, no-cheat bonuses policy and deterministic RNG parity.
- [ ] Source-backed complete-game scenarios, server restart/replay/RNG equality and terminal cleanup. Independent retail trace comparison is deferred.
- [ ] Final source audit, full test/race/vet/freeze/normal-hook validation, atomic commits and huge-map acceptance.
