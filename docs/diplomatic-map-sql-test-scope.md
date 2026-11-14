# Diplomatic map SQL acceptance scope

`TestDiplomaticMapActualPostgresGatewayStandardIntelAndNoPrivateRefresh` now
runs in `internal/gameplay/engine/diplomatic_map_postgres_external_test.go`.
Its original unit-health/fuel, private-city-effect, live-terrain and hidden
refresh assertions are retained. Actual protocol/management bodies emit the
SQL events; actual canonical JSONB is read by the production service gateway.
Every body round-trips canonical state. This is body/projection acceptance,
not autonomous AI acceptance.

The former service fixture submitted unadmitted AI contact and failed before
any map assertion: `native source AI requires original work CAS and locked
source factory`. That setup failure was not evidence of a map defect. As with
the separately documented nuclear resolver tests, a **test-only** bridge below
private AI admission now invokes the real body writers. Both accounts are AI
before genuine native identity/genesis/physical birth; no actor is humanized.
The existing controlled source-frame fixture supplies declared rules, not a
fabricated policy selection, work transition, callback or production factory.
Its broader strategy values are irrelevant to this map-body experiment.

`TestNativeMapSQLFixtureCannotAdmitUnboundPublicAICommand` independently checks
that the same state still denies ordinary unbound AI contact without state or
ID consumption. No production API or admission rule changed. The event-returning
helper also serves the existing nuclear fixtures without changing their bodies.

Still required: actual autonomous diplomacy/discovery/policy selection, locked
production factory, original-work CAS, ordinary submitted outcomes, Driver and
SQL lifecycle acceptance. Neither this fixture nor a passing projection closes
those gates or activates native/default AI. Source-profile lifecycle and wider
performance/combat/reported-issue requirements remain independent.
