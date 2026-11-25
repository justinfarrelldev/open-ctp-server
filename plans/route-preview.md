# Authoritative viewer-safe route preview

User-required server contract; no client/source/live-game edits, no subagents.
TDD each phase; source SelectedItem::SetDrawablePathDest1578 -> UnitAstar, retained
movement route/visible planner execution oracles. Full AI/sixissues still required.

1. Versioned read-only projection-side kernel first: viewer/unit/exact army members/
   revision/rules/origin/destination binding, actual legal known-map legs, source
   movement-cost/per-member first-move and future-turn indicators. Controlled5x3
   0,1->4,1 water2,1 runtime RED, not straight destination geometry. Reuse existing
   viewer-only planner with correct human-vs-AI tie policy; no canonical hidden lookup.
2. Complete/partial/blocked/unknown/unavailable statuses, known-map frontier vsstale
   or absent geography, current budgets/known future capacity assumption. Group
   exactness/cargo/space/fuel/ZOC/masks/tinywrap/overflow/invalid/cancel/ownership
   controls. Unsupported applicable fuel/source dependencies remain unavailable,
   never fabricated costs or legal reachability. Existingexecution revalidates.
3. Authenticated bounded read endpoint (not mutation/receipt/idempotency authority),
   expectedrevision/rules/session+membership binding, actualcurrent snapshot projection,
   sourceconstant statuses and cache-control no-store. No client search/render edits.
4. Actual4mode publicHTTP/TEMP SQL/ordinary retained-order execution comparison,
   stale rejection, foreign/hidden-data mutation noninterference, no IDs/RNG/state/
   receipt/event/outbox writes, cancellation/latency bounds and fresh gateway reads.
5. Enable unit_route_preview only AFTER complete server contract evidence, document
   exact wire/client handoff/assumptions, thorough review/widerregression/freeze/vet/
   build and coherent atomic normal-hook publication. Do not claim execution promise,
   native factory/work permission, deployment/client/fullAI completion.
