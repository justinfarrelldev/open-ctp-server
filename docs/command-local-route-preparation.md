# Command-local route preparation

The retained planner prepares current detection/cohort/domain/cap/fuel/occupancy/
city/ZOC once per step and uses located tile costs. Geometry handles alone may be
reused inside the owned movement body: IDs/coordinates/order must remain fixed.
Replacing the backing slice rebuilds handles. Never retain them across commands,
loaders, sorting or world edits. Current movement bodies and ruin/capture helpers
change tile contents, not geometry; they do not normalize/reorder the tile slice.

A shortcut is a proof, not a remembered A* choice. Only flat-grid minimum-primary
unique diagonals, adjacent edges, and human secondary-unique cardinal lines qualify.
Every suffix cell is freshly visible, enterable, minimum-cost and possible for the
current cohort, with current fuel and ZOC. AI cardinal ties, wrapping, unknown,
expensive, blocked or ambiguous legacy geometry use complete A*. An exhausted
stack may reuse only a freshly revalidated complete path as a reachability proof:
it cannot select a nonunique next step or suppress frontier/unknown stop notices.
First-move and independent fuel checks remain unchanged.

The spatial index receives only already detected units; actor mismatch refuses.
FIRST tile-ID costs/city-at-tile and LAST route-coordinate/node behavior are kept;
ambiguous geometry disables prefix/wait proofs and uses ordinary ZOC lookup.
Canonical duplicate IDs still reject; legacy helper aliases are not a new gameplay
admission mode. No path, index or hidden world data is persisted.

Shared destination kernels preserve existing domain/member/immobile/stack/capture
restrictions. This atomic performance closure deliberately retains the committed
CanAccessMovementTerrain city/prior-war policy EXACTLY. Uncommitted attack-without-
prior-war changes are separate mechanics work, not hidden here. Manual target
cancellation improvements likewise remain separate. Orientation-neutral primary
costs/human-only secondary/AI ties already committed in d4b6ac0 are untouched.
Original UnitAstar::EntryCost (unitastar.cpp270,581) caps army terrain entry and
uses fixed air cost; those mechanics are unchanged. No new original-source bug
was found/counted. Prior original flaw exclusions remain intact.

## Evidence

Runtime RED: actual unique9800-cell diagonal next-step search allocates11143 times;
GREEN budget under1000 allocations, preserving first tile1,1. Separate structural
RED catches conversion of prepared tiles back to whole-map ID lookups. Original
prechange A* copied verbatim except name into a test oracle, function SHA256
5288ea65622ccad1183e587c89e5afa4638311955a8f77925e16949c8680dde0:
768 choice comparisons (128 seeds x3 topologies x human/AI) with unknown terrain,
obstacles, ZOC, fuel and foreign city policy. Prefix/full-search pin/domain/cap,
actual ordinary-body/budget/notification/canonical/RNG, legacy alias and fresh wait
proof regressions remain. No shortened histories or timing-based correctness test.

Isolated1120 engine/1993 named normal passes;142 relevant engine/388 named actual
races, exact inventories.703 consumer/freeze normal/681 consumer actual races/9
actual TEMP-Postgres original-CAS/rollback/restart/replay/receipt/army-order/foreign-
canary races PASS/no SKIP. Vet/build/source review pass. Same two exact known
fullgame failure bodies; diplomatic row2 GREEN. Broader-root third failure remains
open, no budget or assertion waiver.

CPU-only warm64step routing kernels on9800 cells, three samples: complete search
1.471–1.495s/~315.8MB/~683k allocations vs revalidated unique prefix0.999–1.032s/
~69.9MB/~13.2k allocations. Both include the same full sight/footprint progression;
not ordinary bodies, SQL, network, native annual, terminal games or WHOLE AI turns.
Extra command-local indexes/owned detected-unit slices have explicit transient
memory cost. Full performance/AI acceptance remains open.

Evidence `/tmp/ctp-ai-parity-recovery/route-commit-*`.
