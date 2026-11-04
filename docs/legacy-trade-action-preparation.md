# Immutable legacy trade-action preparation

Resolve the admitted rules once per action-generation call, retain only the scalar
caravan coefficient, and lazily prepare FIRST-ID tile handles for the nonstale
projected city cohort. Do not index unrelated world identities or copy rules per
city pair. Incoming/outgoing counts are prepared once only when caps need them.
The actual ordered source/destination loops, route-existence checks, agreement
checks, caps, integer rounding and full action/payload construction are unchanged.

Native pool/profile guards remain before preparation; legacy quoting cannot
advertise native route creation. Missing/rejected rule pins and missing tiles
retain their exact old zero-cost fallback, and nil diplomacy skips transport work.
No new KnownNone/intelligence, global cache or authority. The view borrows immutable
state only during synchronous generation; no callbacks or mutation occur inside.
New projections, even at the same revision, prepare their actual current inputs.

TDD runtime RED: same56 ordered actions with unlimited freight allocate1146 versus
530 without transport quoting (616 extra per-pair rule-copy allocations). GREEN
532 versus530, only2 extra preparation allocations. Three exact prechange functions
frozen with SHA provenance;72 full ordered-action scenarios plus500 cost comparisons
cover topology, caps, agreements/war, stale/foreign/absent/aliased cells, FIRST city
ownership, missing/rejected pins, overflow declarations and native history. Lazy
cohort retention and same-revision changed pin/capacity are tested. The oversized
raw coefficient fixture initially bypassed admission in its test setup; it now
passes the actually admitted scalar exactly as production does, preserving rejected-
pin fallback rather than relaxing compilation. Initial errors retained, not passes.

915 consumer/freeze named normal/893 named actual races/9 actual TEMP-Postgres CAS,
rollback/restart/replay/receipt/army-order/foreign-canary races PASS/no SKIP. Vet/build
and source/ownership/privacy review pass. Freeze547→548 declares only private helper
and updates existing visibility source hash; scope/roots/allowlist unchanged.

CPU-only9800 cells/16 cities/240 output actions: frozen3.279–3.627ms/~1.84MB/~4835
allocations versus shared0.245–0.261ms/234896B/2192 allocations. Complete requests,
SQL, native annual, terminal games and WHOLE AI turns are not measured here.
No original CTP2 bug was found/counted or mechanics changed. Full performance/AI
acceptance remains open. Evidence `/tmp/ctp-ai-parity-recovery/trade-prep-commit-*`.
