# Retail CTP2 AI: safety and no-cheating deviations

Reference prefix: `ctp2/ctp2_source_code/ctp2_code/`. This is an audit log, **not a claim that the full retail AI has been ported**. The current server still uses its existing heuristic decision policy. Status distinguishes enforced boundaries from mitigations required when the affected subsystem is ported.

## AI-001 — Omniscient global map analysis

**Source:** `ai/mapanalysis/mapanalysis.cpp:MapAnalysis::BeginTurn`, especially the loop over every player's `m_all_units`, `m_all_armies` and `m_all_cities` (approximately lines 200–420).

**Evidence:** The routine collects army positions/attack strengths, special/nuclear/biological/nano counts, city values, trade and gross production for all players without an acting-viewer's visibility/detection gate. Global threat/value grids can therefore incorporate undiscovered opponents and hidden changes.

**Chosen mitigation:** Build each controller's analysis only from its authorized viewer projection, explicit historical observations and legitimately disclosed diplomatic intelligence. Unknown facts stay unknown; last-seen information must not update from live hidden objects. No canonical world pointer, global foreign army enumeration or hidden-terrain heuristic inside AI. Changing only an unobserved enemy must not affect the controller's inputs, chosen commands or RNG consumption.

**Status:** The existing projection-only driver boundary is enforced by existing privacy tests. A full observer-relative retail map-analysis port and its noninterference suite are **not implemented**.

## AI-002 — Aircraft-carrier lookup does not assign its output distance

**Source:** `ai/ctpai.cpp:CtpAi::GetNearestAircraftCarrier` and `GetNearestRefuel` (approximately lines 2321–2423).

**Evidence:** `GetNearestAircraftCarrier` accepts `double &distance`, tracks `squared_distance` and can return true, but never assigns `distance`. Its caller applies `sqrt(distance)` after success. If the preceding nearest-city search did not initialize that variable, this reads indeterminate memory; otherwise it uses a distance unrelated to the chosen carrier. The transport suitability test also asks whether `tmp_army` fits inside its own transport data rather than checking the aircraft army.

**Chosen mitigation:** Return a typed optional refuel candidate containing the chosen location and initialized squared distance. Check the requesting aircraft against the candidate transport; validate candidate existence, ownership/capacity/domain and usable fuel range. Use checked distance arithmetic and stable ties. No candidate means no refuel move, not an assertion or an uninitialized destination. Test no city, no carrier, wrong cargo classes, multiple carriers and exact fuel boundaries.

**Status:** Documented port requirement; the server does **not** yet implement the full retail refuel controller. No claim that this flaw is fixed in a completed port.

## AI-003 — Empty/unusable research list can select an invalid advance

**Source:** `ai/ctpai.cpp:CtpAi::SetResearch` (approximately lines 2588–2667).

**Evidence:** `advance_index` starts at -1. The final check is only `advance_index < g_theAdvanceDB->NumRecords()`, so an empty list permits `SetResearching(-1)`. A nonempty list with no researchable item can retain the last unavailable item. Assertions are not sufficient production validation.

**Chosen mitigation:** Represent selection as an optional valid/researchable advance, preserve ordered retail list and agreement/personality logic, and revalidate through the normal command gateway. Do not submit a negative, nonexistent, already-owned or otherwise unavailable advance. Document source-supported exhausted-research tax behavior separately rather than inferring it from invalid indexing. Tests must cover empty list, unavailable final record, stop-research agreements and exhausted tree.

**Status:** Current heuristic research selection already uses projected available advances; full retail list/agreement/personality selection is **not implemented**.

## AI-004 — Trade-risk analysis divides by empty path length

**Source:** `ai/mapanalysis/mapanalysis.cpp:MapAnalysis::BeginTurn`, trade-source loop (approximately lines 365–380).

**Evidence:** Computes `(double) route_value / path->Num()` and converts to integer without checking an empty path. An empty route can generate a non-finite value and invalid integer conversion; null path data also must not be dereferenced.

**Chosen mitigation:** Validate an optional route path before analysis, skip invalid/empty paths for per-cell attribution, preserve valid-route integer rounding, and emit a bounded private diagnostic without hidden path contents. The controller must not repair or mutate authoritative routes. Test empty/missing/stale paths and positive valid paths.

**Status:** Documented port requirement; full retail trade-risk analysis is **not implemented**.

## Policy boundaries still requiring complete audit

AI-only resource grants, difficulty handicaps and global foreign-strength queries must be distinguished from ordinary rules shared by human players. No new AI-only grants are introduced by navigation work. Removal/versioning of existing server AI-specific difficulty bonuses has **not** been completed; do not claim the whole runtime is already cheat-free. Every further exception must identify its source, exact behavioral difference, rationale, tests and implementation status here.
