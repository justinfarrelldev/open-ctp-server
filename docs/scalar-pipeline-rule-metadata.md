# Scalar pipeline metadata without copying the runtime graph

`SourceActorCityRoster` needs only the selected economic-pipeline version from
static rules before its current world/actor/physical-order checks. It previously
obtained an owned copy of the complete compiled rules graph for that one string.
The rules package now exposes `EconomicPipelineVersion(definitions, contentHash)`.

## Boundary and ownership

Warm reads use the existing compiler cache's EXACT full bytes, claimed pin and
nil-input namespace under its read lock. Entries were admitted by the unchanged
full compiler. Only an immutable string escapes: no graph, mutable pointer, world,
actor, callback or roster is returned or cached. No second cache/retention budget
is introduced. Misses, disabled or oversized cache reads call ordinary
`CompileRuntime`, retaining its validators and exact errors. Known absence is an
empty version, not native permission. Invalid inputs are not retained.

The roster reader retains original actor/nation/version/owner/rules binding,
`hasRuntimeDefinitions` behavior, selected-pipeline check and fresh complete
physical-city-order validation. Outputs remain owned; same-version current city
removal, ownership changes and invalid source histories still reject. No source
factory, original-work CAS, state validation, post-verifier validation, gameplay
body, event, receipt, projection or RNG contract is skipped.

## Verification

Runtime RED original2998alloc/actual2998; GREEN actual1 versus old2998–2999 in
three race repetitions, including preparation/warm lookup and actual owned roster
output. Frozen original full result/error comparison and genuine source-order
append/canonical-sort/ownership/current-mutation tests pass. Cache proofs cover
original compiler errors and absence, full bytes/same claimed hash corruption,
pin/nil/empty separation, independent cache bounds/disable/FIFO/concurrent eviction
and caller-output mutation. Synthetic private cache-entry tests prove mechanics,
not native data admission. Full rules normal and race suites pass without skips.

All24 actual native country/Hut/happiness/readiness/explore/settlement ×four-mode
TEMP PostgreSQL histories pass with unchanged commands, every-command restarts,
source authority, SQL receipts/events/outbox/privacy/global-RNG assertions. The
complete simultaneous Hut race previously exceeded45s; it passed37.85s after this
change inside the unchanged45s Go/55s outer limits. One later loaded long-turn
country invocation timed out, then its exact unchanged case passed33.04s alone.
The collection script's900s aggregate deadline interrupted reporting near its last
case; the last case's actual JSON log contains PASS. Neither timeout is a pass:
acceptance is the audited complete24 leaf-case set and successful exact rerun.

This is a large allocation reduction and a bounded parent-history improvement,
not a universal latency/whole9800-tile-turn claim. The independent complete2050-round
legacy diplomacy45s race and other full AI/default/whole-turn requirements remain
open. No CTP2 source mechanic/flaw or client code changed. Work remains in this
repository with Git; logs under `.git/verification/source-roster-runtime`.
