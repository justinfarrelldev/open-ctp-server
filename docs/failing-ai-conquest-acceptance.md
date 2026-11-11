# Conquest acceptance: execution repair and remaining artifact gate

## Latest compatibility boundary

The investigation below describes the pre-compatibility mixed worktree.
[Classic pin compatibility](classic-pin-compatibility.md) now identifies and
repairs both old-policy drifts without changing expected hashes: human route
secondary ties and classic AI union ID/receipt keys. Its exact candidate passes
all three original fullgame gates normally and under race instrumentation.
The remaining mixed-worktree delta is a separately corrected combat pointer
lifetime defect, not an unexplained route/hash mismatch. Its separate [lifetime review](combat-army-identity.md) proves the false-retreat
oracle and documents the exact single-event correction. The renewed exact hashes
pass both narrow-candidate and full mixed-worktree acceptance; the bug is not
restored to manufacture an old outcome.

## Execution defect

The public scripted human explorer treated its visited-tile novelty preference
as an absolute prohibition. It could observe an opponent two cells away while
refusing to revisit the legal, already visited adjacent attack position. The
original regression returns `no visible legal frontier` without moving.

For the explicitly selected retail movement policy, the repair first considers a one-step approach to a currently projected foreign
unit, using only projected coordinates, legal movement and the viewer planner.
It retains enough nominal movement for combat, does not submit combat itself,
and does not inspect canonical state or invent a foreign army. Existing stable
coordinate ordering applies. Unavailable approaches fall back to exploration.
This is a scripted-human policy repair, **not** retail AI/native-controller parity
or a newly discovered original CTP2 defect.

Regression negatives cover exhausted attack budget, expensive/stale/blocked or
wrong-domain approaches, own units, unknown owners and missing target tiles.
The original exploration tests remain in force. No scenario budgets, terminal
conditions, expected hashes, authority gates or production path costs change.

## Remaining artifact mismatch

Both clean executions and the restarted execution now agree on winner
`account-1`, reason `bloodlust_conquest`, state hash
`accaa2b322b685c6eea43a6395424b2b4cda5cd7e2bef7c2398aea83685cd51a`,
and event hash
`e7ebd22ab0c615af54bc3b28e1280a70af11eb0d22e9ec53de569e9aad04a3a9`.
The separately pinned public-executor acceptance is still **failing**. These
observations do not replace its expected artifacts.

A detached worktree at the pin's topology commit `0bcb549c` reproduces the
original state/event hashes exactly. Diagnostic public command traces show the
first divergence at revision 10: the original scripted human moves from
`tile-6-5` to `tile-5-4`; the current human planner selects `tile-6-4`. This
predates the observed-opponent approach. The intervening player-geometry repair
`d4b6ac01` deliberately changed human route preferences to exclude the skew-map
cost-discount porting defect (see `player-pathfinding.md`). It must not be
reintroduced into ordinary movement merely to recover an old hash.

Terminal snapshots retain identical rules, winner, captured city/owner/population
and survivor health. The baseline ends at turn 51/revision 244, versus current
turn 49/revision 235; human survivor position and subsequent chronology differ.
This identifies a real policy/route migration problem, not hash nondeterminism.
It does **not** prove a complete-game native acceptance pass or justify silently
repinning expectations.

## Verification evidence

Local diagnostic artifacts are under
`.git/verification/failing-acceptance-priority/`:

- `exploration-reproduced-red.log`: original explorer fails the actual public
  visited-position regression, with unchanged regression assertions.
- `exploration-green.log`: approach regression, negative cases and existing
  frontier-explorer controls pass.
- `current-confirmed-green.log`: clean/clean/restart execution equality and
  unchanged row-two production acceptance pass.
- `topology-baseline-test.log`: original pinned state/event artifacts pass on
  the exact historical baseline.
- `baseline-trace.log`, `current-trace.log`: diagnostic public command histories.
- `baseline-terminal-state.json`, `current-terminal-state.json` and matching
  `*-terminal-events.json`: diagnostic complete terminal snapshots/events.

Diagnostic instrumentation uses private Go overlays only; it is not part of the
implementation or credited as an ordinary production acceptance gate.
