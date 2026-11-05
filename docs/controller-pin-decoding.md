# Single-pass ordinary controller-pin fields

The current full2050-round diplomacy race profile attributes1.42CPU seconds to
`AIControlState.UnmarshalJSON`. Its old guard scanned/copied each value into
RawMessage, including base64 player work, then unmarshaled the entire pin again.
The successful closed-shape path now decodes ordinary fields directly once.

## Semantics, not authority

The four protected history-version keys retain their EXACT case-sensitive
raw duplicate/null guards. Typed field matching retains JSON's folded matching,
including Unicode long-s/Kelvin equivalences to ASCII names. Repeated ordinary
fields retain stdlib merge/null/array-reuse behavior. Large integers remain typed,
work bytes remain owned decoded base64, unknown fields remain ignored JSON.

Only static reflected field names/indices are retained. No game/player/turn/work,
validation, source state, source factory or CAS approval is cached. Field plans
reject custom child methods/codecs, maps/interfaces, private/embedded fields,
unsupported/deep shapes, invalid root names/tags and folded name collisions.
All child decoders in the admitted path are closed ordinary stdlib data types;
there are no borrowed callbacks to execute speculatively before a later guard.
Future unsupported shapes fall back to the original decoder. Root future semantic
changes are guarded by an AST fingerprint of the unchanged original body tail.

On ANY error or uncertain shape, the complete original RAW-FIRST decoder reruns.
This preserves first-error ordering/type/offset/text even when a bad typed field
precedes a protected duplicate/null key. Receiver assignment happens only after a
successful complete object and EOF. Malformed input can cost more from fallback;
this is not a universal throughput or denial-of-service improvement. Domain/state
validation, raw native guards, current actor/work/source checks, ordinary bodies,
Apply's second post-verifier validation, queued ownership and RNG are unchanged.
This is Go representation work, not a CTP2 mechanic or original CTP2 bug correction.

## Verification and limits

Runtime RED163old/163actual, GREEN163old/152actual allocations, three race
repetitions. Complete frozen original output/error/receiver/input ownership
oracle includes unknown/corrupt/trailing input, Unicode/escaped names, duplicate
case variants, scalar null merging, repeated arrays, malformed base64 and large
integers. Type-shape fallbacks and original-tail AST audit protect the assumptions.
Differential fuzz21657executions/5s, then15516executions/5s after final review,
passed (finite coverage, not exhaustive proof).
Three100-iteration kernel samples:206–231us/105KB/163alloc original versus
112–187us/83.5KB/152alloc prepared. No whole-turn/SQL speedup inferred from kernels.

Current project exhaustive1576-test engine normal inventory still has6top-level
nuclear tests (7leaf cases) failing the original-work-CAS/locked-factory requirement.
Service normal143-test inventory has the eighth factory failure in the diplomatic
map fixture. Disabling the new prefix reproduces all8 failures with the original
decoder; these remain required full-goal work, NOT waived or counted passing.
All548AI normal tests pass, including the complete2050-round history. The547-test
AI race inventory excluding ONLY that known45s failing history passes in exact
bounded shards; one loaded aggregate timeout was rerun unchanged alone successfully.

All selected owned/raw/control/queue engine races and consumer races pass,
without skips. Final675-scope freeze, vet/build and focused proof races pass. Authentic
native country/settlement/explore/readiness/happiness/Hut SQL tests run unchanged
per-mode when multi-mode parent invocations exceed45s; simultaneous Hut race still
exceeds45s even alone and remains OPEN. A mistaken empty regex invocation is NOT
credited. Hybrid Hut passes with the corrected exact selector. Complete-state/
CAS/restart/replay/receipt/outbox/privacy assertions are not removed or shortened.

Performance and combat are the user's first workstreams; the complete AI-parity
checklist remains required except independent verification. Work stays in this
repository with Git, no auxiliary projects/worktrees, no subagents or client edits.
Logs are local Git metadata under `.git/verification/ai-control-decode`.
