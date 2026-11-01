# Native trader pool and explored freight path

Explicit `ctp2-source-trade-routes-v1`/`ctp2-source-direction-rect-trade-grid-v1` is not selected by defaults/importers. This increment supplies actual trader pool/current lifecycle and a pure source-backed freight pathfinder, not complete ordinary route creation/removal/income or an activated controller.

## One actual unit pool

All units, traders included, use State.Units and the same exact HP/professional/MP authority. Actual source ActorUNIT arrays XOR ordered TraderIDs partition that pool. A DB trader flag, scalar freight or optional constructor-position child does not manufacture role/history. Trader birth follows the real CreateUnit early branch before InsertUnitReference/Support: no ActorUNIT/cell/cargo/army/singleton membership, no material support. Ordinary production uses that actual branch. Raw MaxMovePoints supplies transport capacity (selected Caravan1 is not legacy movement100). Constructor position is distinct from Cell placement and is never hydrated from a snapshot.

Actual trader loss uses the same contextual signed pollution/source death kernel, removes trader references and capacity, and does not Unsupport an object absent from m_all_units. The existing actual lifecycle journal records a typed trader arrival/loss without spatial/army facts. Normal queue frontier/retirement guards stay shared. Generic physical/army/scheduler consumers exclude trader objects through actual partition membership. Player.GiveUnit selects m_all_units, not m_traderUnits; unsupported direct trader owner rewriting rejects rather than inventing a reachable conversion or new owner capacity. Normal GiveUnit and complete route lifecycle remain required.

Initial/late actor hooks maintain the same pool root. Old missing position remains unknown, independent of role; owned fact codecs omit an unknown position rather than encoding a forbidden null or guessing a tile. Owned traders return deep HP/MP/position copies. Real reset integration testing confirms m_all_units reset never refills trader movement. New source UNKNOWN death cause is gated by the new trade profile so old native death APIs retain their prior admission.

## Explored source-direction freight path

`PrepareNativeTradePathfinder` owns only immutable public geometry and payer exploration; `FindNativeTradePath` is its one-shot counterpart. Queries never retain/read actual terrain, enemy attributes, foreign fog, treasury, allocator, work, cache or RNG. Missing explored endpoints/cells remain unavailable. Prepared inputs/results own their data and support concurrent queries.

Original WORLD_DIRECTION order is N,NE,E,NW,SE,W,SW,S. The explicitly declared RECT source-direction projection uses freight5f and discounted NE/NW/SE/SW4.75f; it is not literal skew-coordinate parity or the old generic route convention. Wrapping retains each direction occurrence even when tiny dimensions give duplicate destinations. Dijkstra with proper relaxation and zero heuristic excludes AI-088; first cheaper occurrence may replace an earlier queued route, while equal costs retain portable neighbor-birth ties. No hidden/inadmissible terrain heuristic is used.

All waypoint segments are concatenated without duplicate join cells and their costs accumulate as source float32. TradeRouteData::GeneratePath238 converts total_float * double CARAVAN_COEF +.5 to integer, minimum1: it does not ceil or round each segment. Literal tests prove35*.04 rounds1,40*.04 rounds2; a repeated waypoint adds no hop. The1x2 donut route chooses NE4.75 rather than deduplicating a preceding N5 edge; same-position cost0 remains min transport1. Invalid geometry, bounds, nil/canceled contexts and coefficient overflow reject. Canonical state/IDs/RNG remain unchanged.

Source reviewed: TradeAstar::EntryCost/FindPath, World::CalcTerrainFreightCost returning5, Astar::DecayOrtho/disabled relaxation, directions.h, TradeRouteData::GeneratePath206–263, Player::CreateUnit early trader branch and GiveUnit m_all_units loop. Source formulas/literals are evidence, not an independent binary oracle.

## Recovery and verification

The preserved economy20-file WIP was recovered additively into the newer parent, retaining current source/HP/MP/reset/cell/identity/history guards. The missing pathfinder API compile RED was observed before its implementation. Parent API RED precedes integration. Genuine additional runtime REDs caught old UNKNOWN cause admission, nullable-position codec loss and unprojected records/selector acceptance. Full repository/actual TEMP PostgreSQL also caught an unnecessary custom root lifecycle decoder: it required SQL's intentionally removed global ordinal and masked nested DisallowUnknownFields. It was removed, preserving the existing actor-relative closed history adapter; neither original guard/test was weakened. The added typed trader history cases retain unknown position and reject foreign/duplicate/cross-role data.

Persistent logs: `/home/justi/Projects/ctp-ai-parity-recovery/trade-pool-parent-*`, plus economy/direct-trade-*. Full selected repository with actual TEMP PostgreSQL, seven full affected race suites, vet and exact514-entry freeze pass. The normal hook is unchanged. The real PostgreSQL existing actor-history/restart/privacy tests remain green; these are not a claim that a native route body was created or restarted through SQL.

## Remaining work

Actual route pool birth/source-city and destination-city lists, accepted shared route commands/price/debit, pending path/waypoints/current membership (AI-089), source cell-object insertion/removal (AI-090), freed used points/actual first trader death, route income/goods/piracy/infection/city/EOP cleanup and complete source phase dispatch remain required. Use the existing mixed Tile.NativeCellObjects, never a parallel per-cell route array or a path-derived current Trade bit. No source historic role/lifetime permission is inferred from current arrays alone. All40/45, full native games and9800+ whole-turn CPU/allocation acceptance remain open.
