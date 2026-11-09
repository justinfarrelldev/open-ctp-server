# Exact canonical diplomatic evidence decoding

The actual `DiplomaticEventEvidence.UnmarshalJSON` codec recognizes only the
eight exact `encoding/json` representations of its closed three boolean fields.
Those branches assign only `War`, `Peace`, `Trade`; they retain no input buffer,
mutable graph, callback, actor/world state or authority. Every other byte sequence
uses the unchanged strict token decoder, including whitespace, reordered/escaped
keys, malformed values, missing/duplicate/unknown fields and trailing content.
No field/knownness/error/policy/serialized-output change is intended.

This is **not a codec whitelist or skipped callback**. The real custom method
still executes on typed copies. The optimization is inside that method for fully
recognized canonical input, and introduces no new cache. Public/raw admission,
current state, source/original-work-CAS/factory checks and mandatory second
validation remain intact. No original AI defect is claimed.

## Proof and measurements

Allocation RED56→GREEN0 for canonical direct decoding. A frozen independent copy
of the original decoder compares resulting values, exact errors and unchanged
receivers on failure over all8 flags and noncanonical/adversarial cases.
39,653 differential fuzz inputs before refactor and29,912 after refactor pass.
A fixed-schema regression requires renewed audit if the boolean model changes.

The private checkpoint memo's existing purity pin correctly FAILED after the
method changed. Renewed review now independently pins **both** methods:

- canonical recognition: `c6243a26f48be211021ef3f44e6e0273db101b81414ced5e3a3a32a64433a97d`;
- strict fallback: original unchanged AST-body SHA256
  `147078289129d2c999d0fb8b21196a78ca1b6869d14b3bccd388a15fd576a96c`.

All8 evidence combinations are verified through original decode and cold/warm
memo reads, with mutated returned evidence unable to alter later reads. This
strengthens the old single-body/single-combination guard instead of merely
removing a failing pin.

Matched component benchmark: direct normal reference2.38–2.52µs/56alloc/2104B
versus7.1–7.9ns/0alloc/0B. Race direct11.9–12.9µs versus33–36ns; full ordinary
JSON marshal/unmarshal race18.75–20.94µs/61alloc versus6.29–7.03µs/5alloc.
These are component measurements, not universal request/turn speedups.

All548 exact current AI normal tops pass with actual required TEMP SQL DSNs;
combat127/247named, delivery19/73 and receipt19/26 race controls pass, as do
focused repeated engine/memo races, working freeze711, vet and build. The initial
purity-pin failure remains uncredited (tool-output excerpt retained after its
log path was overwritten by the successful full rerun).

**The unchanged2050-negotiation/>4096-event race still fails45s.** Its failed log
and CPU profile are retained; neither history/assertions nor deadlines were
changed. Whole9800-turn/full-request/default budgets, native city/owner callbacks,
actual AI Driver/full-game acceptance, eight authentic factory failures and the
six playtest parent issues remain required. No live pin/deployed executable or
client/source write is inferred.

Evidence: `.git/verification/canonical-diplomatic-evidence/`.
