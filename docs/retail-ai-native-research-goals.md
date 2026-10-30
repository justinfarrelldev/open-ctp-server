# Native research-goal chain and safe pending completion

## Source algorithm

`Player::StartResearchingAdvanceForGoal` and `RecursivelyStartResearching` (Player.cpp:10617–10665) do NOT use sorted full-graph DFS. They first select the goal itself if ACTUALLY OFFERED. Otherwise they scan its immediate prerequisite fields in original order, skipping self/owned entries and selecting the FIRST currently offered prerequisite. If none is offered, they recurse ONLY into the LAST unmet/nonself prerequisite. An earlier subtree's offered descendant does not compete with that last chain.

`nativeResearchGoalNext` implements that algorithm using exact canonical source offered bits and retained prerequisite field order. Iteration/visited/work bounds replace unsafe recursion. No graph sort, BFS, cheapest path or freshly reconstructed prerequisite mask is substituted. A missing/unsupported offer mask is an error, not known no-route. Unread cyclic subtrees do not block a known immediate offered choice.

## Ordinary versioned behavior

The new route is used only with explicit native profile AND actual actor cache. Legacy/cache-absent paths retain the existing deterministic sorted/full-graph selector. The ordinary goal command keeps a valid unowned native goal even when its last chain currently has NO OFFERED route. It preserves an existing valid research target and accumulated work rather than erasing them or trying an unrelated branch. Source SetResearchGoal/StartResearchingAdvanceForGoal similarly store the goal even when recursion returns false.

A chosen different target resets progress through existing shared authority; same-target work is preserved. Actual ordinary command/canonical restart uses the same path as read-only CanSetResearchGoal/owner advertisement. No extra resources, RNG, grants, alternative cache or raw DB default is added.

## AI-054 original defects excluded

The source skips direct self prerequisites but has no visited/path bound for multi-record last-unmet cycles; recursive calls can loop/overflow the stack. The Go path is iterative with cycle/work rejection and an explicit25000-record deep-chain regression. Only the traversed chain is inspected for cycles; irrelevant graph structure is not guessed as unavailable.

A subtler original failure occurs on earned current-research completion: Player::SetHasAdvance resets offers, then calls StartResearchingAdvanceForGoal when a goal remains. If no goal-chain record is offered, recursion returns false without changing the research index. That index can still name the advance JUST OWNED. `Advances::GrantAdvance` (283+) checks only the DB range before incrementing discovered/total-cost counters; its later SetHasAdvance returns early for already-owned content. Never retain/re-research that owned target or reproduce duplicate discovery bookkeeping.

Chosen safety policy: retain the valid pending goal but clear an unusable completed target/progress. Do NOT invent unrelated fallback research or a science-tax change. A later real source policy/goal choice can establish a valid target. This explicitly departs from the defective case, not independently certified buggy-binary equivalence. Source SetResearch preference/early-turn orchestration remains unfinished.

## Go RED/GREEN/refactor/review evidence

- Original field order Z/A beats lexical A/Z for DIRECT. For GOAL->[LEFT,RIGHT] with LEFT->Z and RIGHT->A, neither immediate child is offered; source follows LAST RIGHT->A, while the unchanged legacy full-graph route chooses Z.
- Actual ordinary native goal command retains its source target after canonical restart.
- A real minimum1/global-RNG constructor fixture offers only Z. A GOAL last-chain through withheld A is accepted as pending and preserves current Z/progress2; no fabricated mask edits are used.
- Actual source DIRECT goal -> ordinary earned Z completion -> newly-enabled unrelated LEFT wins the offer quota; A is withheld. The safe accepted result keeps DIRECT but target empty/progress0, not owned Z or unrelated LEFT. Canonical reload succeeds.
- Missing-mask/version runtime RED, traversed cycle rejection, immediate-choice/unused-cycle independence, explicit self skip,25000-node nonrecursive chain, old pin traversal and owner-only current facts pass.

The ordinary source-offering fixture searches PRIOR STARTUP DRAW COUNTS in a test only to establish Z as the offered leaf; production code cannot reroll its stream. Initially varying only small seed values did not produce that first parity. That was a fixture issue, not a native RNG defect. The actual unrelated-fallback RED was reproduced with the corrected real-constructor fixture before restoring the safety fix. Logs `/tmp/ctp-retail-ai-native-research-goal-{red,green,stale-red,missing-red,review,all-tests,race,vet,commit}.log`.

## Remaining scope

This completes source advance-goal chain decisions/ordinary pending-goal behavior and AI-054 safety for explicitly native cached actors. [Shared typed DB goal aliases/prepared owner choices](retail-ai-research-goal-aliases.md), [research preference](retail-ai-research-policy.md) and [directional stop agreement policy](retail-ai-research-stop-agreements.md) are now implemented separately. Persistent source constructor/strategy/early government/PW/science/research/new-strategy controller cadence and full controller remain open. Default-mod/canonical cache/new-game activation remains explicit; old pins are not migrated. Independent original-binary verification is deferred.
