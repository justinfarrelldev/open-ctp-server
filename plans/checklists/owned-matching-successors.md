- [x] Compare captured MoveOrder and six-cycle matching with full detached trials.
- [x] Restrict sharing to exact, non-escaping producer→consumer edges.
- [x] Verify dirty region isolation, codec ingress, poll, factory and partial publication boundaries.
- [x] Measure whole-world copy counts, review diff and commit.

Captured component evidence (not whole-turn latency): Go test overlay counting
actual calls to `copyOwnedStateFields`, stored with the logs under
`.git/verification/huge-seven/owned-scheduler-successors` in the primary tree.
The cold state and runtime setup for each successor is outside the timer.

| Measured boundary | Whole-world copies before → after | Allocations/op before → after (rounded) |
| --- | --- | --- |
| Entered MoveOrder through MoveArmy (stops before physical MoveUnits) | 1 → 0 | 113k → 52k |
| Captured BeginScheduler and matching decision after Director | 1 → 0 | 77k → 51k |
| Raw established ProcessSquadChanges, six cycles through final human handler | 2 → 1 | 1.14M → 0.98M |

The six-cycle row retains a full detached ingress. Its before allocation figure
uses the matching loop *before* squad-region renewal. Durations varied under
concurrent load; no claim about whole-turn speed or policy-body cost.
