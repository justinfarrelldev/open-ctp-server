# Viewer route preview

`POST /game/{game_id}/route-preview` is a read, not a command. The exact JSON
fields are `session_id`, `expected_revision`, `content_hash`, `unit_id`,
`target_x`, `target_y`. Zero coordinates/revision are valid. The parser accepts
one object of at most 4096 bytes, with no duplicates, unknown/null/missing fields
or trailing value. Actor/controller/idempotency/source authority are not inputs.

The service authenticates current human membership and resolves the actor from
the canonical account binding, using legacy numeric-player identity only where
needed. Membership and aggregate are read in one read-only repeatable-read
transaction. Revision, rules, aggregate counters and game identity are checked.
There are no command locks, command execution, receipts, ID/RNG calls, scheduling,
state/event/outbox writes or persisted cache entries. The database snapshot is
released before route calculation. Responses on this route are `no-store`.

## Result

Version: `ctp2-viewer-route-preview-v1`. The result binds viewer, unit, army and
complete known member IDs, revision, rules hash, turn, origin and destination.
Each leg supplies actual tile ID/coordinates and a zero-based owner-turn offset:
0 spends the current movement budget, 1 the next owner-begin budget, etc. The
ordinary first-move exception applies separately to every member. Future offsets
use the projected per-member capacity, adjusted for current damage, and a fresh
first-move flag. They do not predict healing, new damage or movement modifiers,
future hidden observations, or order/phase admission.

* `complete`: all legs reach the requested known destination.
* `partial`: a known prefix advances toward the destination, stopping at the
  observed frontier or when fuel or the next movement reset cannot be certified.
* `unknown`: no known advancing prefix establishes a route.
* `blocked`: current known planning facts yield no legal path.
* `unavailable`: unsupported/missing movement dependencies or ended/resolving
  frames. It is not evidence that the destination is impassable.

The kernel snapshots navigation dependencies before subsequent context callbacks.
It consumes no hidden-world lookup. Current known raw masks/roads/own-city and
AllBoatsDeepWater facts override lossy movement-domain inference when selected.
Selected native army forecasts require a bound, complete, unambiguous owned roster,
not merely matching `Unit.ArmyID` mirrors. Observation metadata is never command
or native-source authority. Human/AI path tie policy is a server-bound argument.

The forecast debits known fuel and models refueling at observed eligible
facilities, including the selected post-step fuel callback. It does not offer a
leg that would crash the selected unit. Exact native movement is used where its
current value is known; the preview stops rather than inventing an unobserved
native reset. Loaded units, off-map transit and incomplete source inputs return
`unavailable` when there is no certifiable prefix. Boarding and unloading are
separate commands, not steps of a movement route.

The `unit_route_preview` feature is advertised for supported bounded retail
movement geometry. It advertises the read contract, not availability or
permission for a particular unit. Apply the result only while viewer, unit,
member IDs, revision, rules hash, turn and destination still match.

## Evidence and limits

TEMP PostgreSQL HTTP tests cover sequential, long-turn,
simultaneous and hybrid reads, repeated fresh reads, stale revision and rules,
outsiders, foreign subjects and unchanged world/counters/receipts/events/outbox
with zero gameplay ID/RNG calls. HTTP identity uses the controlled existing
session adapter. The route fixture does not depend on unpublished combat/archive
work.

Ordinary retained-movement commands then complete the detour through persisted
SQL restarts in all four modes, without fabricated source callbacks or movement
points. Sequential/long-turn responses expose every leg. Simultaneous closeout
can execute the queued current budget and next owner-begin budget in one receipt;
its final position is checked against the corresponding bounded route prefix,
not mislabeled as separately persisted intermediate-step evidence. Hybrid closure
follows its actual conflict/planning stages and eligible actor.

Counterfactual hidden terrain/occupant/stat changes leave the authorized prefix
identical; every emitted leg must be in the actual current authorized navigation
snapshot. Kernel coverage includes tiny wrapped geometry, missing transit,
zero-max fuel-crash and whole-army ZOC exceptions. Source mask and roster
controls are declared kernel fixtures, not certification of genuine native
owner-year/Driver history.

Source boundary: `SelItem.cpp:1578` routes ordinary local armies through FindPath
and distinguishes unloading paths; the server does not turn movement preview
into an unload gesture. Ordinary movement legality/budget execution remains the
oracle; previews never relax boarding, assault or zero-movement combat rules.
