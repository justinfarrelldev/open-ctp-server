# Command-coupled owned-city observation history

This implements **event production**, not the complete history reader/controller. Live decisions still use the existing heuristic. No new game is silently activated or migrated.

## Why snapshots are insufficient

Source `CtpAi_CreateCityEvent`, growth/kill handlers, `SettleMap::HandleCityGrowth` and `MapAnalysis::UpdateBoundingRectangle` receive city chronology. A later observer snapshot can omit an intermediate population/ownership state entirely. Existing actor-bound snapshot settlement memory cannot reconstruct that missing information. The new journal supplies ordinary authoritative mechanics facts rather than querying hidden foreign growth.

## Canonical boundary and scoping

`engine.Event.AIObservations` optionally stores a `ctp2-2003-ai-own-city-events-v1` batch inside the existing canonical durable command event. Its header binds game, rules and AI catalog from the explicit AI-control pin. Entries preserve actual callback order/ordinal, current pinned engine turn, recipient/own city identity, type, position, previous/current population and create/capture/loss/population kind. Engine turns are not silently translated into a native AI round.

Only a city's AI owner at the mutation boundary receives its fact. Capture records former-owner loss before new-owner acquisition, independently filtering human owners. No foreign private buildings, live health, treasury or unobserved third-party city census is exposed to a recipient. Unknown legacy geometry is explicit (`position_known=false`), never an invented coordinate0 or silently discarded ownership event. City radii still require the ordinary pinned public rules; this is not authority to use hidden settlement data.

Legacy nil AI-control games emit no batch and preserve omitted bytes. Pinned AI control enables only this observation protocol, not retail decision activation. Entries contain observations, not executable orders, resources or an AI-only gameplay advantage.

## Mutation and transaction chronology

Hooks cover founding/ruin cities, ordinary conquest/revolt transfers, removal/disband/nuclear/flood/park deaths, production population cost, each food growth/starvation/normalization transition, victory enslavement, bombardment, railway population gain, slave raids/terror and both nuclear paths. Geometry is indexed lazily once per nonempty in-flight batch and shared read-only across internal clones; there is no per-city world rescan.

An execution-only `json:"-"` trace is never canonical or client state. Initial Apply cloning drops caller-provided traces; planning preflight facts are discarded. Accepted resolution trials copy trace entries, so a later failed trial cannot mutate/drop earlier accepted facts. Round clones preserve the in-flight accepted trace. Finalization moves an independently owned batch into the command event and clears the transient trace. There is no extra clock, ID or RNG consumption. Legacy food/resource arithmetic is unchanged; an optional callback observes each real population transition.

The existing aggregate+receipt+event+outbox SQL transaction persists the batch. A failed command emits no event; a failed event write rolls the whole transaction back. Tests inspect actual SQL event bytes and inject failure at that write. This is sqlmock evidence, not independent PostgreSQL integration. Ordinary viewer command results and SSE retain their existing projections; canonical observation payloads are not public event data.

## Evidence

- Missing-API RED: `/tmp/ctp-retail-ai-city-events-red.log`.
- Genuine runtime chronology RED: `/tmp/ctp-retail-ai-city-events-chronology-red.log`: ordinary production reduces owned population2->1, then food regrows1->2 in the same command; the unchanged final snapshot had lost both facts. Simultaneous resolution also lost accepted facts through trial/round clones. GREEN: `/tmp/ctp-retail-ai-city-events-chronology-green.log`.
- Mutation review: `/tmp/ctp-retail-ai-city-events-mutation-green.log`. Its first test attempt used an incorrect revolt helper name and was a fixture compile error (`...mutation-red.log`), **not a runtime mechanics RED**; it is not claimed as one.
- Full-suite schema-audit runtime RED: `/tmp/ctp-retail-ai-city-events-copy-audit-red.log`. The execution-copy schema guard correctly required auditing the new ignored private shape. Its explicit trace-only omission is now paired with a nonnil-trace canonical JSON round-trip oracle; other future private/ignored shapes still fail the guard. GREEN: `/tmp/ctp-retail-ai-city-events-copy-audit-green.log`.
- Missing-geometry field/API RED: `/tmp/ctp-retail-ai-city-events-geometry-red.log`; explicit missing-state and ordinary known-position checks pass.
- Integration/review: `/tmp/ctp-retail-ai-city-events-{integration,review}.log`: owned transfer/removal/nuclear/park order, human/legacy exclusion, forged trace rejection, independent trial ownership, failed competing queued founding, exact restart state/event/RNG artifacts, ordinary-mechanics compatibility after removing only declared private metadata, actual service SQL commit/rollback and viewer SSE noninterference.

These are source/pinned-server chronology and safety scenarios, not independent original-binary traces or proof of a complete native controller. Historical actor-only gateway reads, bounded sequence/ordinal cursors, retention/completeness admission, identity-bound history replay into settlement/diplomatic memory, full actor-event families and command-coupled consumption remain unfinished. Merely storing these facts does not complete that integration.
