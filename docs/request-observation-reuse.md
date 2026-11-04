# Reuse unchanged command observation boundaries

The gateway still admits canonical storage, records **pre-command** visible facts,
executes the ordinary command atomically, validates the result, generates the full
requesting-player projection, persists canonical bytes/events/outbox and returns the
complete receipt. Stored idempotent receipts still exit before execution. This
workflow only avoids recomputing the **post-command fog boundary** when actual
observation inputs have not changed.

`visibility.UpdateAfterCommand` compares complete State/City values. New fields
participate automatically. Phase/Units differences reject early, never authorize
reuse. Only already-proven nonobservational queue contents/occurrence allocator,
stored production, revision/event/audit metadata may differ. Rename additionally
allows city names to differ, then updates names only for currently seeing viewers.
All rules, unit/city identity/effects/population/ownership, terrain, native roots,
nations, fog and turn/resolver data remain dependencies. Any other change uses the
original full Update. Full projection/forecasts/actions are **never** cached here.

Final ValidateState always runs, including invalid changed queues. Hidden fog
cannot be refreshed by matching old turn/revision stamps: the river/name patcher
uses the actual roster and current MovementSight. Only needed current rows get
copy-on-write inspection/river data. The actual AFTER execution state owns reused
facts independently of BEFORE. Canonical normalization differences are real input
changes, not ignored: a shorthand test fixture required ordinary canonical
admission before it represented the real gateway Noop boundary.

Regression coverage retains queue cancellation's head-removal production loss,
visible/hidden rename behavior, current river stamps, complete full-Update equality,
actual admitted ordinary Noop ownership and six-label dependency-only tests.
Those labels are **not** claimed to authorize bodies or normally have no effects.
Changed sight/world and invalid invariants still use full work or reject.

Isolated committed-baseline verification:684 consumer/freeze normal named/subcase
PASS,662 consumer actual race PASS,9 service SQL/automation/receipt normal and9
actual race PASS; no SKIP. Real disposable TEMP PostgreSQL tests cover source-work
CAS/rollback/restart/receipt, physical-body foreign canaries and army source order.
Vet and `go build ./...` pass. CPU-only9800 request stages on this baseline:
Noop93.51–100.17ms/~868k allocations ->81.98–82.14ms/~857k; changed-unit fallback
14.96–16.43 vs15.04–16.26ms overlaps, not a fallback speedup claim. Explicit warmup
on both paths, three samples each. These baseline numbers differ from later
uncommitted inspection/rule preparation; do not attribute those optimizations to
this commit. No DB/auth/network or whole-turn budget acceptance is claimed.

The full request-efficiency plan and checklist remain authoritative for broader
server/client candidates and AI parity. This atomic closure adds only the new
production `visibility/request_update.go` plus the existing service call-site;
freeze scope explicitly grows537→538, with no root/allowlist relaxation. No native
controller activation, original CTP2 defect, terminal-game or whole9800 AI-turn
acceptance follows. Source game observation/vision behavior is unchanged: this
is a Go request-derived-work optimization, not a new mechanic or source callback.
