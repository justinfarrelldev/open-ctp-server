# Global pollution in gameplay snapshots

`global_pollution` is a read-only aggregate scoped to the enclosing game snapshot. The `global_pollution_observation` feature indicates that the status is published, not that numbers are available. Each observation carries its own `revision`, `turn`, and `rules_hash`; use it only with the matching snapshot.

| Status | Numeric fields |
| --- | --- |
| `available` | `level` (signed, including zero) and `next_trigger` |
| `disabled` | Neither field is emitted |
| `unavailable` | Neither field is emitted |

The meter follows `Pollution.cpp`'s `GetGlobalPollutionLevel` and `GetNextTriggerLevel`: combine current world and retained player pollution, subtract active wonder reductions, and use the threshold for the current map and phase. It neither exposes private contributions nor uses hidden tile pollution to invent a value when native history is unavailable. The shared wonder reduction now ignores globally obsolete wonders, as in retail `wonderutil.cpp`; including them was a server defect. This snapshot read does not activate native ecology or change any rules pin.
