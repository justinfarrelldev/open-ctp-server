# Same-snapshot controller static rule preparation

## Measured duplicate work

`controllerInputFromSnapshot` builds a complete viewer projection. Projection
already creates an Inspector with an owned compiled rules graph, yet the adapter
then called CompileRuntime again to read static native-event/profile/program
metadata. On the working branch this logic is in the shared private
`participantInputFromSnapshot`; its AI/human locked-callback admission remains
outside this preparation change.

Runtime RED: full synthetic projection290 allocations versus controller input341.
One owned static graph was reconstructed after the same immutable projection.
Prepared input295 versus projection290-291 passes the unchanged +16 allowance.
Actual original-installation native constructor/input compares complete original
output and reports49401 versus46446 allocations (source/race sample). These are
complete controller-input preparation allocations, NOT command/whole-turn timing.

## Boundary and ownership

The ordinary ProjectContext API/output is unchanged and does not copy a pin.
A new ProjectContextWithControllerRules bridge runs the SAME complete projector,
then returns a read-only ControllerRulesView from that projection's Inspector.
The view exposes only static source-version and lazy native program accessors;
its underlying rule graph is private, not a borrowed mutable public pointer or
canonical State. OriginalAIProgram retains its existing immutable/owned-record
API. No world/actor/revision/work-CAS/birth/locked-factory approval is reused.

Controller-only Inspector construction owns the EXACT Version/ContentHash/raw
Definitions used immediately before rule compilation, after the preceding context
callback. After full projection and its final context callback, metadata checks
that owned key against the current borrowed pin. Changed/unprepared pins and
legacy display placeholders take the original current strict CompileRuntime path.
This prevents stale reuse if ctx.Err callbacks mutate definition bytes without
changing the declared hash. The private view is a snapshot read, never current
source permission; later ordinary source references are still checked against
actual State. No global game/rule-view cache is added.

Program construction remains lazy. The adapter validates the actual native
frontier/reference BEFORE calling NativeProgram, preserving the original error
order. Common projection loops/errors/cancellation and all source/private-work
checks remain. Current own work bytes are still separately copied; no foreign
memory or canonical graph reaches the chooser.

The working SliderSearch economic Inspector remains separate. Projection first
applies WithQueueIdentities; reusing its whole inspector for economic/source work
would require additional proof against the original snapshot/occurrence/source
boundary. This feature shares only immutable STATIC rules, not an unproven economic
or mutable callback scope. Other quote/provider preparation remains open.

## Red / green / refactor and safety evidence

* Frozen full original controller-input adapter compares complete legacy/native
  output and exact errors; real source constructor/program match, missing/null/
  placeholder/bad definitions, human/terminal/nil/canceled inputs and private
  canary/work ownership checked. Initial fixture compile errors/wrong rules-hash
  panic were setup failures, not the later genuine290vs341 runtime RED.
* Real engine context callback mutates borrowed pin AFTER graph construction;
  owned key stays unchanged, current strict metadata read rejects identically.
  Full adapter callback at the original final projection check proves the same
  rejection and exact context-call count. No validation approval crosses callback.
* Inspector default constructor shares only private construction code, not results.
  New State/City/source fields and original source references are unchanged. The
  reviewed order-reader AST inventory moves only the reader's name from public
  ProjectContext to its private shared body; no observation dependency is waived.
* This is Go derived preparation, not a CTP2 mechanics change or original flaw.
  Released static database composition is not live observation/factory authority.

## Gates and limits

Complete1155top/2085named engine normal and409top/1136named consumer/service normal
pass, no skips.20selected/38named Inspector/controller engine races and all16
unchanged sparse/dense9800 inspection subcases pass; full9800 authority and every
spatial assertion retained, original45s/55s deadlines. Consumer292top/911named races
pass. Full117top/225named service races pass alone after a concurrently loaded
aggregate hit45s during the existing four-mode SQL test; the timeout is not a pass.
AI536top/984named normal (including fuzz baselines),533top/977named races pass.
The2050-round negotiation race remains an explicitly open pre-existing45s failure;
no shortened history/larger budget or full-AI/default activation claim.

Initial whole batches also failed because the disposable PostgreSQL container had
exited cleanly externally. Its exact loopback binding was inspected; only that
container was restarted/readiness checked. Entire engine/consumer normal reruns
use real TEMP SQL and pass; connection refusals are not accepted evidence.

Synthetic complete input CPU samples under concurrent vet/build load overlap:
original229-749us versus prepared254-503us; no robust latency speedup claim.
Allocations332->285, but bytes107KB->115KB increase because the exact owned pin key
has a cost. Native complete-input allocation reduction is measured above; no
native whole-turn/SQL/network latency follows. Pin storage is request-local and
released with the preparation scope, no extra retained global payload cache.

Current mixed-source controller cases/native program/hostile pin callback pass;
the clean fixture's roughly49400->46400 allocations are a DIFFERENT scope from
the working38022->35044 sample and must not be conflated. Current engine pin tests,
visibility audit/context cases, all8 HTTP/cell TEMP SQL mode/cohort cases and
freeze674 pass. Isolated558 freeze, vet/build and unchanged normal hook pass. No broader native profile or client code is published.

Evidence: `/home/justi/Projects/open-ctp-ai-recovery/evidence/controller-rules-*`.
Broader quote/dependency, affected-fog, legal/planning/forecast keys, queued trial
ownership and9800 all-mode whole-turn acceptance remain required. Performance
FIRST, then user-prioritized combat using the complete client combat document,
then the unchanged entire AI-parity checklist. Client remains read-only.
