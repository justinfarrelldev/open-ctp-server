# Command-coupled owned-city observation history

This implements **event production and bounded actor-only history reads**, not the complete history replay/controller. Live decisions still use the existing heuristic. No new game is silently activated or migrated.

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

## Bounded actor-only history reads

`AIGateway.CityObservationHistory` now reads a fixed inclusive event-sequence frontier, supplied from `ControllerInput.EventSequence` at the same revision as its viewer/work snapshot. The reader authorizes an active AI actor with an explicit compatible policy pin, verifies game/rules/catalog/schema identities and refuses human, legacy, terminal, future or invalid-scope reads. It returns private DTOs, never canonical aggregates/events or foreign work.

A cursor is `(sequence, actor_ordinal)`: ordinal-1 means a fully consumed parent event, and the initial cursor is `(0,-1)`. Partial parents retain exact continuation. SQL filters own city facts **before** row-numbering and removes original global ordinals. Therefore cursors/returned facts cannot expose how many hidden foreign city changes preceded an own fact. The query uses the existing `(game_id,sequence)` primary key, fixed32-parent windows, limit+1 actor-entry lookahead and <=128 returned entries/page. Reads carry context and an aggregate8MiB selected-entry byte bound. There is no new history table or mutable AI store.

Parent sequence continuity, complete bounded-window tails, revision/envelope consistency, recipient-scope integrity (including malformed/missing recipient rejection), own-count/prefix coverage and strict fact fields/actor-relative ordinals are checked before claiming completion. Lost/pruned/missing history returns `ErrCityHistoryGap`, not an SSE-style current-snapshot resync falsely claiming the chronology was restored. No deletion/retention compaction is introduced; the eventual consuming controller must preserve required history/cursor ranges. Completed older frontiers do not silently join newer observations. Completion certifies the requested canonical-journal interval, **not** an unrecorded pre-activation history or full native controller.

Missing-API/field REDs: `/tmp/ctp-retail-ai-city-history-{store,count,gateway,frontier,recipient}-red.log`. GREEN/review: `/tmp/ctp-retail-ai-city-history-{store-green,gateway-green,review}.log`. Cases cover partial-parent continuation, empty foreign-only parents, fixed frontiers,32-parent traversal, gaps/pruned/truncated prefixes, malformed/foreign/pin-mismatched facts, global-ordinal rejection, invalid cursor/limits, byte bounds and pre/in-flight cancellation. No already-green invariant is claimed as a runtime failure.

Opt-in Go tests (`CTP_AI_HISTORY_POSTGRES_DSN`) run against a disposable PostgreSQL16 container with connection-local TEMP tables. Actual SQL acceptance verifies actor filtering **before** ordinal assignment, hidden foreign insertion noninterference, partial continuation and unrelated-actor emptiness. Another test feeds an accepted ordinary engine founding event through actual JSONB storage -> actor SQL -> private gateway admission. Logs: `/tmp/ctp-retail-ai-city-history-postgres.log` and `...-review.log`. This is real database/query boundary evidence, not independent retail AI behavior/provenance verification; normal sqlmock authority/gap/rollback tests retain their scoped role.

These are source/pinned-server chronology and safety scenarios, not independent original-binary traces or proof of a complete native controller. Identity-bound history replay into settlement/diplomatic/controller memory, remaining actor-event families and command-coupled cursor consumption remain unfinished. Merely storing/reading these facts does not complete that integration.
