# Shared governor policy prerequisite

This bounded prerequisite extracts the HEAD governor compiler into
`internal/gameplay/governorpolicy/build.go`. The AI API remains a forwarding
adapter that owns the existing private controller-policy representation. The
sequence type is an alias; existing policy and decision APIs are unchanged.

The compiler binds immutable admitted catalog/strategy policy: ordered unit,
building and wonder lists; sequence flags, ordinals, ordered rules and optional
bounds; signed counts and production thresholds. `Sequences`, `SequenceRules`,
`Sequence`, `DemandPolicy`, and `CloneSequence` return independently owned data,
including nested lists and bound pointers. New persistence snapshots
`DemandPolicy` and `Sequences` preserve admitted nil versus nonnil-empty lists;
legacy AI public snapshots, shared `Sequence`, and `CloneSequence` retain the
whole-HEAD clone semantics. The adapter retains its existing post-copy
cancellation check.

This is **not** native execution closure, full AI parity, economic authority,
rank/census reconstruction, resource accounting, eligibility authority or an
ordinary-body replacement. Missing observations remain unavailable. The full
AI goal remains unfinished; the native foundation dependency inventory is not a
compiling candidate and no source cuts are included here.

## Source and equivalence evidence

CTP2 source: `ai/CityManagement/governor.cpp`, `ComputeDesiredUnits` (1952),
`ComputeNextBuildItem` (2533), `GetMatchingSequence` (2686), and
`GetBuildListRecord` (2947). Static composition preserves list/role/sequence
order, presence and priority rules. Existing AI-012 no-choice behavior remains:
no matching rule never falls through to an invalid DB index or record zero.

`shared_governor_policy_equivalence_test.go` freezes the **whole** compiler,
output types/methods and owned helper implementations from HEAD
`b17e16a694f5d1437098dee3e7ef18e3ceafcf25`, with only mechanical identifier
renaming and test imports. It never calls the new compiler or clone/parser
helpers. The extracted and adapter policies are compared against that reference
across all 28 selected-installation strategies with ordered overlays, synthetic
flags/lists/presence, signed counts, ties/default/no-choice, choices, nil and
foreign pins, first-error ordering and cancellation observation positions.
Additional tests mutate all newly exposed accessor graphs and exercise the
adapter's already-existing final cancellation check. Actual synthetic REDs found
two Go extraction representation defects: the initial adapter snapshots collapsed
empty demand and nested sequence lists. Approved fixes preserve the complete
HEAD private representation without changing the legacy public clone behavior;
these are not CTP2 source defects or new gameplay semantics.

Relevant candidate normal/race and repository normal/vet gates pass, as do four
actual disposable PostgreSQL diplomatic compatibility tests normally and under
race without skips. Optional repository integration skips are not acceptance of
those omitted integrations. Final exact tree, commands, counts, source hashes
and immutable fixture checks are in the private `final-gates.json` evidence.
Native historical snapshots are **not** claimed byte-identical: the excluded
working-tree `native_source_governor_finish.go` consumes the shared demand
snapshot and can now see a nonnil-empty list where the initial unpublished
extraction exposed nil. Full native gates remain separate work.

Private publication evidence is under
`.git/verification/shared-governor-policy-publication/`: exact HEAD overlay
missing-API RED, explicit eight-path HEAD-plus-candidate manifest, source SHA256,
full diff, private candidate index/tree, candidate-only 594-file freeze/count,
identical compiler/vet overlays, runtime candidate file-data fixture, and gate
logs. The RED is an absent shared API, **not** an alleged functional bug.
Unselected Go files are replaced with HEAD or deleted from the compiler overlay.
Tests run unchanged against candidate file data and candidate Git index reads;
there is no extra Go build root or Git worktree.

Live staging, mixed-tree freeze, hook, installations and unrelated working bytes
must remain unchanged. Publication is separate and pending internal review and
final verified gates; no staging, commit, hook run or live freeze regeneration is
authorized by this prerequisite preparation.
