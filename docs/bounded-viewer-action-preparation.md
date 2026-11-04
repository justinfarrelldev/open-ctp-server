# Bounded viewer action and ZOC preparation

Per immutable authorized projection, index integer tile handles/coordinate aliases
and known occupant owners once for a unit-action cohort. Enumerate adjacent move,
landing, terraform/park and city-public-works candidates before expensive legality
checks. Sort candidate handles by ORIGINAL projection order; retain all eligibility,
full action payloads and final action sorting. Public works retains city-first
attribution/dedup and exact improvement-list order, preparing that static list once.
No game action, command sequencing, receipt contract or visible behavior is removed.

Planning ZOC first selects the SAME detected foreign eligible sources; then indexes
FIRST-ID terrain/coordinates and marks only authorized neighboring planning cells.
No sources means no spatial index allocation. FIRST-ID and coordinate aliases,
tiny wraps/self exclusion/cargo/own/stealth facts match the original full sweep.
No hidden source or missing fact is inferred, cached or persisted.

## Exact semantics, including legacy queries

A genuine runtime review RED exposed ID aliases, unnormalized coordinates and
extreme-coordinate helper behavior not covered by the bounded-coordinate proof.
Fall back to the original complete predicate for these legacy query inputs; they
do not become valid canonical gameplay admission. Both action and ZOC preparations
retain this fallback. No map sorting, normalization or authority is changed.

A second frozen-original runtime RED found that parks use distance <= 1, NOT
adjacency-or-same-ID: coincident cells with DIFFERENT IDs must remain candidates.
Park candidates now use that exact predicate, including the legacy fallback.
Other action families retain their distinct original center/adjacency rules.
These are Go optimization defects found before publication, not original CTP2
bugs. No original-source flaw count changed. Original ordinary bodies, source
callbacks, RNG, fog memory and errors remain untouched.

## Verification

Structural RED catches five old per-entity full-tile loops. Runtime alias/geometry/
ZOC/park RED logs retained. Four exact prechange function bodies are frozen as
oracles with SHA provenance;64 projection scenarios compare complete ordered
public-works/terraform/park/landing action structures and bytes, including positive
cases, stale/pending states, duplicate/coincident/out-of-grid cells and wraps.
Move full-scan and ZOC quadratic oracles cover payloads, affordability, storage
order, tiny wraps, hidden/cargo/own sources and aliases. Assertions not weakened.

819 consumer/freeze named normal/797 named actual-race passes/no SKIP;9 actual
TEMP-Postgres original-CAS/rollback/restart/replay/receipt/army-order/foreign-canary
races pass. Vet/build/source review pass. Same two exact known isolated fullgame
failure bodies persist; diplomatic row2 GREEN. Broader-root third failure and full
AI acceptance are not waived. Freeze545→547 declares only the2 private helpers;
only performance hunks are taken from mixed visibility.go, no native DTO/body edits.

CPU-only9800 cells/100units: frozen full move scan1.013–1.025s vs bounded preparation+
actions2.31–2.92ms. Explicit extra transient memory:~0.61MB/8728–8772 allocations vs
~1.59MB/9054–9057. ZOC394–398ms/0alloc vs1.09–1.65ms/~0.92MB/14alloc. No full-request,
DB/network, native annual, terminal-game or WHOLE AI-turn speedup claim.

Evidence `/tmp/ctp-ai-parity-recovery/neighbors-*`. Full audit and AI goal open.
