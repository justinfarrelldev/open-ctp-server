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
- [ ] Maintained observer visibility arrays/reference counts with exact rebuild/restart and noninterference tests.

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
