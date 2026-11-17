# Retained strategy identity-copy cost

The actual autonomous first-building CPU profile attributed136.18s cumulative to
`AdvanceRetainedStrategy`, including full record copies used only to check
canonical IDs. Three validation-only lookups now reuse the existing checked
private `recordIdentity` scalar reader. The real inheritance/merge composer,
ordering, canonical stored IDs, masks, bounds, errors and owned results remain
unchanged. No policy, cache, program hash, callback or command permission changes.

Red-green evidence: a frozen **whole-call** old implementation allocates55 times;
the unchanged implementation also allocated55 (RED). The scalar version allocates
43 (GREEN), with equal outputs/errors/input ownership. All28 actual selected
strategies compare equal for empty, repeated and case-folded overlay sequences.
Configured full rules race passes43.488s; normal AI/retail/rules and affected
native engine gates have separate scoped evidence. Publication verifies its
isolated HEAD-based candidate, not unrelated mixed native work.

This is a bounded allocation reduction, not an equal-scope whole-turn speedup,
completed native AI or complete performance/huge-map acceptance. Other checklist
requirements remain open. The earlier profile is a locator, not a benchmark
comparing different reached mechanics.
