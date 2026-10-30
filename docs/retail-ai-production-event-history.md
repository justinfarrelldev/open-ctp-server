# Accepted owner production insertion history

## Why actual insertion evidence exists

`Governor::FillEmptyBuildQueues` decrements the selected source desired count only when BuildUnit succeeds. Planning a source item, accepting a queued planning command, or observing a later empty/completed/replaced queue is not that success. AI-047 additionally forbids a previous city's stale role from being debited for a later defense fallback.

The ordinary explicit `queue-production` mechanics path now emits owner-only `AIProductionObservation` facts AFTER the actual validated append and canonical EntryID assignment. Facts carry original command ID, city, item/kind, actual ordinary cost, position, turn and private family ordinal. No AI resources, desired counts, cursor or extra IDs/RNG are changed. Failed commands produce no evidence. Simultaneous planning produces none until execution; successful replayed inner commands retain their OWN command IDs under the later parent round event, while a later capacity-rejected trial contributes nothing.

This increment originally covered the explicit append branch. The subsequent [replacement/edit evidence increment](retail-ai-production-replacement.md) now adds exact actual NEW insertion rows from accepted ordinary edits, with explicit optional operation binding; retained/reordered/clear-only rows are not insertion debits. Automatic existing server governor mutations and complete edit/removal/clear-result histories are not silently claimed as covered. First-turn-of-war replacement and full production controller sequencing remain unfinished.

## Version and trace compatibility

The existing private city observation batch keeps its schema and city field contract. New insertion facts opt into the separate optional `ctp2-ai-own-production-insertions-v1` family/version; both new fields omit when unused. Production-only parents still serialize cities as [] so the existing settlement/city-history API remains a valid empty family, not malformed/null data. Missing old production family means no recorded insertions, never reconstructed history.

Transient traces are discarded on initial canonical Apply clone, copied immutably into internal trials and stripped from returned canonical state. Production-first traces do not allocate a whole-map coordinate index; a later real city callback lazily initializes its geometry without dropping the production entries. Every new mutation/fact remains inside the ordinary accepted event/receipt/outbox transaction already used for city observations.

Family ordinals are intentionally separate; this is NOT a completed cross-family global chronology driver. The full phase/controller must bind each family version/cursor and appropriate baseline/retention interval before consuming it.

## Actor-only bounded reader

`ProductionObservationHistory` is an internal read-only gateway capability for its active server-controlled actor. Human/legacy/terminal/future-frontier/canceled requests fail. It returns a separate versioned DTO/cursor, distinct from city cursors. Reads do not advance work or debit demand.

The store's closed city/production query variants share one bounded reader:32 parent rows,128 actor facts plus lookahead,8MiB entry bytes. Actor filtering occurs BEFORE numbering and LIMIT. Canonical family ordinal is removed before admission; foreign fact count/order/content never become actor DTOs or ordinals. The historical internal SQL `cities_kind` column alias is the selected-family shape in this shared row envelope, not a city-fact reinterpretation.

Strict admission checks parent sequence/revision continuity, immutable pins, family schema, recipients/count, partial-parent cursor/ordinal continuity, required nonnull fields, own identity, actual item kind, cost/position/turn bounds and accepted command/entry references. Unknown/foreign/global-ordinal/malformed/truncated evidence errors instead of masquerading as a complete resync. Retention loss has a production-specific gap error. Fixed-frontier pagination cannot skip or replay the remainder of a parent.

## Verification

Missing-API RED -> GREEN covers actual accepted insertion and bounded reader contracts. Source command tests prove actual queue identity/cost, no caller mutation or RNG grant, queued-only vs executed commands, rejected capacity-trial isolation, trace copying and production-first/city-later geometry. Human/legacy and malformed/foreign/version/global-ordinal/gap cases fail closed. Public SSE projection strips all private city/queue/entry/command canaries for actor and unrelated viewers.

Fresh real PostgreSQL16 tests use one-connection TEMP tables in a disposable local container: ordinary accepted queue command -> exact event JSONB -> actual actor-filtered SQL -> strict gateway admission. Adding foreign production canaries ahead of the own fact leaves exact actor bytes unchanged. The same new production-only event remains a complete empty city family for existing settlement replay. Original city query acceptance runs alongside it. This is actual SQL/JSONB evidence, not sqlmock-only evidence or independent retail-binary verification. The source fixtures also corrected human-player indexing and terminal-state cleanup setup errors; neither was a production defect.

## Remaining work

The subsequent [accepted build ledger](retail-ai-accepted-build-ledger.md) now matches tracked normal accepted command/item/entry references to their typed source roles, derives desired demand exactly once, and persists cursor/state with the next REAL ordinary command/pass through the existing work CAS. Actual two-city accepted insertion/restart/tie chronology is separately evidenced there. Complete native city order, failed deferred command/abort/first-war chronology, policy/economic inputs, event retention/activation and full governor/controller behavior stay unchecked. Do not mark the broad build/governor item complete from this evidence producer/reader.
