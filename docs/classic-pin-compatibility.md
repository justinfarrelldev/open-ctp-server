# Classic AI acceptance pin compatibility

## Corrected boundaries

`RetailMovementVersion == 0` (including omitted movement metadata) is the
historical classic policy, not a silent opt-in to retail movement corrections.
The player-pathfinding correction had added a new secondary human route tie to
these old worlds. Their seeded exploration consequently chose a different first
step at revision 10. Classic viewer navigation now keeps its original neutral
entry costs and no secondary preference. Retained classic routing keeps its
historical route-selection cost; this does not discount actual movement payment.
The unique-direct-prefix shortcut is disabled for classic human routes because
its corrected-geometry uniqueness proof does not apply there.

The corrected retail policy still excludes the skew-coordinate discount, keeps
primary terrain cost ahead of human shape preferences, and retains the exact
clicked destination. Its existing all-direction, wrapped, cheaper-terrain,
affordable-prefix and restarted-arrival tests remain unchanged. The new
observed-opponent scripted-human approach is likewise limited to the explicitly
selected retail policy, rather than retroactively changing classic scripts.

A second independent drift changed classic AI union proposal IDs and candidate
receipt/ranking keys. The projector now advertises the historical `ai-union-…`
identity for a real classic AI actor. Humans and selected retail/native diplomacy
retain their existing identities. The controller still requires the actual legal
action and owns its exact payload. It preserves historical ranking/receipt keys
only for that exact advertised classic ID; arbitrary advertised IDs, missing
actors and missing legal actions do not acquire compatibility permission.

These are Go policy/version-boundary defects, not newly counted original CTP2
bugs. No default native activation, public/private facts, RNG rules, command
admission, scenario budget or expected acceptance hash changes.

## Evidence and remaining integration boundary

`.git/verification/classic-pin-compatibility/` records the exact candidate index
and a compiler/standard-vet overlay excluding unrelated mixed WIP. Four complete
runtime package suites pass (engine, AI, rules, visibility). The source-selector
inventory test reads files directly rather than using Go's overlay; its unchanged
binary is therefore run separately against an exact candidate source-data
snapshot. The same method validates the complete 569-file freeze, including
ordinary malformed-manifest/import/allowlist guards. This snapshot has no module
or worktree and is not an alternate implementation.

All three original fullgame gates pass with **unchanged** expected artifacts:
clean/clean/restart equality, the pinned minimal public executor and row two.
Each also passes individually under race instrumentation (64.901s, 65.064s and
71.783s). Runtime navigation/union race gates and full standard vet pass. An
over-broad combined fullgame race invocation reached its suite timeout; it is
not credited. The three exact acceptance names were rerun separately, without
changing their scenario budgets or individual timeout bound.

This does not certify all uncommitted integration work. In the complete mixed
worktree, a separately corrected combat army-pointer lifetime defect changes the
actual combat outcome from the historical erroneous `retreated` to
`attacker_won`. A dedicated regression reproduces that defect against the old
combat body. That safety correction is separately reviewed in `combat-army-identity.md`,
including its sole-event artifact consequence; it is not undone or hidden in
this compatibility patch. Native
nuclear/map fixtures still require authentic work-CAS/factory/lifecycle history;
no authority bypass is introduced here.
