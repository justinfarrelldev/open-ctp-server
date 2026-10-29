# Observer-only native refuel selection and bid return distances

`NewObservedRefuelPlanner` prepares owned current army/cargo/fuel/type facts and current own city/installation positions from the ordinary viewer projection. It owns pruned copies of every consumed value and never receives canonical state or looks up foreign carriers/hidden geography. It uses existing pinned rectangular/wrapped public geometry, not a native skew migration. Current server-owned-object roster contracts apply; missing legacy positions/fuel/native compatibility remain unavailable, not reconstructed from hidden state.

`Find` retains `CtpAi::GetNearestRefuel` phase chronology:

1. Nearest own city, stable first-input distance ties. Truncate sqrt distance to integer tiles. If strictly less than remaining fuel/100, return it before closer carriers/fields.
2. Qualify own compatible/free carriers using actual requester members and `NumUnitsCanMoveIntoThisTransport` source-order first fit, not optimal re-packing. Choose nearest from the **actual query origin**, with initialized squared distance. Compare its double sqrt against the selected city's truncated distance, retaining source strict/mixed-precision behavior. A newly selected strictly in-range carrier skips airfields.
3. Otherwise consider completed own effective airports, with source strict improvement/ties. Known no facility is explicit; unknown influential suffix data cannot become absence or a guessed origin.

AI-002 excludes uninitialized carrier distance, carrier-against-itself suitability, wrong query origin and requesting/self/foreign/space carriers. Dynamic bounded free-slot storage replaces fixed legacy arrays; actual admitted cargo is subtracted once. AI-018 excludes null cargo iteration; no hidden foreign transport census is introduced. `BidDistance()` preserves unknown=nil, known none=-1, actual selected return distance; AI-034's capability kernel rejects known missing refuel rather than applying a negative discount.

**A selected geometric distance is not path fuel cost or command permission.** Native fallback selection can still identify an out-of-range nearest facility; the actual opportunity/task adapter must require an authorized fuel-feasible route and ordinary gateway validation. Full movement/loading/refuel opportunity execution and durable task results remain unfinished. Do not issue an unreachable source move or claim a live refuel controller from this component.

Constructor storage is proportional to owned objects/types/positions. Queries use prepared positive-free-slot carrier indices and bounded compatibility work; 1000 known noncarrier armies cost zero query candidate steps when no other facilities exist. Context cancellation is checked at construction, every probe and all early/final result boundaries. Prepared data are immutable; concurrent queries/returned candidate mutation do not share work storage.

## Evidence

Missing-API RED `/tmp/ctp-retail-ai-refuel-red.log`, bid-bridge RED `...-refuel-bid-distance-red.log`; GREEN/review `...-refuel-green.log`, `...-refuel-review.log`; real pinned projector privacy `...-refuel-privacy.log`. Genuine runtime REDs fixed final early-city cancellation (`...-refuel-cancel-red.log`) and 1000-noncarrier rescanning (`...-refuel-index-red.log`).

Literal source plane at 0, query 10, carriers 1/9 chooses the carrier 9 with initialized distance 1 rather than one nearest the old position. Own city20 at fuel2000 wins first with distance10; exact five-tile city/fuel boundary advances to carrier; pending/non-airports/wrong classes do not refuel. Source city sqrt(5)→2 stays selected against physically closer carrier distance2 because strict double<integer comparison is false. Missing legacy field positions/carrier masks/current fuel stay unknown; reachable city selection does not demand an irrelevant unknown carrier suffix. Source Small-first greedy uses a flexible slot prematurely and rejects a deck that an optimal solver could repack; reversing request member order fits, preserving source order semantics.

Current own resource→refuel→native bid tests map none=-1 to rejection and actual distance1 plus target10 at20 fuel tiles to acceptance. A real compiled-rule viewer projection picks own carrier9 over a visible foreign carrier10; hidden/visible foreign capacity/health/roster changes leave result/work identical. Wrap/query bounds, owned requester, nil/canceled contexts, self exclusion, snapshot/output ownership and concurrent reads are covered.

Full actor event/cached-frame integration, fuel-feasible navigation/opportunity/task bodies, ordinary commands, complete controller activation/multi-turn/restart/RNG and huge-map acceptance remain required. Source-backed component proof is not independent executable parity.
