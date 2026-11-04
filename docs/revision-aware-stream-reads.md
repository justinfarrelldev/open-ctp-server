# Revision-aware snapshot stream and terminal probes

Only opt-in `snapshots-v1` connections suppress duplicate full snapshots. Each
connection stores its own last delivered revision after normal authorization and
subscribe-before-read. Initial/current/reconnect requests still perform the full
read/project path. Later SQL CASE returns NULL canonical bytes only for that same
revision; a changed revision projects the complete requesting-viewer snapshot even
if its event cursor is unchanged. No cross-viewer or cross-connection reuse. Legacy
durable event resume/expired-cursor resync and outbox/wakeup recovery are unchanged.

A terminal probe reads the terminal envelope first. Non-object JSON roots and
case-aliased legacy root keys fall back to the complete JSON so decoder failures
or ended flags cannot become false known-none. A true hint never authorizes or
supplies a DTO: reread the complete state, recheck ended, then use the same viewer
projector and actual cursor. Late false, missing row, SQL/cancellation/projector
errors never emit an invented terminal or partial snapshot. This reduces transfer
and Go decoding, not necessarily PostgreSQL TOAST/decompression or all DB work.

The strict memory SQL driver implements only the exact production CASE shapes,
including schema/missing-row/NULL and legacy fallback semantics. No wildcard SQL
acceptance. No game mechanics, RNG, receipts, authority, history, active-controller
selection or original CTP2 behavior changes; no original-source flaw is counted.

## Evidence

Actual parent runtime RED: duplicate revision wake projects/emits three snapshots
instead of two; active Terminal issues the complete-world query instead of narrow
metadata. No missing API/compiler-only RED. Existing API test uses a test-local
expected SQL contract before production implementation, then normal tests use the
actual constant. Complete runtime RED log retained.

Final703 consumer/freeze named normal and681 named actual-race passes, no SKIP.
These include actual disposable TEMP-Postgres9800-cell JSON CASE transfer checks,
same-cursor/new-revision delivery, alias/non-object/malformed roots, HTTP subscribe/
wake/duplicate/new-revision projection/privacy, error/cancellation/missing-row/
late-false cases, memory driver shape and durable outbox recovery tests.9 actual
TEMP-SQL source-work CAS/rollback/restart/replay/receipt/army-order/foreign-canary
races pass. Vet/build/source review pass. A missing new metadata expectation in
one existing visibility test initially failed; only that SQL expectation was
added, retaining all original private-payload assertions. Failure log retained.

The complete9800-cell SQL fixture is a transfer-boundary fixture, not a native
annual/gameplay/terminal-game acceptance history. Unchanged revision transfers no
canonical world; active metadata is under100 bytes instead of the full JSON.
Changed/terminal payloads remain full viewer projections. No complete-request or
WHOLE AI-turn speedup claim. Existing fullgame/native original-factory failures
and the entire remaining AI-parity objective stay open.

Evidence `/tmp/ctp-ai-parity-recovery/stream-commit-*`.
