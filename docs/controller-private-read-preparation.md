# Controller private read preparation

Performance only. This prepares raw maps and verified envelope bytes, not controller
graphs, replay outcomes, actor/world grants, work CAS or source/factory authority.

## Exact boundary

`controllerWorkRoot` still checks context, identity/version, current actor/turn,
canonical work bytes and their complete digest. New `engine.ValidateAIPlayerWork`
performs the same metadata/canonical/digest checks without allocating the discarded
constructor Data copy. Nil work still creates its ordinary owned schema root.

A shared FIFO recognizes only exact complete raw bytes in separate root/envelope
key domains. At most4 entries and8MiB aggregate raw-key+decoded payload are retained;
cached root maps have at most512 keys to bound metadata too. Cold misses retain
owned snapshots. Errors are never stored; disabled/oversized/wide roots use the
ordinary path without changing legality. Hits do not refresh FIFO age. Returned
maps/RawMessages and decoded byte slices are always independently owned.

Root parsing preserves unknown fields and exact numeric lexemes. Envelope
preparation does only the existing strict outer decoding, base64 and checksum.
Every call still checks the current context, envelope/data size bound, strict
**current target** decoding, canonical target serialization and final cancellation.
Bounds are not reused from an earlier caller. A custom target can mutate its input
or cancel the context without altering the cache or bypassing final checks.
No generic typed target, domain validation or source proof is memoized.

Keys and payload are private memory only; no diagnostics expose their contents.
This adds up to8MiB retained private payload plus bounded map metadata, separate
from existing engine admission caches. Cold snapshots add copies; oversized input
remains legal and uncached. Eviction clears FIFO references. No retained world graph
or schema/profile migration is introduced.

## Red / green / refactor

Runtime REDs: repeated root parsing13 allocations versus owned-copy reference;
verified envelope14 allocations versus1 required owned byte copy. The reference
map escapes exactly as the real result does, avoiding a misleading stack-only
reference. Frozen complete original root/envelope functions compare output and
exact errors across identity/turn/digest/schema/context/bounds/malformed cases.

Tests cover original unknown-field/number/base64/nil-work behavior, caller/root/
decoded-byte mutation isolation, cross-kind keys, FIFO/aggregate/metadata limits,
disabled/oversized fallback, concurrent misses/evictions/accounting, failed-input
nonretention, different target/unknown fields and cancellation during target decode.
The read-only engine API matches constructor-plus-digest validation without copy.
Refactoring avoids unused schema marshaling for nonnil work; no guard is removed.

Three paired100-iteration hot samples with128 large integer rows:

| Complete read operation | Original | Prepared |
|---|---:|---:|
| Root incl. current work validation |20.7–29.8µs /7.23KB /22allocs|3.40–6.76µs /3.71KB /9allocs|
| Envelope incl. strict target/canonicality |38.7–47.3µs /20.2KB /38allocs|22.3–23.5µs /13.4KB /23allocs|

Not cold admission, IO, SQL, complete AI turns or terminal acceptance measurements.

## Verified scope

Isolated1148top/2060named engine normal and522top/961named AI normal pass/no skips.
Relevant311top/517named engine races,893consumer and entire112top/207named service
races (actual TEMP PostgreSQL) pass/no skips. AI races:521top/960named pass, including
unchanged governor history23.01s. Full2050-round/>4096-event diplomacy still exceeds
45s under the original45s/55s budgets. No histories, restarts or assertions changed.
Full-AI race and sparse/dense9800 whole-turn/native-source acceptance remain open.

Source/ownership/privacy review, freeze/vet/build/hook and mixed-world integration
are tracked in `plans/checklists/request-efficiency.md` and
`/tmp/ctp-ai-parity-recovery/controller-read-*`. No original CTP2 bug count is added
for this Go processing optimization.
