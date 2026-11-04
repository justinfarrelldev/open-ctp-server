# Orange turn rejection loop (game137)

## Correction

This is a Go server planner/worker defect, not stale client state or a new original
CTP2 AI flaw. Contact/regard is intelligence, not permission to propose a union.
The old legacy planner synthesized proposals for every relation, including a
barbarian contact whose viewer-safe legal actions exclude diplomacy.

`ai.diplomacyCandidates` now requires the matching advertised union action with
matching actor/target/payload. It copies the advertised deterministic proposal ID
and complete payload rather than manufacturing a different potentially illegal
identity. Existing bilateral pending/already-united checks remain; duplicate target
actions produce only one candidate. The union score remains430. No private foreign
census or inferred barbarian identity is required. New-source AI is not used as an
excuse to leave the active legacy path broken.

The worker does NOT submit a pass on rejected choices. Within each bounded RunOnce,
it attempts an unchanged rejected game/player/revision only once, leaving other due
games/players eligible. A fresh revision is eligible immediately; a later wake or
periodic sweep rereads canonical state and can retry. No retained blacklist grants
or denies command authority.

403/422 rejection warnings are emitted at attempts1/2/4/8/...; a single409 stale
race stays quiet, but repeated identical-revision409 is visible at2/4/8/.... Retained
diagnostic counters use fixed-size actor digests, bounded256-entry FIFO, no hit
promotion and saturating uint64 counters under a mutex. Logs contain game/revision/
status/attempts and the own actor ID (oversized IDs use only a digest), NEVER the raw
error, payload, credentials, rules or foreign/private state. Diagnostic memory is
not scheduling or rules authority.

## Evidence

- New planner regressions produced runtime REDs for unadvertised contact, normal
  union payload ownership and malformed/mismatched/pending/already-united actions.
  They now pass. The existing task11 test now provides the actual legal action
  its proposed-union assertion requires; no assertion or turn budget was weakened.
- New worker regressions produced actual runtime REDs: same rejected actor burned
  all32 drives/starved the next game; all repeated rejections were silent. New
  tests cover all four turn modes, revision reset, no synthetic pass, bounded
  FIFO/concurrency/saturation, quiet first409 and bounded/private-safe logs.
- Independently unmodified parent985a33af with the read-only saved snapshot
  reproduces the rejected barbarian union at revision217. The fixed ordinary
  Driver, using an owned memory copy and actual engine.Apply/visibility, accepts
  `[move-unit, move-unit, pass]`, reaches revision220 and ENDS Greek's turn27.
  Normal0.349s and actual race3.992s pass. Snapshot SHA256 remains
  `91f8be64542709767a69d78655ea84ecc92dd0627f39f869ae34a7fa48041553`.
  No live commands, database writes, deployment or live-game repair were performed.
  Private snapshot data/local diagnostic are not committed.
- All516 independently inventoried AI top-level tests/955 named normal checks pass
  fresh in twelve bounded batches, noSKIP, with the selected installation enabled.
  Relevant planner/driver and complete worker/mode/diagnostic actual races pass;
  engine-scope freeze549, vet and full production build pass.
- Broad unrelated AI race attempts are NOT reported as a full-suite pass:
  GovernorActualEvictedRejectionHistoryRestartNextCityAndAcceptedRoleDemand exceeds
  the unchanged45s test deadline even in isolation; the unchanged parent control
  also hits the outer55s bound. A separate long persistent-diplomacy race batch
  also exceeds45s. Histories/assertions/budgets were NOT shortened or enlarged.
  These long-history performance/acceptance requirements remain open in the full
  AI goal; they do not occur in the changed union/worker paths. The original full
  normal run also exceeded45s cumulatively; exact normal batches above replace
  that incomplete run, not its evidence. Test-only initial type errors are retained
  separately from runtime REDs.

Source self-review verified server `playersCanRelate` rejects barbarian diplomacy
and released `robotcom/FrmState/fsdiplomat.cpp` around174 handles player-index0
specially. Neither original source nor pins, controller identities, receipts,
command ordering/closeout, RNG, gameplay semantics or outbox recovery are bypassed.
Only the rejected choice is removed; no player is auto-passed or marked complete.

The newly built code must be deployed/restarted to fix the live worker; restarting
an unchanged binary alone reproduces the defect. Live game137 was left untouched.
After this fix, resume exact-health/whole-cell combat, remaining identical-function
performance work, then the unchanged full AI-parity goal. No full-goal completion
or native-controller default activation is claimed.
