# Private AI work preparation

Performance only. A private checkpoint is not source authority, proof of a native
birth, a locked factory, or a completed ordinary body. No such checks are removed.

## Pure canonical-byte admission

`validateAIWorkData` repeatedly decoded and re-encoded the same canonical object
for UTF-8/schema/canonicality checks. A process-local memo now recognizes only
previously admitted **exact complete bytes**. The original first-admission function
is unchanged. Four entries and8MiB aggregate owned key payload bound retention;
FIFO hits do not refresh age. Invalid data is never retained. Disabled/oversized
memo inputs use original admission; concurrent duplicate misses are harmless.

Keys are copied immutable strings, not caller byte aliases, hashes or mutable
checkpoint objects. Same-length schema edits and every changed byte miss. No
parsed graph, actor, digest, current world, history, eligibility or CAS result is
cached. Hashes, actor/turn/sequence, controller/profile/world membership, source
work CAS, native graph and locked-factory validation still execute normally.
The cache retains up to8MiB additional private byte payload plus bounded metadata;
cold misses allocate an owned key. No keys/data are logged or exposed publicly.

## Guard-only typed controller envelope

The existing control JSON decoder only guards raw optional history-version keys
and trailing syntax, then performs ordinary typed decoding. Already validated
typed envelopes cannot represent duplicate/null raw keys. Their value/pointer
execution copy now uses the existing JSON-semantic field copier. It still owns
all player slices and byte data, normalizes UTF-8 strings/omission exactly, and
preserves byte-data base64/nil-empty/large-integer semantics. No shallow/COW trial
or callback shortcut. New fields participate automatically; any future custom
encoder disables the exception. Changes to decoder semantics must revisit this
specific guard-only assumption. Untrusted loading continues using the actual
raw decoder, including optional-history null/duplicate checks.

## Red / green / refactor

* Genuine runtime RED: repeated exact work admission32 allocations instead of0;
  typed controller99 allocations versus6 field-copy reference. Both pointer and
  value routes, including the actual State.AIControl pointer, are covered.
* Independent frozen first-admission oracle compares canonical bytes and all
  first errors, including schema/UTF-8/size/trailing/ordering/duplicate cases.
  Own-key mutation, exact changed-schema rejection, FIFO/aggregate limits,
  disabled/oversized fallback and concurrent duplicate/eviction accounting pass.
* Whole original JSON/owned-state comparisons include arbitrary byte data,
  nil/empty pointers and slices, UTF-8 and integers beyond2^53. Mutation of copied
  work bytes/player records cannot reach input. Warm admission cannot authorize
  altered actor/turn/sequence/hash/controller/lifecycle/world/pin facts.
* Refactoring the existing pointer copier avoids codec dispatch at the pointer
  boundary; no unrelated custom codecs are bypassed. Strict raw controls and
  Apply's second post-verifier validation remain intact.

## Measurements and scope

Three paired100-iteration hot-kernel samples with32 bounded canonical body rows:

| Operation | Original | Prepared |
|---|---:|---:|
| Canonical admission |39.6–49.5µs /28.7KB /441allocations|29.6–54.9ns /0B /0allocations|
| Owned control-pointer copy |54.2–60.9µs /16.5KB /100allocations|1.05–1.67µs /2.54KB /7allocations|

These hot kernels exclude cold admission, SQL/network and whole-turn work. No
claim that a cache hit validates controller-specific graphs or any source body.

Isolated1144top/2051named engine normal and516top/955named AI normal pass/no skips.
Relevant307top/508named engine races,893consumer races and entire112top/207named
service races (actual TEMP PostgreSQL) pass/no skips. All515 AI race tests other
than the explicitly isolated long-negotiation case pass (954named). The unchanged
governor evicted-rejection history passes23.63s at original45s/55s bounds. The full
2050-round/>4096-event diplomacy history still exceeds45s; it is NOT checked off.
No histories, restarts, assertions or budgets were shortened or inflated.

Fresh profile confirms pure work JSON/control reparse costs disappear, but native
runtime cloning and diplomatic record/checkpoint preparation remain. No original
CTP2 defect count is added for this Go processing optimization. Remaining source
quote/dependency/ownership and sparse/dense9800 whole-turn acceptance remain open.

Final freeze/vet/build/normal hook, exact inventories and integrated-WIP publication
are tracked in `plans/checklists/request-efficiency.md` and
`/tmp/ctp-ai-parity-recovery/private-work-*`.
