# Exact controller-envelope representation shortcut

The controller private-read cache's cold path recognizes only the exact emitted
unescaped two-field ASCII/base64 envelope shape. Current context, byte limits,
SHA-256 validation, owned output and the shared FIFO/byte budget remain ordinary.
This is not actor, work-CAS, replay, rules/world, source or factory authority.
The mandatory second post-verifier state validation is untouched.

The recognizer checks fixed prefix/separator/suffix and 64 lowercase hex hash
bytes; data bytes must be the base64 alphabet/padding, never literal CR/LF or
escapes. Strict standard-base64 decoding rules out nonzero trailing padding bits.
Every uncertain input follows the ORIGINAL strict JSON decoder, then the same
semantic checks. Thus otherwise accepted noncanonical base64, JSON aliases,
escaped names/data, whitespace, field order, duplicates, nulls, bad shapes and
first-error precedence keep their existing behavior. No error from the shortcut
is published. The decoded bytes and hash string are independently owned.

A fixed type-metadata guard requires the exact current two-field built-in types,
JSON tags and absence of root codec methods. Future fields, named types/codecs or
tag changes automatically disable the shortcut. Only immutable type/alphabet
metadata is retained, not request values or admission decisions.

Source reference: Go1.23 `encoding/json/decode.go:919–946` unquotes a JSON string,
allocates StdEncoding.DecodedLen and calls StdEncoding.Decode for []byte. The
shortcut uses this standard decoder only after proving the string needs no JSON
unquoting/validation; uncertainty falls back. This is a Go representation
optimization, not an original CTP2 bug or rule change.

Evidence under `.git/verification/canonical-controller-envelope/`:

* Causal allocation RED17 -> GREEN6 for a 3584-byte payload, retaining current
  digest/length checks. Five new tests include a separately implemented frozen
  strict-decoder/validator oracle, every possible byte replacement at every
  position of a valid envelope, padding controls, ownership and16 readers.
* Differential fuzz passed97,757 initial and57,465 post-refactor executions.
  Initial fuzz invocation hit its OUTER55s build+execution deadline; it is
  retained uncredited. Warm bounded retries passed; no deadline increased.
* Normal cold envelope benchmark (three samples): 112-byte payload2.14–2.22us
  -> ~.55–.57us,14->6alloc; 3584-byte28.3–28.5us ->7.70–8.08us,
  17->6alloc/19168->4368B;28672-byte214–224us ->59.3–59.8us,
  20->6alloc/162528->33040B. These are envelope components, not whole requests.
* Entire current AI normal inventory553 tops passed in exact bounded shards,
  with original installation and both TEMP SQL DSNs selected, no skips.
* Both baseline and first optimized unchanged2050-negotiation history race
  profiles AND the final unprofiled test STILL time out at45s. Different host load/work frontiers prevent a
  whole-history CPU speedup claim. Whole9800 requests/turns, native Driver/year,
  current defaults and full-game acceptance remain open.

Four unchanged genuine readiness three-body TEMP SQL race leaves passed in
sequential/long-turn/simultaneous/hybrid (29.17–29.46s each); these are not a full
native owner-year or Driver proof. HEAD-only full standard vet additionally
exposed and repaired a pre-existing published scalar-test dependency on unpublished
combat; its actual combat regression remains in the working combat companion.

Publication and wider-regression status is tracked in
`plans/checklists/canonical-controller-envelope.md`; neither this document nor
hook success implies deployment or completion of the full AI/six-issue objective.
