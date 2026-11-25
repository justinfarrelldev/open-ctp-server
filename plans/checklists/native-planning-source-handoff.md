# Native planning replay handoff (08d5fa69)

- [x] Verify the retained ordinary replay and source End/Begin sequencing against the released source.
- [x] Capture a failing basic engine test for a real same-year hybrid planning handoff after replay.
- [x] Reuse the real End chain, retain the queued Begin, and preserve all remaining fail-closed transitions and sequential PASS.
- [x] Run targeted regressions and review the unstaged patch.

Joined: hybrid planning -> conflict at the next source slot when the selected human early-ended and has no conflict subturn. The actual End consumes its event and retains the real same-year Begin for the next actor.

## Ordinary hybrid conflict PASS follow-on

- [x] Check `NewTurnCount::StartNextPlayer` and `SelectedItem::NextPlayer`: End, next live slot, then enqueue the real Begin.
- [x] Reproduce the rejection of a same-year human PASS after hybrid planning enters conflict.
- [x] Admit only a same-component human PASS with the actual next positive source slot; keep phase selection and source handoff separate.
- [x] Check that an intervening live source slot and the last conflict PASS still fail atomically; rerun old-year replay and sequential/long-turn regressions.

Still unjoined: cross-component conflict handoffs, conflict exit to next-year planning, and simultaneous or no-conflict hybrid planning completion. The planning quorum still counts active slot 0 and AI players without a source-bound intent producer. Planning timeout and the pending AI queued-outcome consumer are also unjoined.
