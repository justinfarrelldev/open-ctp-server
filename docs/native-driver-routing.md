# Production native Driver routing

The production `Driver.Drive` previously ignored a selected native participant's
private controller input: it could choose legacy science100 and automatic PASS
with no original native work transition. This is a Go integration defect, not an
original CTP2 behavior to preserve.

The Driver now reads one actor-private `ControllerInput` snapshot when supported.
A selected native profile/cursor routes through `PlanNativeParticipant`; a public-
only cursor, rebound identity, unknown profile or missing program rejects. Native
unavailable/pending/unfinished policy submits nothing, never a heuristic command,
synthetic no-op or yearly closeout. One real source-selected body retains its
command ID, payload and original work transition and uses the ordinary gateway.
Unselected typed inputs keep the existing legacy planner without a second public
projection read. Context, reentrancy and terminal submission handling remain.

The input/program/plan is not engine permission. Original work CAS, the same locked
source factory, body legality, transactional publication and second post-verifier
validation remain mandatory and unchanged.

## Verification scope

- Runtime RED: native input produced legacy science100+PASS with nil work.
- Router races: genuine source choice/work/ID, unfinished phase, rebound private
  inputs, cancellation and unchanged unselected policy; DTO fixtures do not grant
  original-world/factory authority.
- Actual TEMP PostgreSQL genuine-birth first country body now runs THROUGH the
  production Driver, with stale-CAS, late outbox rollback, separately reconstructed
  receipt replay and complete existing state/artifact/RNG/work assertions retained.
- Exact isolated565-production-file candidate: all555 AI tests normal, focused
  Driver races, actual SQL race, real standard vet/build and permanent freeze pass.
  Compiler and all standard vet analyzers see identical overlays.
- Two unchanged48-turn conquest gates fail identically on parent and candidate;
  RowTwo completes. Failed fullgame tests are NOT acceptance credit.

Evidence: `.git/verification/native-driver-routing/`. This is working Driver to
supported country-body integration, NOT complete physical/aftermath/violation/
slavery/source-year/MatchResources/default/full-game parity. The larger native
and all-six-issue delivery checklists remain open until those gates are satisfied.
