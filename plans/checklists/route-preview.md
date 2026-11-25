# Route preview server contract

Plan: [route-preview.md](../route-preview.md). This is the route feature checklist,
not the master checklist or release freeze.

- [x] Recover the viewer-only detour kernel and strict read endpoint on `73b7d194`.
  Actual known legs bind actor, unit, verified group, revision, rules and destination.
- [x] Separate complete/partial/blocked/unknown/unavailable; cover stale geography,
  exact group checks, known raw source masks and roads, whole-army ZOC, first move,
  current/future scalar budgets, cancellation, tiny wraps and hidden noninterference.
- [x] Actual TEMP PostgreSQL read/retained-order execution in all four modes,
  persisted restarts and stale revision/rules, unchanged world/receipt/event/outbox
  artifacts, no gameplay IDs or RNG calls. Test fixture is independent of combat.
- [x] Forecast observed legacy and source fuel/refuel and exact current movement;
  stop before an unknown native reset. Loaded or off-map units do not have an
  ordinary movement route. No invented healing or future modifier is forecast.
- [x] Use a single read-only repeatable-read snapshot, cancel in-flight reads,
  bound search work, and advertise the contract for supported retail geometry.
  Whole native lifecycle and huge-map latency acceptance remain separate.

[Wire contract, evidence and limits](../../docs/viewer-route-preview.md).
